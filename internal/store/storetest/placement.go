package storetest

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/rank"
)

// The ranks a store picks must be the ones the reference algorithm in
// internal/rank picks, so the expectations below are worked out with it
// from what the list holds before each write.

func testPlacement(t *testing.T, connect Connect) {
	ctx := context.Background()
	st := connect(t)
	t.Cleanup(func() { st.Close() })
	_, strangers := listWith(t, st, "Other", "stranger")
	stranger := strangers[0]

	t.Run("creates at every position", func(t *testing.T) {
		work, x := listWith(t, st, "Creates", "x0", "x1", "x2", "x3")
		for i, at := range []domain.Placement{
			domain.PlaceTop(), domain.PlaceBottom(), domain.PlaceBefore(x[2].ID), domain.PlaceAfter(x[1].ID),
			domain.PlaceBefore(x[0].ID), domain.PlaceAfter(x[3].ID),
		} {
			siblings := listItems(t, st, work.ID, domain.ItemFilter{})
			plan := expectedPlan(t, siblings, at, 2)
			created := createItems(t, st, work.ID, at, draftItems(t, work.ID, fmt.Sprintf("c%d-a", i), fmt.Sprintf("c%d-b", i))...)
			if got := []string{created[0].Rank, created[1].Rank}; !slices.Equal(got, plan.Ranks) {
				t.Errorf("create at %s %d: ranks %v, want %v", at.Position(), at.AnchorID, got, plan.Ranks)
			}
			assertOrder(t, st, work.ID, inserted(idsOf(siblings), gapOf(siblings, at), idsOf(created)...)...)
		}
	})

	t.Run("moves at every position", func(t *testing.T) {
		work, x := listWith(t, st, "Moves", "x0", "x1", "x2", "x3", "x4", "x5")
		for i, move := range []struct {
			id int64
			at domain.Placement
		}{
			{x[2].ID, domain.PlaceTop()}, {x[3].ID, domain.PlaceBottom()}, {x[1].ID, domain.PlaceAfter(x[0].ID)}, {x[4].ID, domain.PlaceBefore(x[5].ID)},
		} {
			at := move.at
			moving := getItem(t, st, move.id)
			siblings := without(listItems(t, st, work.ID, domain.ItemFilter{}), moving.ID)
			plan := expectedPlan(t, siblings, at, 1)
			written := updateItems(t, st, domain.ItemUpdate{Item: moveTo(moving, work.ID, epoch.Add(time.Duration(i+1)*time.Hour)), ReadAt: moving.UpdatedAt, Placement: &at})
			if got := written.Items[0].Rank; got != plan.Ranks[0] {
				t.Errorf("move to %s %d: rank %q, want %q", at.Position(), at.AnchorID, got, plan.Ranks[0])
			}
			assertOrder(t, st, work.ID, inserted(idsOf(siblings), gapOf(siblings, at), moving.ID)...)
		}
	})

	t.Run("moves to another list at every position", func(t *testing.T) {
		from, travellers := listWith(t, st, "From", "m0", "m1", "m2", "m3", "stay", "anchor")
		to, x := listWith(t, st, "To", "x0", "x1", "x2")
		for i, at := range []domain.Placement{
			domain.PlaceTop(), domain.PlaceAfter(x[1].ID), domain.PlaceBefore(x[0].ID), domain.PlaceBottom(),
		} {
			moving := travellers[i]
			siblings := listItems(t, st, to.ID, domain.ItemFilter{})
			plan := expectedPlan(t, siblings, at, 1)
			written := updateItems(t, st, domain.ItemUpdate{Item: moveTo(moving, to.ID, epoch.Add(time.Hour)), ReadAt: moving.UpdatedAt, Placement: &at})
			if got := written.Items[0]; got.ListID != to.ID || got.Rank != plan.Ranks[0] {
				t.Errorf("move to another list at %s %d: list %d, rank %q; want list %d, rank %q", at.Position(), at.AnchorID, got.ListID, got.Rank, to.ID, plan.Ranks[0])
			}
			assertOrder(t, st, to.ID, inserted(idsOf(siblings), gapOf(siblings, at), moving.ID)...)
		}

		stay, anchor := travellers[4], travellers[5]
		before := idsOf(listItems(t, st, to.ID, domain.ItemFilter{}))
		at := domain.PlaceAfter(anchor.ID)
		_, err := st.Items().Update(ctx, []domain.ItemUpdate{{Item: moveTo(stay, to.ID, epoch.Add(time.Hour)), ReadAt: stay.UpdatedAt, Placement: &at}})
		expectEntryError(t, "a move to another list anchored on an item of the list it leaves", err, domain.ErrInvalid, 0, stay.ID)
		assertOrder(t, st, from.ID, stay.ID, anchor.ID)
		assertOrder(t, st, to.ID, before...)
	})

	t.Run("a bad placement is invalid", func(t *testing.T) {
		work, x := listWith(t, st, "Misplaced", "x0", "x1", "x2")
		for name, at := range map[string]domain.Placement{
			"an anchor in another list": domain.PlaceAfter(stranger.ID),
			"an unknown anchor":         domain.PlaceBefore(unknownID),
			"before without an anchor":  domain.PlaceBefore(0),
			"after without an anchor":   domain.PlaceAfter(0),
			"top with an anchor":        {Kind: domain.PlacedTop, AnchorID: x[0].ID},
			"bottom with an anchor":     {Kind: domain.PlacedBottom, AnchorID: x[0].ID},
		} {
			_, err := st.Items().Create(ctx, work.ID, at, draftItems(t, work.ID, "misplaced"))
			expectRequestError(t, "create with "+name, err, domain.ErrInvalid)
			_, err = st.Items().Update(ctx, []domain.ItemUpdate{{Item: moveTo(x[1], work.ID, epoch.Add(time.Hour)), ReadAt: x[1].UpdatedAt, Placement: &at}})
			expectEntryError(t, "move with "+name, err, domain.ErrInvalid, 0, x[1].ID)
		}
		for name, at := range map[string]domain.Placement{"before": domain.PlaceBefore(x[1].ID), "after": domain.PlaceAfter(x[1].ID)} {
			_, err := st.Items().Update(ctx, []domain.ItemUpdate{{Item: moveTo(x[1], work.ID, epoch.Add(time.Hour)), ReadAt: x[1].UpdatedAt, Placement: &at}})
			expectEntryError(t, "a move "+name+" the item itself", err, domain.ErrInvalid, 0, x[1].ID)
		}
		assertOrder(t, st, work.ID, idsOf(x)...)
	})
}

