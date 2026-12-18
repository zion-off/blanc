package app

import (
	"context"
	"sync"
)

// listLocks serializes rank allocation and the write that uses it within
// one process, so two operations on the same list never pick the same rank.
type listLocks struct {
	mu    sync.Mutex
	locks map[int64]*listLock
}

type listLock struct {
	held  chan struct{}
	users int
}

func (l *listLocks) lock(ctx context.Context, listID int64) (unlock func(), err error) {
	l.mu.Lock()
	if l.locks == nil {
		l.locks = map[int64]*listLock{}
	}
	lk := l.locks[listID]
	if lk == nil {
		lk = &listLock{held: make(chan struct{}, 1)}
		l.locks[listID] = lk
	}
	lk.users++
	l.mu.Unlock()
	select {
	case lk.held <- struct{}{}:
		return func() { <-lk.held; l.release(listID, lk) }, nil
	case <-ctx.Done():
		l.release(listID, lk)
		return nil, ctx.Err()
	}
}

func (l *listLocks) release(listID int64, lk *listLock) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if lk.users--; lk.users == 0 {
		delete(l.locks, listID)
	}
}
