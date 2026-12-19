package app

import (
	"context"
	"strings"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

type ChangeChecker interface {
	Check(ctx context.Context, events []domain.Event) Verdict
}

type Verdict struct {
	Refusals []Refusal
	Failures []FailedCheck
}

type Refusal struct {
	Source string
	Reason string
}

func (r Refusal) String() string { return r.Source + " refused: " + r.Reason }

type FailedCheck struct {
	Source string
	Reason string
}

func (f FailedCheck) String() string { return "saved without " + f.Check() }

func (f FailedCheck) Check() string { return f.Source + "'s check: " + f.Reason }

type RefusedError struct {
	Refusals []Refusal
}

func (e *RefusedError) Error() string { return strings.Join(e.Lines(), "; ") }

func (e *RefusedError) Lines() []string {
	lines := make([]string, len(e.Refusals))
	for i, r := range e.Refusals {
		lines[i] = r.String()
	}
	return lines
}

type failedChecksKey struct{}

func WithFailedChecks(ctx context.Context, to func(FailedCheck)) context.Context {
	return context.WithValue(ctx, failedChecksKey{}, to)
}

func reportFailedCheck(ctx context.Context, f FailedCheck) {
	if to, ok := ctx.Value(failedChecksKey{}).(func(FailedCheck)); ok {
		to(f)
	}
}

type checkStopKey struct{}

func WithCheckStop(ctx context.Context, stop <-chan struct{}) context.Context {
	return context.WithValue(ctx, checkStopKey{}, stop)
}

func checkStop(ctx context.Context) (<-chan struct{}, bool) {
	stop, ok := ctx.Value(checkStopKey{}).(<-chan struct{})
	return stop, ok
}

func checkContext(ctx context.Context) (context.Context, context.CancelFunc) {
	checking, cancel := context.WithCancel(ctx)
	if stop, ok := checkStop(ctx); ok {
		go func() {
			select {
			case <-stop:
				cancel()
			case <-checking.Done():
			}
		}()
	}
	return checking, cancel
}

func checksStopped(ctx context.Context) bool {
	stop, ok := checkStop(ctx)
	if !ok {
		return false
	}
	select {
	case <-stop:
		return true
	default:
		return false
	}
}

type noChecks struct{}

func (noChecks) Check(context.Context, []domain.Event) Verdict { return Verdict{} }

func noCheckLimit() time.Duration { return 0 }

type recording struct {
	rec      Recorder
	failures []FailedCheck
}

func (c *recording) check(ctx context.Context, events ...domain.Event) error {
	stamped := make([]domain.Event, len(events))
	for i, e := range events {
		stamped[i] = c.rec.stamp(e)
	}
	checking, cancel := checkContext(ctx)
	defer cancel()
	verdict := c.rec.checker.Check(checking, stamped)
	if err := checking.Err(); err != nil {
		return err
	}
	if checksStopped(ctx) {
		return context.Canceled
	}
	if len(verdict.Refusals) > 0 {
		return &RefusedError{Refusals: verdict.Refusals}
	}
	c.failures = verdict.Failures
	return nil
}

func (c *recording) publish(ctx context.Context, events ...domain.Event) {
	for _, e := range events {
		c.rec.sink.Publish(ctx, c.rec.stamp(e))
	}
	for _, f := range c.failures {
		reportFailedCheck(ctx, f)
	}
}
