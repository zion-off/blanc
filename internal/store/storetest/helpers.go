package storetest

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/rank"
)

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
	it, err := domain.NewItem(listID, draft, "", domain.UserAuthor, epoch)
	if err != nil {
		t.Fatal(err)
	}
	return it
}

// createItems creates items next to each other at a placement in a list
// and returns them as stored.
func createItems(t *testing.T, st app.Store, listID int64, at domain.Placement, items ...domain.Item) []domain.Item {
	t.Helper()
	present := listItems(t, st, listID, domain.ItemFilter{})
	siblings := make([]rank.Ranked, len(present))
	for i, it := range present {
		siblings[i] = rank.Ranked{ID: it.ID, Rank: it.Rank}
	}
	plan, err := at.Plan(listID, siblings, len(items))
	if err != nil || len(plan.Rewrites) > 0 {
		t.Fatalf("place %d items in list %d: %+v, %v", len(items), listID, plan, err)
	}
	created := make([]domain.Item, len(items))
	for i, it := range items {
		it.ListID, it.Rank = listID, plan.Ranks[i]
		if err := st.Items().Create(context.Background(), &it); err != nil {
			t.Fatalf("create item %q: %v", it.Title, err)
		}
		created[i] = it
	}
	return created
}

func placeItem(t *testing.T, st app.Store, listID int64, at domain.Placement, title, status string) domain.Item {
	t.Helper()
	return createItems(t, st, listID, at, draftItem(t, listID, domain.ItemDraft{Title: title, Status: status}))[0]
}

func newItem(t *testing.T, st app.Store, listID int64, title, status string) domain.Item {
	t.Helper()
	return placeItem(t, st, listID, domain.PlaceBottom(), title, status)
}

func itemReadAt(t *testing.T, st app.Store, id int64) time.Time {
	t.Helper()
	return getItem(t, st, id).UpdatedAt
}

func listReadAt(t *testing.T, st app.Store, id int64) time.Time {
	t.Helper()
	l, err := st.Lists().Get(context.Background(), id)
	if err != nil {
		t.Fatalf("get list %d: %v", id, err)
	}
	return l.UpdatedAt
}

func getItem(t *testing.T, st app.Store, id int64) domain.Item {
	t.Helper()
	items, err := st.Items().Get(context.Background(), []int64{id})
	if err != nil || len(items) != 1 {
		t.Fatalf("get item %d = %+v, %v", id, items, err)
	}
	return items[0]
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
