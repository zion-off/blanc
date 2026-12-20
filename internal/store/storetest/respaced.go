package storetest

import (
	"context"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

// testRespacedInBatch checks a batch whose first entry respaces an item
// that a later entry edits. The later entry is checked against the item
// as it stood before the batch. The item's updated_at never goes
// backwards: it ends up one microsecond after the respaced one when the
// entry's own is not later, and its last change carries the edit. The
// reply holds the item as it stands when the batch commits, the same
// record in items and in respaced.
func testRespacedInBatch(t *testing.T, h Harness) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	st := connectForRanks(t, h)
	work, it := listWith(t, st, "Work", "a", "b", "c", "d")
	a, b, c, d := it[0], it[1], it[2], it[3]
	writeRanks(t, h, map[int64]string{a.ID: "a0", b.ID: "a1", c.ID: "a1", d.ID: "a2"})
	at := epoch.Add(time.Hour)
	place := domain.ItemUpdate{Item: moveTo(d, work.ID, at), ReadAt: d.UpdatedAt, Placement: ptr(domain.PlaceAfter(b.ID))}

	_, err := st.Items().Update(ctx, []domain.ItemUpdate{place, {Item: edit(t, c, at, "edited"), ReadAt: c.UpdatedAt.Add(-time.Microsecond)}})
	expectEntryError(t, "a stale entry for an item an earlier entry respaced", err, domain.ErrConflict, 1, c.ID)

	sub, err := st.Changes().Subscribe(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer sub.Close()
	sub.Watch(domain.ChangeScope{ListIDs: []int64{work.ID}})

	editing := domain.ItemUpdate{Item: edit(t, c, at, "edited"), ReadAt: c.UpdatedAt}
	written := updateItems(t, st, place, editing)
	edited := written.Items[1]
	respacedAt := laterOf(c.UpdatedAt, place.Item.UpdatedAt).Add(time.Microsecond)
	wantAt := laterOf(editing.Item.UpdatedAt, respacedAt.Add(time.Microsecond))
	if edited.Title != "edited" || !edited.UpdatedAt.Equal(wantAt) {
		t.Errorf("the entry editing a respaced item stored %+v, want its title and updated_at %s, after the respaced %s", edited, wantAt, respacedAt)
	}
	if got := getItem(t, st, c.ID); !reflect.DeepEqual(got, edited) {
		t.Errorf("items holds %+v for the edited item, want it as stored when the batch committed %+v", edited, got)
	}
	checkRespacedOnce(t, written.Respaced, edited)
	assertOrder(t, st, work.ID, a.ID, b.ID, d.ID, c.ID)

	if last := lastChangeOf(t, sub, st, work.ID, c.ID); last.Item == nil || !reflect.DeepEqual(*last.Item, edited) {
		t.Errorf("the last change of the edited item = %s, want it to carry the edit %+v", describeChange(last), edited)
	}
}

// checkRespacedOnce checks that no item is respaced twice in one batch and
// that the edited item is in respaced with the record items holds.
func checkRespacedOnce(t *testing.T, respaced []domain.Item, edited domain.Item) {
	t.Helper()
	seen := map[int64]bool{}
	for _, r := range respaced {
		if seen[r.ID] {
			t.Errorf("item %d is respaced twice in one batch", r.ID)
		}
		seen[r.ID] = true
		if r.ID == edited.ID && !reflect.DeepEqual(r, edited) {
			t.Errorf("respaced holds %+v for the edited item, want the same record as items %+v", r, edited)
		}
	}
	if !seen[edited.ID] {
		t.Errorf("respaced %v, want the edited item %d in it", idsOf(respaced), edited.ID)
	}
}

// lastChangeOf returns the last change of item id among the changes that
// arrive before a marker item created afterwards in the list listID.
func lastChangeOf(t *testing.T, sub app.Subscription, st app.Store, listID, id int64) domain.Change {
	t.Helper()
	marker := newItem(t, st, listID, "marker", domain.StatusTodo)
	ref, markerRef := strconv.FormatInt(id, 10), strconv.FormatInt(marker.ID, 10)
	var last domain.Change
	for {
		c := next(t, sub)
		switch {
		case c.Entity == domain.EntityItem && c.Ref == markerRef:
			return last
		case c.Entity == domain.EntityItem && c.Ref == ref:
			last = c
		}
	}
}

func laterOf(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
