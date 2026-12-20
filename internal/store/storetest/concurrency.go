package storetest

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

const (
	concurrentWriters = 3
	createsPerWriter  = 20
)

// testConcurrentPlacement places items at the top of one list from several
// connections at once. Every write must succeed, since conflict is only
// for a stale expected_updated_at, and no two items may share a rank.
func testConcurrentPlacement(t *testing.T, connect Connect) {
	writers := make([]app.Store, concurrentWriters)
	for i := range writers {
		writers[i] = connect(t)
	}
	t.Cleanup(func() {
		for _, w := range writers {
			w.Close()
		}
	})
	work := newList(t, writers[0], "Work")

	errs := make(chan error, concurrentWriters*createsPerWriter)
	release := make(chan struct{})
	var wg sync.WaitGroup
	for w, st := range writers {
		for i := range createsPerWriter {
			draft := draftItem(t, work.ID, domain.ItemDraft{Title: fmt.Sprintf("writer %d item %d", w, i)})
			wg.Go(func() {
				<-release
				_, err := st.Items().Create(context.Background(), work.ID, domain.PlaceTop(), []domain.Item{draft})
				errs <- err
			})
		}
	}
	close(release)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("a create while others write the same list: %v", err)
		}
	}

	items := listItems(t, writers[0], work.ID, domain.ItemFilter{})
	ranks := make(map[string]int64, len(items))
	for _, it := range items {
		if other, taken := ranks[it.Rank]; taken {
			t.Errorf("items %d and %d share rank %q", other, it.ID, it.Rank)
		}
		ranks[it.Rank] = it.ID
	}
	if want := concurrentWriters * createsPerWriter; len(items) != want {
		t.Errorf("the list holds %d items, want %d", len(items), want)
	}
}