// testTies needs tied ranks, which no write produces, so it sets them up
// with WriteRanks.
func testTies(t *testing.T, h Harness) {
	if h.WriteRanks == nil {
		t.Skip("the suite cannot write ranks into this store to set up a tie")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	st := h.Connect(t)
	t.Cleanup(func() { st.Close() })
	work, it := listWith(t, st, "Work", "a", "b", "c", "d")
	mark := parseAuthor(t, "mark:7")
	c := it[2]
	if err := c.Apply(domain.ItemPatch{Notes: ptr("edited later")}, mark, epoch.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := updateItem(t, st, c, it[2].UpdatedAt); err != nil {
		t.Fatal(err)
	}
	writeRanks(t, h, map[int64]string{it[0].ID: "a0", it[1].ID: "a1", it[2].ID: "a1", it[3].ID: "a1"})

	sub, err := st.Changes().Subscribe(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer sub.Close()
	sub.Watch(domain.ChangeScope{ListIDs: []int64{work.ID}})

	tied := listItems(t, st, work.ID, domain.ItemFilter{})
	at := domain.PlaceAfter(it[1].ID)
	plan := expectedPlan(t, tied, at, 1)
	if len(plan.Rewrites) == 0 {
		t.Fatal("the reference algorithm respaces nothing; the case is set up wrong")
	}
	draft := draftItem(t, work.ID, domain.ItemDraft{Title: "new"})
	draft.UpdatedAt = epoch.Add(time.Hour)
	written := createWritten(t, st, work.ID, at, draft)
	created := written.Items[0]
	if created.Rank != plan.Ranks[0] {
		t.Errorf("new item between tied items has rank %q, want %q", created.Rank, plan.Ranks[0])
	}
	checkRespaced(t, tied, plan.Rewrites, written.Respaced, draft.UpdatedAt)
	assertOrder(t, st, work.ID, it[0].ID, it[1].ID, created.ID, it[2].ID, it[3].ID)
	expectChanges(t, sub, writtenChanges(domain.OpCreated, written)...)

	writeRanks(t, h, map[int64]string{it[2].ID: "b0", it[3].ID: "b0"})
	tied = listItems(t, st, work.ID, domain.ItemFilter{})
	moving := getItem(t, st, it[0].ID)
	at = domain.PlaceBefore(it[3].ID)
	plan = expectedPlan(t, without(tied, moving.ID), at, 1)
	update := moveTo(moving, work.ID, epoch.Add(time.Minute))
	written = updateItems(t, st, domain.ItemUpdate{Item: update, ReadAt: moving.UpdatedAt, Placement: &at})
	if written.Items[0].Rank != plan.Ranks[0] {
		t.Errorf("item moved between tied items has rank %q, want %q", written.Items[0].Rank, plan.Ranks[0])
	}
	checkRespaced(t, tied, plan.Rewrites, written.Respaced, update.UpdatedAt)
	assertOrder(t, st, work.ID, it[1].ID, created.ID, it[2].ID, moving.ID, it[3].ID)
}

func writeRanks(t *testing.T, h Harness, ranks map[int64]string) {
	t.Helper()
	if err := h.WriteRanks(context.Background(), ranks); err != nil {
		t.Fatalf("write ranks: %v", err)
	}
}

// checkRespaced checks the respaced items of a write against the rewrites
// of the reference algorithm: the same items in the same order, each the
// record read before the write with the planned rank and an updated_at one
// microsecond after the later of its own and the write's.
func checkRespaced(t *testing.T, before []domain.Item, rewrites []rank.Ranked, respaced []domain.Item, stamp time.Time) {
	t.Helper()
	if len(respaced) != len(rewrites) {
		t.Fatalf("respaced %d items %+v, want %d %+v", len(respaced), respaced, len(rewrites), rewrites)
	}
	for i, rw := range rewrites {
		want := before[slices.IndexFunc(before, func(it domain.Item) bool { return it.ID == rw.ID })]
		if stamp.After(want.UpdatedAt) {
			want.UpdatedAt = stamp
		}
		want.Rank, want.UpdatedAt = rw.Rank, want.UpdatedAt.Add(time.Microsecond)
		if got := respaced[i]; !reflect.DeepEqual(got, want) {
			t.Errorf("respaced item %d = %+v, want %+v", i, got, want)
		}
	}
}

// expectedPlan is what rank.Place picks for n items placed at `at` among
// siblings, which must not hold the items being placed.
func expectedPlan(t *testing.T, siblings []domain.Item, at domain.Placement, n int) rank.Plan {
	t.Helper()
	ranked := make([]rank.Ranked, len(siblings))
	for i, s := range siblings {
		ranked[i] = rank.Ranked{ID: s.ID, Rank: s.Rank}
	}
	plan, err := rank.Place(ranked, at.Rank(), n)
	if err != nil {
		t.Fatalf("reference placement at %s %d: %v", at.Position(), at.AnchorID, err)
	}
	return plan
}

// gapOf is the index in siblings that items placed at `at` go in at.
func gapOf(siblings []domain.Item, at domain.Placement) int {
	anchor := slices.IndexFunc(siblings, func(it domain.Item) bool { return it.ID == at.AnchorID })
	switch at.Kind {
	case domain.PlacedTop:
		return 0
	case domain.PlacedBefore:
		return anchor
	case domain.PlacedAfter:
		return anchor + 1
	}
	return len(siblings)
}

func inserted(ids []int64, at int, more ...int64) []int64 {
	return slices.Insert(slices.Clone(ids), at, more...)
}

func without(items []domain.Item, id int64) []domain.Item {
	return slices.DeleteFunc(slices.Clone(items), func(it domain.Item) bool { return it.ID == id })
}
