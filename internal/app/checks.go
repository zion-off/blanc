package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"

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

// maxConcurrentChecks bounds how many changes of one batch are checked at
// once.
const maxConcurrentChecks = 8

// pendingChange is one change of a batch before it is written: the item it
// names, 0 for a new one, the events it will publish, and the status it
// gives the item, or "" when the item keeps its status.
type pendingChange struct {
	id     int64
	events []domain.Event
	status string
}

// check asks the checker about one change, with the events it will publish.
func (c *recording) check(ctx context.Context, events ...domain.Event) error {
	failures, err := c.verdict(ctx, events)
	if err != nil {
		return err
	}
	c.failures = failures
	return nil
}

// checkBatch asks the checker about every change of a batch, several at a
// time. The first refusal stops the checks still running or waiting, and
// the batch fails as the entry of the lowest refused change, so nothing of
// it may be written.
func (c *recording) checkBatch(ctx context.Context, batch []pendingChange) error {
	failures := make([][]FailedCheck, len(batch))
	errs := make([]error, len(batch))
	group, checking := errgroup.WithContext(ctx)
	group.SetLimit(maxConcurrentChecks)
	for i, change := range batch {
		group.Go(func() error {
			if checking.Err() != nil {
				return nil
			}
			failures[i], errs[i] = c.verdict(checking, change.events)
			return errs[i]
		})
	}
	_ = group.Wait()
	for i, err := range errs {
		if err != nil && !stoppedByAnotherCheck(ctx, err) {
			return domain.InEntry(i, batch[i].id, err)
		}
	}
	c.failures = slices.Concat(failures...)
	return nil
}

// stoppedByAnotherCheck reports whether a check failed only because another
// check of its batch stopped it, rather than because the caller gave up.
func stoppedByAnotherCheck(ctx context.Context, err error) bool {
	return errors.Is(err, context.Canceled) && ctx.Err() == nil && !checksStopped(ctx)
}

func (c *recording) verdict(ctx context.Context, events []domain.Event) ([]FailedCheck, error) {
	stamped := make([]domain.Event, len(events))
	for i, e := range events {
		stamped[i] = c.rec.stamp(e)
	}
	checking, cancel := checkContext(ctx)
	defer cancel()
	verdict := c.rec.checker.Check(checking, stamped)
	if err := checking.Err(); err != nil {
		return nil, err
	}
	if checksStopped(ctx) {
		return nil, context.Canceled
	}
	if len(verdict.Refusals) > 0 {
		return nil, &RefusedError{Refusals: verdict.Refusals}
	}
	return verdict.Failures, nil
}

func (c *recording) publish(ctx context.Context, events ...domain.Event) {
	for _, e := range events {
		c.rec.sink.Publish(ctx, c.rec.stamp(e))
	}
	for _, f := range c.failures {
		reportFailedCheck(ctx, f)
	}
}
