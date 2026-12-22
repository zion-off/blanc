package bootstrap

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/background"
	"github.com/zion-off/blanc/internal/config"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/hooks"
	"github.com/zion-off/blanc/internal/plugins"
	"github.com/zion-off/blanc/internal/store"
	"github.com/zion-off/blanc/internal/store/external"
	"github.com/zion-off/blanc/internal/store/sqlite"
	"github.com/zion-off/blanc/internal/xdg"
)

func DefaultRegistry(dirs xdg.Dirs) *store.Registry {
	registry := store.NewRegistry()
	registry.Register(sqlite.Name, sqlite.Factory(dirs))
	registry.Fallback(external.Resolver(exec.LookPath))
	return registry
}

type Opener struct {
	Registry     *store.Registry
	Clock        app.Clock
	HookExecutor hooks.Executor
	Getenv       func(string) string
	StateDir     string
}

// sweepWaitAtExit bounds how long a closing session waits for the
// retention sweep it started, so a short command never lingers long.
const sweepWaitAtExit = 2 * time.Second

type Session struct {
	Services *app.Services
	store    app.Store
	hooks    *hooks.Runner
	router   *plugins.Router
	plugins  *plugins.Set
	sweep    *background.Task
	inHook   bool
	log      *slog.Logger
}

// StartSweep starts a retention sweep beside the session's own requests.
// Close waits a short while for it. A session inside a hook or plugin
// leaves the sweep to the process that started it, which has the hooks
// that must see what the sweep changes.
func (s *Session) StartSweep(ctx context.Context) {
	if s.inHook {
		s.log.DebugContext(ctx, "retention sweep left to the process that ran the hook", "component", "retention")
		return
	}
	sweeper := s.Services.Sweeper
	s.sweep = background.Start(ctx, func(ctx context.Context) {
		_ = sweeper.Sweep(ctx) // a failed sweep is logged, and the next process tries again
	})
}

// Close waits a short while for the retention sweep the session started,
// then closes the hooks, plugins and store.
func (s *Session) Close() error {
	if s.sweep != nil {
		s.sweep.Stop(sweepWaitAtExit)
	}
	var hookErr, pluginErr error
	if s.hooks != nil {
		hookErr = s.hooks.Close()
	}
	if s.router != nil {
		pluginErr = errors.Join(s.router.Close(), s.plugins.Close())
	}
	return errors.Join(hookErr, pluginErr, s.store.Close())
}

func (o Opener) Open(ctx context.Context, cfg config.Config, log *slog.Logger) (*Session, error) {
	for _, warning := range cfg.Warnings {
		log.WarnContext(ctx, "config warning", "warning", warning)
	}
	st, err := o.Registry.Open(ctx, cfg.Backend, store.Spec{Options: cfg.Store, Builtins: domain.BuiltinStatuses()}, log)
	if err != nil {
		return nil, err
	}
	session := &Session{store: st, inHook: o.inHook(), log: log}
	author, declared := cfg.Author, !cfg.Author.IsZero()
	if !declared {
		author = cfg.User
	}
	opts := []app.Option{app.WithAuthor(author)}
	if o.StateDir != "" {
		opts = append(opts, app.WithSweepLog(newSweepLogFile(o.StateDir, newStoreIdentity(cfg.Backend, cfg.Store))))
	}
	var sinks eventSinks
	if runner := o.hookRunner(ctx, cfg, log); runner != nil {
		session.hooks = runner
		sinks = append(sinks, runner)
	}
	if len(cfg.Plugins) > 0 {
		set := o.pluginSet(cfg, log)
		session.plugins = set
		session.router = plugins.NewRouter(set, plugins.WithInterrupt(ctx.Done()))
		sinks = append(sinks, session.router)
		checker := plugins.NewChecker(set)
		if !declared {
			opts = append(opts, app.WithCallerIdentifier(plugins.NewIdentifier(set)))
		}
		opts = append(opts,
			app.WithSuggestionSource(plugins.NewSuggester(set)),
			app.WithActionProvider(plugins.NewActions(set)),
			app.WithChangeChecker(checker),
			app.WithCheckLimit(checker.Limit),
		)
	}
	if len(sinks) > 0 {
		opts = append(opts, app.WithEventSink(sinks))
	}
	session.Services = app.NewServices(st, o.Clock, log, opts...)
	return session, nil
}

func (o Opener) Plugins(ctx context.Context, cfg config.Config, log *slog.Logger) []plugins.Status {
	return o.pluginSet(cfg, log).Status(ctx)
}

func (o Opener) pluginSet(cfg config.Config, log *slog.Logger) *plugins.Set {
	bin, err := os.Executable()
	if err != nil {
		log.Warn("plugins get no BLANC_BIN: running executable not found", "component", "plugins", "error", err)
	}
	return plugins.NewSet(cfg.Plugins, plugins.Settings{Env: pluginEnv(cfg, bin, log), StateDir: o.StateDir}, log)
}

var exportableStoreOption = regexp.MustCompile(`^[a-z0-9_]+$`)

func pluginEnv(cfg config.Config, bin string, log *slog.Logger) []string {
	env := []string{config.EnvBackend + "=" + cfg.Backend, plugins.EnvBin + "=" + bin}
	for _, key := range slices.Sorted(maps.Keys(cfg.Store)) {
		if !exportableStoreOption.MatchString(key) {
			log.Warn("store option not passed to plugins: its name is not lowercase letters, digits and _", "component", "plugins", "key", key)
			continue
		}
		env = append(env, config.EnvStorePrefix+strings.ToUpper(key)+"="+config.StoreOptionValue(key, cfg.Store[key]))
	}
	return env
}

type eventSinks []app.EventSink

func (s eventSinks) Publish(ctx context.Context, events ...domain.Event) {
	for _, sink := range s {
		sink.Publish(ctx, events...)
	}
}

// inHook reports whether blanc runs inside a hook or plugin.
func (o Opener) inHook() bool {
	getenv := o.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	return getenv(hooks.EnvInHook) != ""
}

func (o Opener) hookRunner(ctx context.Context, cfg config.Config, log *slog.Logger) *hooks.Runner {
	if len(cfg.Hooks) == 0 {
		return nil
	}
	if o.inHook() {
		log.InfoContext(ctx, "hooks disabled inside a running hook", "hooks", len(cfg.Hooks))
		return nil
	}
	executor := o.HookExecutor
	if executor == nil {
		executor = hooks.ShellExecutor{}
	}
	log.DebugContext(ctx, "hooks enabled", "hooks", len(cfg.Hooks))
	return hooks.NewRunner(cfg.Hooks, executor, log, hooks.WithInterrupt(ctx.Done()))
}
