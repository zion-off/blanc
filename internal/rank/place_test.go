package rank_test

import (
	"errors"
	"math/rand"
	"slices"
	"strings"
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

func TestPlace_SpreadsATieAcrossThePlace(t *testing.T) {
	cases := []struct {
		name     string
		siblings []rank.Ranked
		at       rank.Placement
		n        int
	}{
		{"after the first of three", list("a0", "a0", "a0"), rank.Placement{Position: rank.After, AnchorID: 1}, 1},
		{"before the last of three", list("a0", "a0", "a0"), rank.Placement{Position: rank.Before, AnchorID: 3}, 2},
		{"inside a run with neighbours", list("Zz", "a01", "a01", "a01", "a1"), rank.Placement{Position: rank.After, AnchorID: 3}, 1},
		{"run at the top", list("a0", "a0", "a1"), rank.Placement{Position: rank.Before, AnchorID: 2}, 1},
		{"run at the bottom", list("Zz", "a0", "a0"), rank.Placement{Position: rank.After, AnchorID: 2}, 4},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan, err := rank.Place(tc.siblings, tc.at, tc.n)
			if err != nil {
				t.Fatal(err)
			}
			if len(plan.Rewrites) == 0 {
				t.Fatalf("Place = %+v, want rewrites for the tie", plan)
			}
			checkPlan(t, tc.siblings, tc.at, tc.n, plan)
		})
	}
}

func TestPlace_RewritesOnlyChangedRanks(t *testing.T) {
	plan, err := rank.Place(list("Zz", "a0", "a0"), rank.Placement{Position: rank.After, AnchorID: 2}, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, rw := range plan.Rewrites {
		if rw.ID == 2 && rw.Rank == "a0" {
			t.Errorf("rewrite %+v keeps the rank it had", rw)
		}
	}
	checkPlan(t, list("Zz", "a0", "a0"), rank.Placement{Position: rank.After, AnchorID: 2}, 1, plan)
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

func TestPlace_RandomListsKeepOrder(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	positions := []rank.Position{rank.Top, rank.Bottom, rank.Before, rank.After}
	for range 2000 {
		siblings := randomList(rng)
		at := rank.Placement{Position: positions[rng.Intn(len(positions))]}
		if at.Position == rank.Before || at.Position == rank.After {
			if len(siblings) == 0 {
				continue
			}
			at.AnchorID = siblings[rng.Intn(len(siblings))].ID
		}
		n := 1 + rng.Intn(4)
		plan, err := rank.Place(siblings, at, n)
		if err != nil {
			t.Fatalf("Place(%v, %+v, %d): %v", siblings, at, n, err)
		}
		checkPlan(t, siblings, at, n, plan)
	}
}

// randomList builds a sorted list whose ranks repeat often.
func randomList(rng *rand.Rand) []rank.Ranked {
	pool := []string{"Zx", "Zz", "a0", "a0V", "a1", "a2"}
	ranks := make([]string, rng.Intn(7))
	for i := range ranks {
		ranks[i] = pool[rng.Intn(len(pool))]
	}
	slices.Sort(ranks)
	return list(ranks...)
}

// checkPlan applies plan to siblings and checks that the list keeps its
// order, with the n new items together at the place, and no ties beside them.
func checkPlan(t *testing.T, siblings []rank.Ranked, at rank.Placement, n int, plan rank.Plan) {
	t.Helper()
	if len(plan.Ranks) != n {
		t.Fatalf("got %d ranks, want %d", len(plan.Ranks), n)
	}
	applied := slices.Clone(siblings)
	for _, rw := range plan.Rewrites {
		i := slices.IndexFunc(applied, func(r rank.Ranked) bool { return r.ID == rw.ID })
		if i < 0 {
			t.Fatalf("rewrite of unknown item %d", rw.ID)
		}
		applied[i].Rank = rw.Rank
	}
	for i, key := range plan.Ranks {
		applied = append(applied, rank.Ranked{ID: int64(1000 + i), Rank: key})
	}
	slices.SortFunc(applied, func(a, b rank.Ranked) int {
		if c := strings.Compare(a.Rank, b.Rank); c != 0 {
			return c
		}
		return int(a.ID - b.ID)
	})
	want := expectedOrder(siblings, at, n)
	got := make([]int64, len(applied))
	for i, r := range applied {
		got[i] = r.ID
	}
	if !slices.Equal(got, want) {
		t.Fatalf("Place(%v, %+v, %d) = %+v gives order %v, want %v", siblings, at, n, plan, got, want)
	}
	for i := 1; i < len(applied); i++ {
		placed := applied[i].ID >= 1000 || applied[i-1].ID >= 1000
		if placed && applied[i].Rank == applied[i-1].Rank {
			t.Fatalf("Place(%v, %+v, %d) = %+v leaves a tie beside a placed item", siblings, at, n, plan)
		}
	}
}

func expectedOrder(siblings []rank.Ranked, at rank.Placement, n int) []int64 {
	gap := 0
	switch at.Position {
	case rank.Bottom:
		gap = len(siblings)
	case rank.Before, rank.After:
		gap = slices.IndexFunc(siblings, func(r rank.Ranked) bool { return r.ID == at.AnchorID })
		if at.Position == rank.After {
			gap++
		}
	}
	var ids []int64
	for i, s := range siblings {
		if i == gap {
			for j := range n {
				ids = append(ids, int64(1000+j))
			}
		}
		ids = append(ids, s.ID)
	}
	if gap == len(siblings) {
		for j := range n {
			ids = append(ids, int64(1000+j))
		}
	}
	return ids
}
