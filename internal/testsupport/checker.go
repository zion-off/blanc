package testsupport

import (
	"context"
	"sync"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

type Checker struct {
	mu      sync.Mutex
	answer  app.Verdict
	reports []app.Report
	during  func(ctx context.Context)
	asked   [][]domain.Event
}

func (c *Checker) Answer(answer app.Verdict, reports ...app.Report) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.answer, c.reports = answer, reports
}

func (c *Checker) During(fn func(ctx context.Context)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.during = fn
}

func (c *Checker) Hold() (release func()) {
	released := make(chan struct{})
	c.During(func(ctx context.Context) {
		select {
		case <-released:
		case <-ctx.Done():
		}
	})
	return sync.OnceFunc(func() { close(released) })
}

func (c *Checker) Asked() [][]domain.Event {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([][]domain.Event(nil), c.asked...)
}

func (c *Checker) Check(ctx context.Context, events []domain.Event) app.Verdict {
	c.mu.Lock()
	c.asked = append(c.asked, events)
	answer, reports, during := c.answer, c.reports, c.during
	c.mu.Unlock()
	for _, r := range reports {
		app.ReportProgress(ctx, r)
	}
	if during != nil {
		during(ctx)
	}
	return answer
}
