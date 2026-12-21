package storetest

import (
	"context"
	"fmt"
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
