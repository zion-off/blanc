package storetest

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

// unknownID names no list or item in any case: no case creates that many.
const unknownID = 9999

func newList(t *testing.T, st app.Store, name string) domain.List {
	t.Helper()
	l, err := domain.NewList(name, "", domain.UserAuthor, epoch)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Lists().Create(context.Background(), &l); err != nil {
		t.Fatalf("create list %q: %v", name, err)
	}
	return l
}

func draftItem(t *testing.T, listID int64, draft domain.ItemDraft) domain.Item {
	t.Helper()
	it, err := domain.NewItem(listID, draft, domain.UserAuthor, epoch)
	if err != nil {
		t.Fatal(err)
	}
	return it
}

func draftItems(t *testing.T, listID int64, titles ...string) []domain.Item {
	t.Helper()
	items := make([]domain.Item, len(titles))
	for i, title := range titles {
		items[i] = draftItem(t, listID, domain.ItemDraft{Title: title})
	}
	return items
}

// createWritten creates items that must be created and returns the
// outcome of the write.
func createWritten(t *testing.T, st app.Store, listID int64, at domain.Placement, items ...domain.Item) domain.ItemsWritten {
	t.Helper()
	written, err := st.Items().Create(context.Background(), listID, at, items)
	if err != nil {
		t.Fatalf("create items in list %d: %v", listID, err)
	}
	checkWritten(t, "items.create", written, len(items))
	return written
}

func createItems(t *testing.T, st app.Store, listID int64, at domain.Placement, items ...domain.Item) []domain.Item {
	t.Helper()
	return createWritten(t, st, listID, at, items...).Items
}

func placeItem(t *testing.T, st app.Store, listID int64, at domain.Placement, title, status string) domain.Item {
	t.Helper()
	return createItems(t, st, listID, at, draftItem(t, listID, domain.ItemDraft{Title: title, Status: status}))[0]
}

func newItem(t *testing.T, st app.Store, listID int64, title, status string) domain.Item {
	t.Helper()
	return placeItem(t, st, listID, domain.PlaceBottom(), title, status)
}

func getItem(t *testing.T, st app.Store, id int64) domain.Item {
	t.Helper()
	items, err := st.Items().Get(context.Background(), []int64{id})
	if err != nil || len(items) != 1 {
		t.Fatalf("get item %d = %+v, %v", id, items, err)
	}
	return items[0]
}

// updateItem writes one item and returns it as stored, or the error of
// the write.
func updateItem(t *testing.T, st app.Store, it domain.Item, readAt time.Time) (domain.Item, error) {
	t.Helper()
	written, err := st.Items().Update(context.Background(), []domain.ItemUpdate{{Item: it, ReadAt: readAt}})
	if err != nil {
		return domain.Item{}, err
	}
	return checkWritten(t, "items.update", written, 1)[0], nil
}

// updateItems applies a batch update that must succeed.
func updateItems(t *testing.T, st app.Store, updates ...domain.ItemUpdate) domain.ItemsWritten {
	t.Helper()
	written, err := st.Items().Update(context.Background(), updates)
	if err != nil {
		t.Fatalf("update items: %v", err)
	}
	checkWritten(t, "items.update", written, len(updates))
	return written
}

// checkWritten stops the case when a batch write returned another number
// of items than it had entries, so later checks never index past them.
func checkWritten(t *testing.T, method string, written domain.ItemsWritten, entries int) []domain.Item {
	t.Helper()
	if len(written.Items) != entries {
		t.Fatalf("%s returned %d items for %d entries: %+v", method, len(written.Items), entries, written.Items)
	}
	return written.Items
}

func listItems(t *testing.T, st app.Store, listID int64, filter domain.ItemFilter) []domain.Item {
	t.Helper()
	lists, err := st.Items().ByLists(context.Background(), domain.ListsOf(listID), filter)
	if err != nil || len(lists) != 1 || lists[0].ListID != listID {
		t.Fatalf("items of list %d = %+v, %v", listID, lists, err)
	}
	return lists[0].Items
}

func idsOf(items []domain.Item) []int64 {
	ids := make([]int64, len(items))
	for i, it := range items {
		ids[i] = it.ID
	}
	return ids
}

func assertOrder(t *testing.T, st app.Store, listID int64, want ...int64) {
	t.Helper()
	items := listItems(t, st, listID, domain.ItemFilter{})
	got := idsOf(items)
	if !slices.Equal(got, want) {
		t.Errorf("list %d is in order %v, want %v (items %+v)", listID, got, want, items)
	}
}

func listReadAt(t *testing.T, st app.Store, id int64) time.Time {
	t.Helper()
	l, err := st.Lists().Get(context.Background(), id)
	if err != nil {
		t.Fatalf("get list %d: %v", id, err)
	}
	return l.UpdatedAt
}

func next(t *testing.T, sub app.Subscription) domain.Change {
	t.Helper()
	select {
	case c, ok := <-sub.Changes():
		if !ok {
			t.Fatal("subscription closed unexpectedly")
		}
		return c
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for a change")
		return domain.Change{}
	}
}
