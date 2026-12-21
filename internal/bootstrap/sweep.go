package bootstrap

import (
	"context"
	"time"
)

// sweepWaitAtExit bounds how long a closing session waits for the
// retention sweep it started, so a short command never lingers long.
const sweepWaitAtExit = 2 * time.Second

type sweeper interface {
	Sweep(ctx context.Context) error
}

// backgroundSweep is the retention sweep a session starts when it opens
// the store. It runs beside the session's own requests.
type backgroundSweep struct {
	cancel context.CancelFunc
	done   chan struct{}
}

func startSweep(ctx context.Context, s sweeper) *backgroundSweep {
	ctx, cancel := context.WithCancel(ctx)
	sweep := &backgroundSweep{cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(sweep.done)
		_ = s.Sweep(ctx) // a failed sweep is logged, and the next process tries again
	}()
	return sweep
}

// stop waits up to wait for the sweep to finish, then cancels it and
// waits for it to return, so the store is never closed under it.
func (s *backgroundSweep) stop(wait time.Duration) {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-s.done:
	case <-timer.C:
	}
	s.cancel()
	<-s.done
}
