package hooks

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

type Runner struct {
	specs []Spec
	exec  Executor
	log   *slog.Logger
	wg    sync.WaitGroup
}

func NewRunner(specs []Spec, exec Executor, log *slog.Logger) *Runner {
	return &Runner{specs: specs, exec: exec, log: log.With("component", "hooks")}
}

func (r *Runner) Publish(ctx context.Context, event domain.Event) {
	payload, err := encode(event)
	if err != nil {
		r.log.ErrorContext(ctx, "encode hook payload failed", "event", event.Name, "error", err)
		return
	}
	detached := context.WithoutCancel(ctx)
	env := environment(event)
	for _, spec := range r.specs {
		if !spec.Matches(event) {
			continue
		}
		r.wg.Add(1)
		go r.run(detached, spec, event.Name, payload, env)
	}
}

func (r *Runner) run(ctx context.Context, spec Spec, event string, payload []byte, env []string) {
	defer r.wg.Done()
	ctx, cancel := context.WithTimeout(ctx, spec.timeout())
	defer cancel()

	started := time.Now()
	result, err := r.exec.Execute(ctx, spec.Run, payload, env)
	attrs := []any{"event", event, "run", spec.Run, "duration", time.Since(started), "exit_code", result.ExitCode}
	if err != nil {
		r.log.WarnContext(ctx, "hook failed", append(attrs, "error", err, "output", strings.TrimSpace(result.Output))...)
		return
	}
	r.log.InfoContext(ctx, "hook ran", append(attrs, "output", strings.TrimSpace(result.Output))...)
}

func (r *Runner) Close() error {
	r.wg.Wait()
	return nil
}
