package terminal

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/zion-off/blanc/plugins/claude-code/internal/execx"
	"github.com/zion-off/blanc/plugins/claude-code/internal/session"
	"github.com/zion-off/blanc/plugins/claude-code/internal/text"
)

type Polling struct {
	Interval time.Duration
	Timeout  time.Duration
}

const outputLogLimit = 300

var DefaultPolling = Polling{Interval: 250 * time.Millisecond, Timeout: 10 * time.Second}

var (
	scrubbedEnv    = []string{"BLANC_AUTHOR=", "BLANC_IN_HOOK="}
	backgroundedRE = regexp.MustCompile(`backgrounded\s+\S+\s+([0-9a-f]{8})\b`)
	errNoShortID   = errors.New("claude did not print the id of the background session")
)

type Resolver interface {
	FindByPrefix(prefix string) (session.Session, error)
}

type Background struct {
	claude  Claude
	runner  execx.Runner
	environ func() []string
	resolve Resolver
	polling Polling
	log     *slog.Logger
}

func NewBackground(claude Claude, runner execx.Runner, environ func() []string, resolve Resolver, polling Polling, log *slog.Logger) *Background {
	return &Background{claude: claude, runner: runner, environ: environ, resolve: resolve, polling: polling, log: log}
}

func (b *Background) Start(ctx context.Context, spec StartSpec) (Started, error) {
	result, err := b.run(ctx, b.claude.startBackground(spec), spec.Cwd)
	if err != nil {
		return Started{}, fmt.Errorf("start a background session: %w", err)
	}
	match := backgroundedRE.FindStringSubmatch(string(result.Stdout))
	if match == nil {
		b.log.Error("background session id not found in the output", "stdout", text.Truncate(strings.TrimSpace(string(result.Stdout)), outputLogLimit), "stderr", text.Truncate(result.Stderr, outputLogLimit))
		return Started{}, errNoShortID
	}
	found, err := b.await(ctx, match[1])
	if err != nil {
		return Started{}, fmt.Errorf("find the background session %s: %w", match[1], err)
	}
	b.log.Info("background session started", "session", found.ID, "cwd", spec.Cwd, "name", spec.Name)
	return Started{SessionID: found.ID}, nil
}

func (b *Background) Resume(ctx context.Context, spec ResumeSpec) error {
	if _, err := b.run(ctx, b.claude.resume(spec, true), spec.Cwd); err != nil {
		return fmt.Errorf("resume a background session: %w", err)
	}
	b.log.Info("background session resumed", "session", spec.SessionID, "cwd", spec.Cwd)
	return nil
}

func (b *Background) run(ctx context.Context, argv []string, cwd string) (execx.Result, error) {
	return b.runner.Run(ctx, execx.Command{Name: argv[0], Args: argv[1:], Dir: cwd, Env: b.env()})
}

func (b *Background) await(ctx context.Context, prefix string) (session.Session, error) {
	deadline := time.Now().Add(b.polling.Timeout)
	for {
		found, err := b.resolve.FindByPrefix(prefix)
		if err == nil || !errors.Is(err, session.ErrNotFound) || time.Now().After(deadline) {
			return found, err
		}
		if err := sleep(ctx, b.polling.Interval); err != nil {
			return session.Session{}, err
		}
	}
}

func (b *Background) env() []string {
	return slices.DeleteFunc(b.environ(), func(entry string) bool {
		return slices.ContainsFunc(scrubbedEnv, func(prefix string) bool { return strings.HasPrefix(entry, prefix) })
	})
}

func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
