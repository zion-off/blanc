package external

import (
	"testing"

	"github.com/zion-off/blanc/internal/domain"
)

func TestChangeQueueDropsItsBacklogForAResyncWhenFull(t *testing.T) {
	q := newChangeQueue(3)
	for i := range 3 {
		if q.push(domain.Change{Op: domain.OpCreated, Ref: string(rune('a' + i))}) {
			t.Fatalf("push %d overflowed a queue with room", i)
		}
	}
	if !q.push(domain.Change{Op: domain.OpCreated, Ref: "d"}) {
		t.Fatal("a push to a full queue did not report the overflow")
	}
	if c, _ := q.pop(); c.Op != domain.OpResync {
		t.Fatalf("after an overflow the reader got %+v, want a resync", c)
	}
	q.push(domain.Change{Op: domain.OpUpdated, Ref: "e"})
	if c, _ := q.pop(); c.Ref != "e" {
		t.Errorf("after the resync the reader got %+v, want the next change", c)
	}
	q.close()
	if _, ok := q.pop(); ok {
		t.Error("pop after close returned a change")
	}
}
