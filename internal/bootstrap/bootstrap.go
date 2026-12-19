package bootstrap

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/exec"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/config"
	"github.com/zion-off/blanc/internal/hooks"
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
}

type Session struct {
	Services *app.Services
	store    app.Store
	hooks    *hooks.Runner
}

func (s *Session) Close() error {
	var hookErr error
	if s.hooks != nil {
		hookErr = s.hooks.Close()
	}
	return errors.Join(hookErr, s.store.Close())
}

func (o Opener) Open(ctx context.Context, cfg config.Config, log *slog.Logger) (*Session, error) {
	for _, warning := range cfg.Warnings {
		log.WarnContext(ctx, "config warning", "warning", warning)
	}
	st, err := o.Registry.Open(ctx, cfg.Backend, cfg.Store, log)
	if err != nil {
		return nil, err
	}
	session := &Session{store: st}
	opts := []app.Option{app.WithAuthor(cfg.Author)}
	if runner := o.hookRunner(ctx, cfg, log); runner != nil {
		session.hooks = runner
		opts = append(opts, app.WithEventSink(runner))
	}
	session.Services = app.NewServices(st, o.Clock, log, opts...)
	return session, nil
}

func (o Opener) hookRunner(ctx context.Context, cfg config.Config, log *slog.Logger) *hooks.Runner {
	if len(cfg.Hooks) == 0 {
		return nil
	}
	getenv := o.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	if getenv(hooks.EnvInHook) != "" {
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
