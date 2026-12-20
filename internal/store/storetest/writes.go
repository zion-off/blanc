package storetest

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

func testCreateBatch(t *testing.T, connect Connect) {
	ctx := context.Background()
	st := connect(t)
	t.Cleanup(func() { st.Close() })
	work := newList(t, st, "Work")

	drafts := draftItems(t, work.ID, "one", "two", "three")
	drafts[1].Notes, drafts[1].Assignee, drafts[1].Status = "notes", "sam", domain.StatusInProgress
	written := createWritten(t, st, work.ID, domain.PlaceBottom(), drafts...)
	if len(written.Respaced) != 0 {
		t.Fatalf("Create = %+v, want nothing respaced", written)
	}
	for i, it := range written.Items {
		d := drafts[i]
		if it.ID == 0 || it.ListID != work.ID || it.Rank == "" || it.Title != d.Title || it.Notes != d.Notes || it.Status != d.Status || it.Assignee != d.Assignee || !it.CreatedAt.Equal(epoch) || !it.UpdatedAt.Equal(epoch) {
			t.Errorf("created item %d = %+v, want the draft %+v with an id and a rank", i, it, d)
		}
	}
	assertOrder(t, st, work.ID, idsOf(written.Items)...)

	before := listItems(t, st, work.ID, domain.ItemFilter{})
	bad := draftItems(t, work.ID, "fine", "bad status", "fine too")
	bad[1].Status = "no-such-status"
	_, err := st.Items().Create(ctx, work.ID, domain.PlaceTop(), bad)
	expectEntryError(t, "an unknown status in the second item", err, domain.ErrInvalid, 1, 0)
	assertOrder(t, st, work.ID, idsOf(before)...)

	_, err = st.Items().Create(ctx, unknownID, domain.PlaceBottom(), draftItems(t, unknownID, "orphan"))
	expectRequestError(t, "an unknown list", err, domain.ErrInvalid)
	_, err = st.Items().Create(ctx, work.ID, domain.PlaceBottom(), nil)
	expectRequestError(t, "no items", err, domain.ErrInvalid)
}

func testUpdateBatch(t *testing.T, connect Connect) {
	ctx := context.Background()
	st := connect(t)
	t.Cleanup(func() { st.Close() })
	at := epoch.Add(time.Hour)

	t.Run("entries apply in order", func(t *testing.T) {
		work, w := listWith(t, st, "Work", "w0", "w1", "w2", "w3")
		home, h := listWith(t, st, "Home", "h0")
		renamed := edit(t, w[2], at, "renamed")
		toEnd := moveTo(w[0], work.ID, at)
		away := moveTo(w[1], home.ID, at)
		written := updateItems(t, st,
			domain.ItemUpdate{Item: renamed, ReadAt: w[2].UpdatedAt},
			domain.ItemUpdate{Item: toEnd, ReadAt: w[0].UpdatedAt, Placement: ptr(domain.PlaceAfter(w[3].ID))},
			domain.ItemUpdate{Item: away, ReadAt: w[1].UpdatedAt},
		)
		if got := idsOf(written.Items); !slices.Equal(got, []int64{w[2].ID, w[0].ID, w[1].ID}) {
			t.Errorf("Update returned items %v, want them in the order of the updates", got)
		}
		if got := written.Items[0]; got.Title != "renamed" || got.Rank != w[2].Rank || !got.UpdatedAt.Equal(renamed.UpdatedAt) {
			t.Errorf("an update without a placement or a new list must keep the rank: %+v", got)
		}
		if got := written.Items[1]; !got.UpdatedAt.Equal(toEnd.UpdatedAt) {
			t.Errorf("updated_at = %s, want the one sent %s", got.UpdatedAt, toEnd.UpdatedAt)
		}
		if got := written.Items[2]; got.ListID != home.ID || got.Rank <= h[0].Rank {
			t.Errorf("an update to another list without a placement must go to its bottom: %+v", got)
		}
		assertOrder(t, st, work.ID, w[2].ID, w[3].ID, w[0].ID)
		assertOrder(t, st, home.ID, h[0].ID, w[1].ID)
	})

	t.Run("a failing entry applies nothing", func(t *testing.T) {
		_, w := listWith(t, st, "Stale", "first", "second")
		_, err := st.Items().Update(ctx, []domain.ItemUpdate{
			{Item: edit(t, w[0], at, "applied first"), ReadAt: w[0].UpdatedAt},
			{Item: edit(t, w[1], at, "stale"), ReadAt: w[1].UpdatedAt.Add(-time.Microsecond)},
		})
		expectEntryError(t, "a stale second entry", err, domain.ErrConflict, 1, w[1].ID)
		if got := getItem(t, st, w[0].ID); got.Title != w[0].Title || !got.UpdatedAt.Equal(w[0].UpdatedAt) {
			t.Errorf("a failed batch must apply nothing, but the first entry changed the item to %+v", got)
		}
	})

	t.Run("an entry fails", func(t *testing.T) {
		_, w := listWith(t, st, "Failing", "first")
		first := w[0]
		ghost := edit(t, first, at, "ghost")
		ghost.ID = unknownID
		for _, c := range []struct {
			what    string
			updates []domain.ItemUpdate
			kind    error
			index   int
			id      int64
		}{
			{"the same item twice", []domain.ItemUpdate{
				{Item: edit(t, first, at, "x"), ReadAt: first.UpdatedAt},
				{Item: edit(t, first, at.Add(time.Hour), "y"), ReadAt: first.UpdatedAt},
			}, domain.ErrInvalid, 1, first.ID},
			{"an unknown item", []domain.ItemUpdate{
				{Item: edit(t, first, at, "x"), ReadAt: first.UpdatedAt},
				{Item: ghost, ReadAt: first.UpdatedAt},
			}, domain.ErrNotFound, 1, unknownID},
			{"a move to an unknown list", []domain.ItemUpdate{
				{Item: moveTo(first, unknownID, at), ReadAt: first.UpdatedAt},
			}, domain.ErrInvalid, 0, first.ID},
		} {
			_, err := st.Items().Update(ctx, c.updates)
			expectEntryError(t, c.what, err, c.kind, c.index, c.id)
		}
		_, err := st.Items().Update(ctx, nil)
		expectRequestError(t, "no updates", err, domain.ErrInvalid)
	})

	t.Run("entries see earlier ones", func(t *testing.T) {
		work, w := listWith(t, st, "Chained", "a", "c", "b")
		a, b := w[0], w[2]
		updateItems(t, st,
			domain.ItemUpdate{Item: moveTo(b, work.ID, at), ReadAt: b.UpdatedAt, Placement: ptr(domain.PlaceTop())},
			domain.ItemUpdate{Item: moveTo(a, work.ID, at), ReadAt: a.UpdatedAt, Placement: ptr(domain.PlaceBefore(b.ID))},
		)
		assertOrder(t, st, work.ID, a.ID, b.ID, w[1].ID)
	})
}

