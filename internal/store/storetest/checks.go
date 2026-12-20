package storetest

import (
	"context"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store/external/wire"
)

// testBatchChecks checks the order in which a store checks a batch write:
// first the whole request, naming the first malformed entry, and only then
// the entries in order, naming the first that fails.
func testBatchChecks(t *testing.T, connect Connect) {
	ctx := context.Background()
	st := connect(t)
	t.Cleanup(func() { st.Close() })
	work, w := listWith(t, st, "Work", "w0", "w1", "w2")
	at := epoch.Add(time.Hour)
	ok := func(it domain.Item) domain.ItemUpdate {
		return domain.ItemUpdate{Item: edit(t, it, at, "changed"), ReadAt: it.UpdatedAt}
	}
	stale := func(it domain.Item) domain.ItemUpdate {
		return domain.ItemUpdate{Item: edit(t, it, at, "stale"), ReadAt: it.UpdatedAt.Add(-time.Microsecond)}
	}
	placed := func(it domain.Item, p domain.Placement) domain.ItemUpdate {
		u := ok(it)
		u.Placement = &p
		return u
	}
	unread := ok(w[1])
	unread.ReadAt = time.Time{}
	ghost := ok(w[2])
	ghost.Item.ID = unknownID

	for _, c := range []struct {
		what    string
		updates []domain.ItemUpdate
		kind    error
		index   int
		id      int64
	}{
		{"an entry without expected_updated_at", []domain.ItemUpdate{unread}, domain.ErrInvalid, 0, w[1].ID},
		{"an entry without expected_updated_at after a stale one", []domain.ItemUpdate{stale(w[0]), unread}, domain.ErrInvalid, 1, w[1].ID},
		{"a repeated id after a stale entry", []domain.ItemUpdate{stale(w[0]), ok(w[1]), ok(w[1])}, domain.ErrInvalid, 2, w[1].ID},
		{"a placement with no anchor after a stale entry", []domain.ItemUpdate{stale(w[0]), placed(w[1], domain.PlaceBefore(0))}, domain.ErrInvalid, 1, w[1].ID},
		{"an item anchored on itself after a stale entry", []domain.ItemUpdate{stale(w[0]), placed(w[1], domain.PlaceAfter(w[1].ID))}, domain.ErrInvalid, 1, w[1].ID},
		{"a stale entry before an unknown item", []domain.ItemUpdate{stale(w[0]), ghost}, domain.ErrConflict, 0, w[0].ID},
		{"an unknown item before a stale entry", []domain.ItemUpdate{ghost, stale(w[0])}, domain.ErrNotFound, 0, unknownID},
	} {
		_, err := st.Items().Update(ctx, c.updates)
		expectEntryError(t, c.what, err, c.kind, c.index, c.id)
	}

	err := st.Items().Delete(ctx, []int64{unknownID, w[0].ID, w[0].ID})
	expectEntryError(t, "a delete repeating an id after an unknown one", err, domain.ErrInvalid, 2, w[0].ID)
	bad := draftItems(t, work.ID, "bad status")
	bad[0].Status = "no-such-status"
	_, err = st.Items().Create(ctx, work.ID, domain.PlaceBefore(0), bad)
	expectRequestError(t, "a create with no anchor and an item with an unknown status", err, domain.ErrInvalid)
	_, err = st.Lists().Update(ctx, work, time.Time{})
	expectRequestError(t, "a list update without expected_updated_at", err, domain.ErrInvalid)
	assertOrder(t, st, work.ID, idsOf(w)...)
	for _, it := range w {
		if got := getItem(t, st, it.ID); got.Title != it.Title {
			t.Errorf("a rejected batch changed item %d to %+v", it.ID, got)
		}
	}

	t.Run("raw requests", func(t *testing.T) { testRawRequests(t, st, work, w) })
}

// testRawRequests sends requests that blanc's own client never sends, so
// only a store reached through the protocol is checked.
func testRawRequests(t *testing.T, st app.Store, work domain.List, w []domain.Item) {
	raw, isRaw := st.(rawCaller)
	if !isRaw {
		t.Skip("the store does not expose raw protocol calls")
	}
	ctx := context.Background()
	entry := func(it domain.Item, extra map[string]any) map[string]any {
		e := map[string]any{"id": it.ID, "title": it.Title, "notes": it.Notes, "status": it.Status, "assignee": it.Assignee,
			"meta": it.Meta, "created_by": it.CreatedBy, "updated_by": it.UpdatedBy, "updated_at": it.UpdatedAt.Add(time.Hour)}
		for k, v := range extra {
			e[k] = v
		}
		return e
	}
	middle := map[string]any{"placement": map[string]any{"position": "middle"}}
	staleAt := map[string]any{"expected_updated_at": w[0].UpdatedAt.Add(-time.Microsecond), "placement": map[string]any{"position": "top"}}
	for _, c := range []struct {
		what    string
		updates []map[string]any
		index   int
		id      int64
	}{
		{"an entry with no expected_updated_at", []map[string]any{entry(w[0], nil)}, 0, w[0].ID},
		{"an unknown position after an entry with no expected_updated_at", []map[string]any{entry(w[0], nil), entry(w[1], middle)}, 0, w[0].ID},
		{"an unknown position after a stale entry", []map[string]any{entry(w[0], staleAt), entry(w[1], withReadAt(middle, w[1]))}, 1, w[1].ID},
	} {
		err := raw.Call(ctx, wire.MethodItemsUpdate, map[string]any{"updates": c.updates}, nil)
		expectEntryError(t, c.what, err, domain.ErrInvalid, c.index, c.id)
	}

	var created wire.ItemsWrittenResult
	input := map[string]any{"title": "no placement", "notes": "", "assignee": "", "status": domain.StatusTodo, "meta": map[string]string{}, "created_by": "user", "updated_by": "user", "created_at": epoch, "updated_at": epoch}
	if err := raw.Call(ctx, wire.MethodItemsCreate, map[string]any{"list_id": work.ID, "items": []any{input}}, &created); err != nil || len(created.Items) != 1 {
		t.Fatalf("items.create without a placement = %+v, %v", created, err)
	}
	assertOrder(t, st, work.ID, append(idsOf(w), created.Items[0].ID)...)
	var lists wire.ByListsResult
	if err := raw.Call(ctx, wire.MethodItemsByLists, map[string]any{"scope": map[string]any{"all_lists": true, "list_ids": []int64{}}}, &lists); err != nil {
		t.Errorf("items.by_lists with all_lists and an empty list_ids: %v; want it read as all_lists alone", err)
	}
}

func withReadAt(extra map[string]any, it domain.Item) map[string]any {
	out := map[string]any{"expected_updated_at": it.UpdatedAt}
	for k, v := range extra {
		out[k] = v
	}
	return out
}
