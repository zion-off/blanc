package external

import (
	"sync"

	"github.com/zion-off/blanc/internal/domain"
)

// maxQueuedChanges is how many changes a subscription holds for a reader
// that has not taken them yet.
const maxQueuedChanges = 1024

// changeQueue holds the changes of a subscription until its reader takes
// them. It holds at most limit: a change that arrives when it is full drops
// the whole backlog for a single resync, which tells the reader to reload.
type changeQueue struct {
	limit  int
	mu     sync.Mutex
	items  []domain.Change
	wake   chan struct{}
	done   chan struct{}
	closed bool
}

func newChangeQueue(limit int) *changeQueue {
	return &changeQueue{limit: limit, wake: make(chan struct{}, 1), done: make(chan struct{})}
}

// push queues c and reports whether the backlog was dropped to make room.
func (q *changeQueue) push(c domain.Change) (overflowed bool) {
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		return false
	}
	if len(q.items) >= q.limit {
		q.items, overflowed = []domain.Change{{Op: domain.OpResync}}, true
	} else {
		q.items = append(q.items, c)
	}
	q.mu.Unlock()
	select {
	case q.wake <- struct{}{}:
	default:
	}
	return overflowed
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
