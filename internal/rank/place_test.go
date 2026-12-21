package rank_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/zion-off/blanc/internal/rank"
)

func list(ranks ...string) []rank.Ranked {
	out := make([]rank.Ranked, len(ranks))
	for i, r := range ranks {
		out[i] = rank.Ranked{ID: int64(i + 1), Rank: r}
	}
	return out
}

func TestPlace_Known(t *testing.T) {
	cases := []struct {
		name     string
		siblings []rank.Ranked
		at       rank.Placement
		n        int
		want     []string
	}{
		{"top of an empty list", nil, rank.Placement{Position: rank.Top}, 1, []string{"a0"}},
		{"bottom of an empty list", nil, rank.Placement{Position: rank.Bottom}, 3, []string{"a0", "a1", "a2"}},
		{"top", list("a0", "a1"), rank.Placement{Position: rank.Top}, 1, []string{"Zz"}},
		{"top, three", list("a0", "a1"), rank.Placement{Position: rank.Top}, 3, []string{"Zx", "Zy", "Zz"}},
		{"bottom", list("a0", "a1"), rank.Placement{Position: rank.Bottom}, 1, []string{"a2"}},
		{"before the first", list("a0", "a1"), rank.Placement{Position: rank.Before, AnchorID: 1}, 1, []string{"Zz"}},
		{"after the last", list("a0", "a1"), rank.Placement{Position: rank.After, AnchorID: 2}, 2, []string{"a2", "a3"}},
		{"after the first", list("a0", "a1"), rank.Placement{Position: rank.After, AnchorID: 1}, 1, []string{"a0V"}},
		{"before the last, three", list("a0", "a1"), rank.Placement{Position: rank.Before, AnchorID: 2}, 3, []string{"a0G", "a0V", "a0l"}},
		{"top above a tie", list("a0", "a0"), rank.Placement{Position: rank.Top}, 1, []string{"Zz"}},
		{"after a tie", list("a0", "a0", "a1"), rank.Placement{Position: rank.After, AnchorID: 2}, 1, []string{"a0V"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan, err := rank.Place(tc.siblings, tc.at, tc.n)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(plan.Ranks, tc.want) || len(plan.Rewrites) != 0 {
				t.Errorf("Place = %+v, want ranks %v and no rewrites", plan, tc.want)
			}
		})
	}
}

func TestPlace_Errors(t *testing.T) {
	cases := []struct {
		name     string
		siblings []rank.Ranked
		at       rank.Placement
		n        int
		want     error
	}{
		{"no items", list("a0"), rank.Placement{Position: rank.Top}, 0, rank.ErrPlacement},
		{"unknown position", list("a0"), rank.Placement{Position: "middle"}, 1, rank.ErrPlacement},
		{"anchor on top", list("a0"), rank.Placement{Position: rank.Top, AnchorID: 1}, 1, rank.ErrPlacement},
		{"anchor on bottom", list("a0"), rank.Placement{Position: rank.Bottom, AnchorID: 1}, 1, rank.ErrPlacement},
		{"missing anchor", list("a0"), rank.Placement{Position: rank.After, AnchorID: 9}, 1, rank.ErrAnchor},
		{"no anchor", list("a0"), rank.Placement{Position: rank.Before}, 1, rank.ErrAnchor},
		{"anchor in an empty list", nil, rank.Placement{Position: rank.Before, AnchorID: 1}, 1, rank.ErrAnchor},
		{"unsorted ranks", list("a1", "a0"), rank.Placement{Position: rank.Bottom}, 1, rank.ErrOrder},
		{"unsorted ids in a tie", []rank.Ranked{{ID: 2, Rank: "a0"}, {ID: 1, Rank: "a0"}}, rank.Placement{Position: rank.Bottom}, 1, rank.ErrOrder},
		{"corrupt rank beside the place", list("a0", "a1", "a~"), rank.Placement{Position: rank.Bottom}, 1, rank.ErrInvalidKey},
		{"corrupt rank around a tie", list("Z!", "a0", "a0"), rank.Placement{Position: rank.After, AnchorID: 2}, 1, rank.ErrInvalidKey},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if plan, err := rank.Place(tc.siblings, tc.at, tc.n); !errors.Is(err, tc.want) {
				t.Errorf("Place = %+v, %v; want %v", plan, err, tc.want)
			}
		})
	}
}

func TestPlace_IgnoresCorruptRanksAwayFromThePlace(t *testing.T) {
	plan, err := rank.Place(list("Z!", "a0", "a1"), rank.Placement{Position: rank.Bottom}, 1)
	if err != nil || !slices.Equal(plan.Ranks, []string{"a2"}) {
		t.Errorf("Place = %+v, %v; want a2", plan, err)
	}
}

// randomList builds a sorted list whose ranks repeat often.

// checkPlan applies plan to siblings and checks that the list keeps its
// order, with the n new items together at the place, and no ties beside them.
