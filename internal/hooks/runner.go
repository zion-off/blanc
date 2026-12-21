package hooks

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

const maxConcurrentHooks = 8

type Runner struct {
	specs     []Spec
	exec      Executor
	log       *slog.Logger
	slots     chan struct{}
	interrupt <-chan struct{}

	mu     sync.Mutex
	closed bool
	wg     sync.WaitGroup
}

type Option func(*Runner)

func WithInterrupt(done <-chan struct{}) Option {
	return func(r *Runner) { r.interrupt = done }
}

func NewRunner(specs []Spec, exec Executor, log *slog.Logger, opts ...Option) *Runner {
	r := &Runner{specs: specs, exec: exec, log: log.With("component", "hooks"), slots: make(chan struct{}, maxConcurrentHooks)}
	for _, opt := range opts {
		opt(r)
	}
	return r
}

// Publish runs the hooks that match each event of a change.
func (r *Runner) Publish(ctx context.Context, events ...domain.Event) {
	for _, event := range events {
		r.publish(ctx, event)
	}
}

func (r *Runner) publish(ctx context.Context, event domain.Event) {
	var matched []Spec
	for _, spec := range r.specs {
		if spec.Matches(event) {
			matched = append(matched, spec)
		}
	}
	if len(matched) == 0 {
		return
	}
	payload, err := encode(event)
	if err != nil {
		r.log.ErrorContext(ctx, "encode hook payload failed", "event", event.Name, "error", err)
		return
	}
	detached := context.WithoutCancel(ctx)
	env := environment(event)
	queued := time.Now()

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		r.log.WarnContext(ctx, "hooks skipped: event published after shutdown", "event", event.Name, "hooks", len(matched))
		return
	}
	for _, spec := range matched {
		r.wg.Add(1)
		go r.run(detached, spec, event.Name, payload, env, queued)
	}
}

func (r *Runner) run(ctx context.Context, spec Spec, event string, payload []byte, env []string, queued time.Time) {
	defer r.wg.Done()
	if !r.acquire() {
		r.log.WarnContext(ctx, "hook skipped: interrupted before it started", "event", event, "run", spec.Run, "waited", time.Since(queued))
		return
	}
	defer r.release()
	waited := time.Since(queued)

	ctx, cancel := context.WithTimeout(ctx, spec.timeout())
	defer cancel()

	started := time.Now()
	result, err := r.exec.Execute(ctx, spec.Run, payload, env)
	attrs := []any{"event", event, "run", spec.Run, "waited", waited, "duration", time.Since(started), "exit_code", result.ExitCode}
	if err != nil {
		r.log.WarnContext(ctx, "hook failed", append(attrs, "error", err, "output", strings.TrimSpace(result.Output))...)
		return
	}
	r.log.InfoContext(ctx, "hook ran", append(attrs, "output", strings.TrimSpace(result.Output))...)
}

func (r *Runner) acquire() bool {
	select {
	case <-r.interrupt:
		return false
	case r.slots <- struct{}{}:
	}
	select {
	case <-r.interrupt:
		r.release()
		return false
	default:
		return true
	}
}

func (r *Runner) release() { <-r.slots }

func (r *Runner) Close() error {
	r.mu.Lock()
	r.closed = true
	r.mu.Unlock()
	r.wg.Wait()
	return nil
}
