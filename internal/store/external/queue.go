package external

import (
	"sync"

	"github.com/zion-off/blanc/internal/domain"
)

type changeQueue struct {
	mu     sync.Mutex
	items  []domain.Change
	wake   chan struct{}
	done   chan struct{}
	closed bool
}

func newChangeQueue() *changeQueue {
	return &changeQueue{wake: make(chan struct{}, 1), done: make(chan struct{})}
}

func (q *changeQueue) push(c domain.Change) {
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		return
	}
	q.items = append(q.items, c)
	q.mu.Unlock()
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

func (q *changeQueue) pop() (domain.Change, bool) {
	for {
		q.mu.Lock()
		if q.closed {
			q.mu.Unlock()
			return domain.Change{}, false
		}
		if len(q.items) > 0 {
			c := q.items[0]
			q.items = q.items[1:]
			q.mu.Unlock()
			return c, true
		}
		q.mu.Unlock()
		select {
		case <-q.wake:
		case <-q.done:
		}
	}
}

func (q *changeQueue) close() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return
	}
	q.closed = true
	q.items = nil
	close(q.done)
}
