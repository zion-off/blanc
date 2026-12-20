package storetest

import (
	"context"
	"testing"

	"github.com/zion-off/blanc/internal/domain"
)

// testFreshIDs deletes the newest list and item, with the items a deleted
// list takes along, and checks that later lists and items, on this
// connection and on a new one, never get an id that was used before.
func testFreshIDs(t *testing.T, connect Connect) {
	ctx := context.Background()
	first := connect(t)
	t.Cleanup(func() { first.Close() })

	work, w := listWith(t, first, "Work", "w0")
	gone, g := listWith(t, first, "Gone", "g0")
	used := map[int64]string{work.ID: "list Work", gone.ID: "list Gone"}
	usedItems := map[int64]string{w[0].ID: "item w0", g[0].ID: "item g0"}
	if err := first.Lists().Delete(ctx, gone.ID); err != nil {
		t.Fatal(err)
	}
	w1 := newItem(t, first, work.ID, "w1", domain.StatusTodo)
	expectFresh(t, usedItems, w1.ID, "an item created after its list's neighbour was deleted with its list")
	usedItems[w1.ID] = "item w1"
	if err := first.Items().Delete(ctx, []int64{w1.ID}); err != nil {
		t.Fatal(err)
	}
	w2 := newItem(t, first, work.ID, "w2", domain.StatusTodo)
	expectFresh(t, usedItems, w2.ID, "an item created after the newest item was deleted")
	usedItems[w2.ID] = "item w2"
	if err := first.Items().Delete(ctx, []int64{w2.ID}); err != nil {
		t.Fatal(err)
	}

	second := connect(t)
	t.Cleanup(func() { second.Close() })
	later := newList(t, second, "Later")
	expectFresh(t, used, later.ID, "a list created on a new connection after the newest list was deleted")
	w3 := newItem(t, second, work.ID, "w3", domain.StatusTodo)
	expectFresh(t, usedItems, w3.ID, "an item created on a new connection after the newest item was deleted")
}

func expectFresh(t *testing.T, used map[int64]string, id int64, what string) {
	t.Helper()
	if before, ok := used[id]; ok {
		t.Errorf("%s got id %d, which %s had: ids are never reused", what, id, before)
	}
}
