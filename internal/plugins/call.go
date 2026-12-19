package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/zion-off/blanc/internal/app"
)

var errClosed = errors.New("plugins are closed")

type exchange struct {
	verb     string
	action   string
	input    any
	limit    time.Duration
	since    time.Time
	decode   func(value []byte) ([]any, error)
	progress func(text string)
	attrs    []any
}

func (x exchange) args() []string {
	if x.action == "" {
		return []string{x.verb}
	}
	return []string{x.verb, x.action}
}

type plugin struct {
	spec     Spec
	position int
	path     string
	missing  error
	env      []string
	exec     executor
	cache    *cache
	log      *slog.Logger
	mu       sync.Mutex
	latest   *describing
	calls    *runningCalls
}

func (p *plugin) call(ctx context.Context, x exchange) error {
	attrs := []any{"plugin", p.spec.Name, "verb", x.verb}
	if d, ok := p.known(); ok && d.version != "" {
		attrs = append(attrs, "version", d.version)
	}
	if x.action != "" {
		attrs = append(attrs, "action", x.action)
	}
	attrs = append(attrs, x.attrs...)
	if !p.calls.begin() {
		p.log.InfoContext(ctx, "plugin call skipped", append(attrs, "outcome", outcomeClosed)...)
		return fmt.Errorf("%s: %w", p.spec.Name, errClosed)
	}
	defer p.calls.end()
	var stdin []byte
	if x.input != nil {
		var err error
		if stdin, err = json.Marshal(x.input); err != nil {
			p.log.ErrorContext(ctx, "plugin call failed", append(attrs, "outcome", outcomeFailed, "error", err)...)
			return fmt.Errorf("%s: %w", p.spec.Name, err)
		}
	}
	started := time.Now()
	since := x.since
	if since.IsZero() {
		since = started
	}
	callCtx, cancel := context.WithDeadline(ctx, since.Add(x.limit))
	defer cancel()
	out := newOutput(stdoutLimit, loggedReports{ctx: ctx, log: p.log, attrs: slices.Clip(attrs), relay: x.progress})
	res, err := p.exec.execute(callCtx, invocation{path: p.path, args: x.args(), stdin: stdin, env: p.env, stdout: out})
	value, decodeErr := out.close()
	attrs = append(attrs, "limit", x.limit, "duration", time.Since(started), "exit_code", res.exitCode)
	if stderr := strings.TrimSpace(res.stderr); stderr != "" {
		attrs = append(attrs, "stderr", stderr)
	}
	if res.streamsHeld {
		attrs = append(attrs, "streams_held_open", true)
	}
	if err != nil {
		outcome, reason := failureOf(ctx, callCtx, x.limit, res, err)
		p.log.Log(ctx, failureLevel(outcome), "plugin call failed", append(attrs, "outcome", outcome)...)
		return p.failure(res, reason)
	}
	if out.cut {
		reason := fmt.Sprintf("output exceeds %d MiB", stdoutLimit>>20)
		p.log.WarnContext(ctx, "plugin call failed", append(attrs, "outcome", outcomeInvalidOutput, "error", reason)...)
		return fmt.Errorf("%s: %s", p.spec.Name, reason)
	}
	if x.decode != nil {
		var counts []any
		if decodeErr == nil {
			counts, decodeErr = x.decode(value)
		}
		if decodeErr != nil {
			reason := describeOutputError(decodeErr)
			p.log.WarnContext(ctx, "plugin call failed", append(attrs, "outcome", outcomeInvalidOutput, "error", reason)...)
			return fmt.Errorf("%s: %s", p.spec.Name, reason)
		}
		attrs = append(attrs, counts...)
	}
	p.log.InfoContext(ctx, "plugin called", append(attrs, "outcome", "ok")...)
	return nil
}

const (
	outcomeCancelled     = "cancelled"
	outcomeTimedOut      = "timed out"
	outcomeFailed        = "failed"
	outcomeInvalidOutput = "invalid output"
	outcomeClosed        = "closed"
)

func failureLevel(outcome string) slog.Level {
	if outcome == outcomeCancelled {
		return slog.LevelInfo
	}
	return slog.LevelWarn
}

func failureOf(ctx, callCtx context.Context, limit time.Duration, res result, err error) (outcome, reason string) {
	var exit interface{ ExitCode() int }
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		return outcomeCancelled, outcomeCancelled
	case ctx.Err() != nil:
		return outcomeTimedOut, "timed out at the caller's deadline"
	case errors.Is(callCtx.Err(), context.DeadlineExceeded):
		return outcomeTimedOut, "timed out after " + limit.String()
	case errors.As(err, &exit) && res.exitCode >= 0:
		return outcomeFailed, fmt.Sprintf("exited with status %d", res.exitCode)
	}
	return outcomeFailed, err.Error()
}

func (p *plugin) relay(ctx context.Context) func(string) {
	return func(text string) { app.ReportProgress(ctx, app.Report{Source: p.spec.Name, Text: text}) }
}

func (p *plugin) failure(res result, reason string) error {
	if line := firstLine(res.stderr); line != "" {
		return fmt.Errorf("%s: %s", p.spec.Name, line)
	}
	return fmt.Errorf("%s: %s", p.spec.Name, reason)
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	return strings.TrimSpace(line)
}

func describeOutputError(err error) string {
	var syntax *json.SyntaxError
	var typed *json.UnmarshalTypeError
	switch {
	case errors.As(err, &syntax):
		return fmt.Sprintf("output is not valid JSON (offset %d)", syntax.Offset)
	case errors.As(err, &typed):
		return fmt.Sprintf("output field %q is not a %s", typed.Field, typed.Type)
	case errors.Is(err, io.ErrUnexpectedEOF):
		return "output is not valid JSON (it ends inside a value)"
	}
	return err.Error()
}
