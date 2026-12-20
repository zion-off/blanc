package storetest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

const (
	// manyIDs is more ids than SQL databases bind in one statement
	// (SQLite allows 32,766 parameters), so a store that binds one
	// parameter per id fails it.
	manyIDs = 40_000
	// bigBatch is the number of entries of the large batch writes.
	bigBatch = 500
)

// testManyIDs sends reads and writes with far more ids than a SQL
// parameter cap. The protocol sets no limit, so a store either serves
// them or, when it has a limit of its own, answers invalid for the whole
// request.
func testManyIDs(t *testing.T, connect Connect) {
	ctx := context.Background()
	st := connect(t)
	t.Cleanup(func() { st.Close() })
	work := newList(t, st, "Work")

	drafts := make([]string, bigBatch)
	for i := range drafts {
		drafts[i] = fmt.Sprintf("item %d", i)
	}
	written, err := st.Items().Create(ctx, work.ID, domain.PlaceBottom(), draftItems(t, work.ID, drafts...))
	if !servedOrRefused(t, "items.create", err) {
		return
	}
	created := checkWritten(t, "items.create", written, bigBatch)

	ids := append(idsOf(created), unknownIDs(manyIDs-bigBatch)...)
	got, err := st.Items().Get(ctx, ids)
	if servedOrRefused(t, "items.get", err) && !slices.Equal(idsOf(got), idsOf(created)) {
		t.Errorf("items.get with %d ids returned %d items, want the %d that exist in order", len(ids), len(got), bigBatch)
	}

	listIDs := append([]int64{work.ID}, unknownIDs(manyIDs-1)...)
	lists, err := st.Items().ByLists(ctx, domain.ListsOf(listIDs...), domain.ItemFilter{})
	if servedOrRefused(t, "items.by_lists", err) && (len(lists) != len(listIDs) || lists[0].ListID != work.ID || len(lists[0].Items) != bigBatch) {
		t.Errorf("items.by_lists with %d list ids returned %d entries, want one per id with the items of list %d first", len(listIDs), len(lists), work.ID)
	}

	updates := make([]domain.ItemUpdate, len(created))
	for i, it := range created {
		updates[i] = domain.ItemUpdate{Item: edit(t, it, epoch.Add(time.Hour), "renamed"), ReadAt: it.UpdatedAt}
	}
	updated, err := st.Items().Update(ctx, updates)
	if servedOrRefused(t, "items.update", err) {
		checkWritten(t, "items.update", updated, bigBatch)
	}

	if err := st.Items().Delete(ctx, idsOf(created)); servedOrRefused(t, "items.delete", err) {
		assertOrder(t, st, work.ID)
	}
}

// servedOrRefused reports whether a large request was served. A store may
// refuse one for a limit of its own, but only as invalid for the whole
// request.
func servedOrRefused(t *testing.T, method string, err error) bool {
	t.Helper()
	var entry *domain.BatchError
	switch {
	case err == nil:
		return true
	case errors.Is(err, domain.ErrInvalid) && !errors.As(err, &entry):
		t.Logf("%s: the store refused a large request for a limit of its own: %v", method, err)
	default:
		t.Errorf("%s with a large request: %v; want it served, or invalid naming the store's limit", method, err)
	}
	return false
}

// unknownIDs returns n ids that name nothing, above every id a case
// creates.
func unknownIDs(n int) []int64 {
	ids := make([]int64, n)
	for i := range ids {
		ids[i] = unknownID + 1 + int64(i)
	}
	return ids
}
