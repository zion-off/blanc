// Package background runs work beside a process's own and stops it without
// closing anything under it.
package background

import (
	"context"
	"time"
)

// Task is work running in its own goroutine.
type Task struct {
	cancel context.CancelFunc
	done   chan struct{}
}

// Start runs work in its own goroutine, with a context that ends when ctx
// does or when the task is stopped.
func Start(ctx context.Context, work func(context.Context)) *Task {
	ctx, cancel := context.WithCancel(ctx)
	t := &Task{cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(t.done)
		work(ctx)
	}()
	return t
}

// Stop gives the work up to grace to finish on its own, then ends its
// context and waits for it to return, so what it uses can be closed next.
func (t *Task) Stop(grace time.Duration) {
	if grace > 0 {
		timer := time.NewTimer(grace)
		defer timer.Stop()
		select {
		case <-t.done:
		case <-timer.C:
		}
	}
	t.cancel()
	<-t.done
}
