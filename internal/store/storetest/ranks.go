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

// corruptRank is a stored rank that is not a valid key: "~" is outside the
// key alphabet. It sorts between "a3" and "b00".
const corruptRank = "a~"

// testCorruptRanks checks what a store does with stored ranks that are not
// valid keys: a placement beside one fails as an internal error, a
// corrupt item can be moved away, a tie of corrupt ranks gets fresh ranks,
// and an empty rank counts as an open end.
func testCorruptRanks(t *testing.T, h Harness) {
	ctx := context.Background()
	st := connectForRanks(t, h)
	at := epoch.Add(time.Hour)

	t.Run("beside the place", func(t *testing.T) {
		work, x := listWith(t, st, "Beside", "x0", "x1", "x2", "x3")
		writeRanks(t, h, map[int64]string{x[0].ID: "a0", x[1].ID: "a1", x[2].ID: corruptRank, x[3].ID: "b00"})
		_, err := st.Items().Create(ctx, work.ID, domain.PlaceAfter(x[1].ID), draftItems(t, work.ID, "new"))
		expectInternal(t, "a create next to a corrupt rank", err)
		_, err = st.Items().Update(ctx, []domain.ItemUpdate{{Item: moveTo(x[0], work.ID, at), ReadAt: x[0].UpdatedAt, Placement: ptr(domain.PlaceBefore(x[3].ID))}})
		expectInternal(t, "a move next to a corrupt rank", err)
		assertOrder(t, st, work.ID, idsOf(x)...)

		siblings := without(listItems(t, st, work.ID, domain.ItemFilter{}), x[2].ID)
		plan := expectedPlan(t, siblings, domain.PlaceTop(), 1)
		moved := updateItems(t, st, domain.ItemUpdate{Item: moveTo(x[2], work.ID, at), ReadAt: x[2].UpdatedAt, Placement: ptr(domain.PlaceTop())})
		if got := moved.Items[0].Rank; got != plan.Ranks[0] {
			t.Errorf("an item with a corrupt rank moved to the top got rank %q, want %q", got, plan.Ranks[0])
		}
		assertOrder(t, st, work.ID, x[2].ID, x[0].ID, x[1].ID, x[3].ID)
	})

	t.Run("a corrupt tie", func(t *testing.T) {
		work, y := listWith(t, st, "Tie", "y0", "y1", "y2", "y3")
		writeRanks(t, h, map[int64]string{y[0].ID: "a0", y[1].ID: corruptRank, y[2].ID: corruptRank, y[3].ID: "b00"})
		tied := listItems(t, st, work.ID, domain.ItemFilter{})
		at := domain.PlaceAfter(y[1].ID)
		plan := expectedPlan(t, tied, at, 1)
		draft := draftItem(t, work.ID, domain.ItemDraft{Title: "between"})
		written := createWritten(t, st, work.ID, at, draft)
		if got := written.Items[0].Rank; got != plan.Ranks[0] {
			t.Errorf("an item placed inside a corrupt tie got rank %q, want %q", got, plan.Ranks[0])
		}
		checkRespaced(t, tied, plan.Rewrites, written.Respaced, draft.UpdatedAt)
		assertOrder(t, st, work.ID, y[0].ID, y[1].ID, written.Items[0].ID, y[2].ID, y[3].ID)
	})

	t.Run("an empty rank", func(t *testing.T) {
		work, z := listWith(t, st, "Empty", "z0", "z1")
		writeRanks(t, h, map[int64]string{z[0].ID: "", z[1].ID: "a0"})
		siblings := listItems(t, st, work.ID, domain.ItemFilter{})
		at := domain.PlaceAfter(z[0].ID)
		plan := expectedPlan(t, siblings, at, 1)
		created := createItems(t, st, work.ID, at, draftItems(t, work.ID, "after the empty rank")...)
		if got := created[0].Rank; got != plan.Ranks[0] {
			t.Errorf("an item placed after an empty rank got rank %q, want %q", got, plan.Ranks[0])
		}
		assertOrder(t, st, work.ID, z[0].ID, created[0].ID, z[1].ID)
	})
}

// connectForRanks connects to a store whose ranks the suite can write,
// skipping the case otherwise.
func connectForRanks(t *testing.T, h Harness) app.Store {
	t.Helper()
	if h.WriteRanks == nil {
		t.Skip("the suite cannot write ranks into this store")
	}
	st := h.Connect(t)
	t.Cleanup(func() { st.Close() })
	return st
}

// expectInternal checks that a write failed as an internal error: with
// none of the kinds a caller can act on.
func expectInternal(t *testing.T, what string, err error) {
	t.Helper()
	kinds := []error{domain.ErrInvalid, domain.ErrNotFound, domain.ErrConflict, domain.ErrAlreadyExists, domain.ErrInUse}
	if err == nil || slices.ContainsFunc(kinds, func(kind error) bool { return errors.Is(err, kind) }) {
		t.Errorf("%s: got %v, want an internal error", what, err)
	}
}