func testDeleteBatch(t *testing.T, connect Connect) {
	ctx := context.Background()
	st := connect(t)
	t.Cleanup(func() { st.Close() })
	work, w := listWith(t, st, "Work", "w0", "w1", "w2")
	home, h := listWith(t, st, "Home", "h0")

	err := st.Items().Delete(ctx, []int64{w[0].ID, unknownID, h[0].ID})
	expectEntryError(t, "an unknown item", err, domain.ErrNotFound, 1, unknownID)
	assertOrder(t, st, work.ID, idsOf(w)...)
	assertOrder(t, st, home.ID, h[0].ID)

	err = st.Items().Delete(ctx, []int64{w[0].ID, w[1].ID, w[0].ID})
	expectEntryError(t, "the same item twice", err, domain.ErrInvalid, 2, w[0].ID)
	expectRequestError(t, "no ids", st.Items().Delete(ctx, nil), domain.ErrInvalid)

	if err := st.Items().Delete(ctx, []int64{w[2].ID, h[0].ID, w[0].ID}); err != nil {
		t.Fatal(err)
	}
	assertOrder(t, st, work.ID, w[1].ID)
	assertOrder(t, st, home.ID)
}

// listWith creates a list holding items with the given titles, in order.
func listWith(t *testing.T, st app.Store, name string, titles ...string) (domain.List, []domain.Item) {
	t.Helper()
	list := newList(t, st, name)
	if len(titles) == 0 {
		return list, nil
	}
	return list, createItems(t, st, list.ID, domain.PlaceBottom(), draftItems(t, list.ID, titles...)...)
}

func edit(t *testing.T, it domain.Item, at time.Time, title string) domain.Item {
	t.Helper()
	if err := it.Apply(domain.ItemPatch{Title: &title}, domain.UserAuthor, at); err != nil {
		t.Fatal(err)
	}
	return it
}

func moveTo(it domain.Item, listID int64, at time.Time) domain.Item {
	it.MoveTo(listID, domain.UserAuthor, at)
	return it
}

func ptr[T any](v T) *T { return &v }

func expectEntryError(t *testing.T, what string, err, kind error, index int, id int64) {
	t.Helper()
	var entry *domain.BatchError
	if !errors.Is(err, kind) || !errors.As(err, &entry) || entry.Index != index || entry.ID != id {
		t.Errorf("%s: got %#v (%v), want %v naming entry %d, id %d", what, err, err, kind, index, id)
	}
}

func expectRequestError(t *testing.T, what string, err, kind error) {
	t.Helper()
	var entry *domain.BatchError
	if !errors.Is(err, kind) || errors.As(err, &entry) {
		t.Errorf("%s: got %v, want %v for the whole request, naming no entry", what, err, kind)
	}
}
