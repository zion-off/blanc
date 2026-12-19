package app

import (
	"context"
	"strings"

	"github.com/zion-off/blanc/internal/domain"
)

type ChangeChecker interface {
	Check(ctx context.Context, events []domain.Event) Verdict
}

type Verdict struct {
	Refusals []Refusal
}

type Refusal struct {
	Source string
	Reason string
}

func (r Refusal) String() string { return r.Source + " refused: " + r.Reason }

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

type noChecks struct{}

func (noChecks) Check(context.Context, []domain.Event) Verdict { return Verdict{} }

type recording struct {
	rec Recorder
}

func (c *recording) check(ctx context.Context, events ...domain.Event) error {
	stamped := make([]domain.Event, len(events))
	for i, e := range events {
		stamped[i] = c.rec.stamp(e)
	}
	verdict := c.rec.checker.Check(ctx, stamped)
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(verdict.Refusals) > 0 {
		return &RefusedError{Refusals: verdict.Refusals}
	}
	return nil
}

func (c *recording) publish(ctx context.Context, events ...domain.Event) {
	for _, e := range events {
		c.rec.Publish(ctx, e)
	}
}
