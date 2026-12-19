package terminal

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/zion-off/blanc/plugins/claude-code/internal/execx"
	"github.com/zion-off/blanc/plugins/claude-code/internal/session"
	"github.com/zion-off/blanc/plugins/claude-code/internal/text"
)

const (
	windowNameLimit = 30
	tmuxPaneEnv     = "TMUX_PANE"
)

type TmuxOptions struct {
	Bin     string   `toml:"bin"`
	Args    []string `toml:"args"`
	Session string   `toml:"session"`
}

type Tmux struct {
	opts   TmuxOptions
	claude Claude
	runner execx.Runner
	getenv func(string) string
	log    *slog.Logger
}

func NewTmux(opts TmuxOptions, claude Claude, runner execx.Runner, getenv func(string) string, log *slog.Logger) *Tmux {
	if opts.Bin == "" {
		opts.Bin = "tmux"
	}
	return &Tmux{opts: opts, claude: claude, runner: runner, getenv: getenv, log: log}
}

func (t *Tmux) Start(ctx context.Context, spec StartSpec) (Started, error) {
	session, err := t.session(ctx)
	if err != nil {
		return Started{}, err
	}
	prompt, err := spec.Prompt(spec.SessionID)
	if err != nil {
		return Started{}, fmt.Errorf("build the prompt: %w", err)
	}
	argv := t.claude.start(spec, prompt)
	if err := t.newWindow(ctx, session, text.OneLine(spec.Name, windowNameLimit), spec.Cwd, argv); err != nil {
		return Started{}, err
	}
	return Started{SessionID: spec.SessionID, PromptDelivered: true}, nil
}

func (t *Tmux) Resume(ctx context.Context, spec ResumeSpec) error {
	session, err := t.session(ctx)
	if err != nil {
		return err
	}
	return t.newWindow(ctx, session, "claude", spec.Cwd, t.claude.resume(spec, false))
}

func (t *Tmux) Focus(ctx context.Context, target session.Session) error {
	session, window, pane, ok := splitTarget(target.Tmux)
	if !ok {
		return fmt.Errorf("session %s has no tmux pane: %w", target.ID, ErrUnsupported)
	}
	for _, args := range [][]string{
		{"select-window", "-t", window},
		{"select-pane", "-t", pane},
		{"switch-client", "-t", session},
	} {
		if _, err := t.tmux(ctx, args...); err != nil {
			return fmt.Errorf("focus %s: %w", target.Tmux, err)
		}
	}
	t.log.Info("tmux pane focused", "session", target.ID, "target", target.Tmux)
	return nil
}

func (t *Tmux) session(ctx context.Context) (string, error) {
	if t.opts.Session != "" {
		if _, err := t.tmux(ctx, "has-session", "-t", t.opts.Session); err != nil {
			t.log.Warn("configured tmux session unavailable", "session", t.opts.Session, "error", err)
			return "", fmt.Errorf("tmux session %q: %w", t.opts.Session, ErrUnavailable)
		}
		return t.opts.Session, nil
	}
	pane := t.getenv(tmuxPaneEnv)
	if pane == "" {
		return "", fmt.Errorf("not running inside tmux and no session configured: %w", ErrUnavailable)
	}
	result, err := t.tmux(ctx, "display-message", "-p", "-t", pane, "#{session_name}")
	if err != nil {
		return "", fmt.Errorf("find the tmux session of pane %s: %w", pane, ErrUnavailable)
	}
	name := strings.TrimSpace(string(result.Stdout))
	t.log.Info("tmux session chosen from the current pane", "pane", pane, "tmux_session", name)
	return name, nil
}

func (t *Tmux) newWindow(ctx context.Context, session, name, cwd string, argv []string) error {
	args := []string{"new-window", "-d", "-t", session + ":", "-n", name}
	if cwd != "" {
		args = append(args, "-c", cwd)
	}
	args = append(args, "--")
	args = append(args, argv...)
	if _, err := t.tmux(ctx, args...); err != nil {
		return fmt.Errorf("open a tmux window in %s: %w", session, err)
	}
	t.log.Info("tmux window opened", "tmux_session", session, "window", name, "cwd", cwd)
	return nil
}

func (t *Tmux) tmux(ctx context.Context, args ...string) (execx.Result, error) {
	return t.runner.Run(ctx, execx.Command{Name: t.opts.Bin, Args: append(append([]string{}, t.opts.Args...), args...)})
}

func splitTarget(target string) (session, window, pane string, ok bool) {
	session, rest, found := strings.Cut(target, ":")
	if !found {
		return "", "", "", false
	}
	window, pane, found = strings.Cut(rest, ".")
	if !found || session == "" || window == "" || pane == "" {
		return "", "", "", false
	}
	return session, window, pane, true
}
