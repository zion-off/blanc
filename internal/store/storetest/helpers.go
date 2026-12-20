package storetest

import (
	"context"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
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

func newItem(t *testing.T, st app.Store, listID int64, title, status, rank string) domain.Item {
	t.Helper()
	it, err := domain.NewItem(listID, domain.ItemDraft{Title: title, Status: status}, rank, domain.UserAuthor, epoch)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Items().Create(context.Background(), &it); err != nil {
		t.Fatalf("create item %q: %v", title, err)
	}
	return it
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
