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

func TestPlacementCheck(t *testing.T) {
	cases := []struct {
		at   rank.Placement
		want error
	}{
		{rank.Placement{Position: rank.Top}, nil},
		{rank.Placement{Position: rank.Bottom}, nil},
		{rank.Placement{Position: rank.Before, AnchorID: 4}, nil},
		{rank.Placement{Position: rank.After, AnchorID: 4}, nil},
		{rank.Placement{Position: rank.Top, AnchorID: 4}, rank.ErrPlacement},
		{rank.Placement{Position: rank.Bottom, AnchorID: 4}, rank.ErrPlacement},
		{rank.Placement{Position: "middle"}, rank.ErrPlacement},
		{rank.Placement{Position: rank.Before}, rank.ErrAnchor},
		{rank.Placement{Position: rank.After}, rank.ErrAnchor},
	}
	for _, tc := range cases {
		err := tc.at.Check()
		if tc.want == nil && err != nil || tc.want != nil && !errors.Is(err, tc.want) {
			t.Errorf("%+v.Check() = %v, want %v", tc.at, err, tc.want)
		}
	}
}

func TestCompare(t *testing.T) {
	cases := []struct {
		a, b rank.Ranked
		want int
	}{
		{rank.Ranked{ID: 2, Rank: "a0"}, rank.Ranked{ID: 1, Rank: "a1"}, -1},
		{rank.Ranked{ID: 1, Rank: "a1"}, rank.Ranked{ID: 2, Rank: "a0"}, 1},
		{rank.Ranked{ID: 1, Rank: "a0"}, rank.Ranked{ID: 2, Rank: "a0"}, -1},
		{rank.Ranked{ID: 2, Rank: "a0"}, rank.Ranked{ID: 1, Rank: "a0"}, 1},
		{rank.Ranked{ID: 1, Rank: "a0"}, rank.Ranked{ID: 1, Rank: "a0"}, 0},
		{rank.Ranked{ID: 1, Rank: ""}, rank.Ranked{ID: 2, Rank: "a0"}, -1},
	}
	for _, tc := range cases {
		if got := rank.Compare(tc.a, tc.b); got != tc.want {
			t.Errorf("Compare(%+v, %+v) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}
