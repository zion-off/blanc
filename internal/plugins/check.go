package plugins

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

var errInvalidRefusal = errors.New("refuse must be one line of text")

type Checker struct{ set *Set }

func NewChecker(set *Set) *Checker { return &Checker{set: set} }

func (c *Checker) Check(ctx context.Context, events []domain.Event) app.Verdict {
	started := time.Now()
	d := newDelivery(events[0])
	names := make([]string, len(events))
	for i, e := range events {
		names[i] = e.Name
	}
	found := c.set.found()
	answers := make([]app.Verdict, len(found))
	asked := make([]bool, len(found))
	var wg sync.WaitGroup
	for i, p := range found {
		wg.Go(func() { answers[i], asked[i] = p.check(ctx, d, names) })
	}
	wg.Wait()
	var verdict app.Verdict
	for _, a := range answers {
		verdict.Refusals = append(verdict.Refusals, a.Refusals...)
		verdict.Failures = append(verdict.Failures, a.Failures...)
	}
	if checked := countTrue(asked); checked > 0 {
		c.set.log.DebugContext(ctx, "change checked", append(d.recordAttrs(), "event", d.name, "plugins", checked,
			"refusals", len(verdict.Refusals), "failures", len(verdict.Failures), "duration", time.Since(started))...)
	}
	return verdict
}

func (c *Checker) Limit() time.Duration {
	var longest time.Duration
	for _, p := range c.set.found() {
		if p.mayCheck() {
			longest = max(longest, p.spec.CheckTimeout())
		}
	}
	return longest
}

func (p *plugin) mayCheck() bool {
	d, known := p.known()
	return !known || len(d.check) > 0
}

func countTrue(values []bool) int {
	n := 0
	for _, v := range values {
		if v {
			n++
		}
	}
	return n
}

func (p *plugin) check(ctx context.Context, d delivery, names []string) (verdict app.Verdict, asked bool) {
	if p.authored(d) {
		return app.Verdict{}, false
	}
	var refusal string
	x := exchange{
		verb:     "check",
		limit:    p.spec.CheckTimeout(),
		since:    time.Now(),
		input:    p.payload(d),
		progress: p.relay(ctx),
		attrs:    append(d.recordAttrs(), "event", d.name),
		decode: func(value []byte) ([]any, error) {
			var out struct {
				Refuse *string `json:"refuse"`
			}
			if err := decodeJSON(value, &out); err != nil {
				return nil, err
			}
			if out.Refuse == nil {
				return []any{"refused", false}, nil
			}
			if !isLine(*out.Refuse) {
				return nil, errInvalidRefusal
			}
			refusal = strings.TrimSpace(*out.Refuse)
			return []any{"refused", true}, nil
		},
	}
	if described, err := p.describedFor(ctx, x); err != nil || !described.checks(names) {
		return app.Verdict{}, false
	}
	if err := p.call(ctx, x); err != nil {
		return app.Verdict{Failures: []app.FailedCheck{{Source: p.spec.Name, Reason: err.Error()}}}, true
	}
	if refusal == "" {
		return app.Verdict{}, true
	}
	return app.Verdict{Refusals: []app.Refusal{{Source: p.spec.Name, Reason: refusal}}}, true
}
