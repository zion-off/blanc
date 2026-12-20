package tui

import (
	"slices"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

func ranked(pairs ...any) []domain.Item {
	var rows []domain.Item
	for i := 0; i < len(pairs); i += 2 {
		rows = append(rows, domain.Item{ID: int64(pairs[i].(int)), Rank: pairs[i+1].(string), UpdatedAt: testTime})
	}
	return rows
}

func idsIn(rows []domain.Item) []int64 {
	ids := make([]int64, len(rows))
	for i, it := range rows {
		ids[i] = it.ID
	}
	return ids
}

func newer(it domain.Item, rank string) domain.Item {
	it.Rank, it.UpdatedAt = rank, it.UpdatedAt.Add(time.Second)
	return it
}

func TestPutRow_PlacesARecordInRankThenIDOrder(t *testing.T) {
	rows := ranked(1, "a0", 2, "a2")
	got := putRow(rows, domain.Item{ID: 3, Rank: "a1", UpdatedAt: testTime})
	if !slices.Equal(idsIn(got), []int64{1, 3, 2}) {
		t.Fatalf("order = %v", idsIn(got))
	}
	tie := putRow(got, domain.Item{ID: 0, Rank: "a1", UpdatedAt: testTime})
	if !slices.Equal(idsIn(tie), []int64{1, 0, 3, 2}) {
		t.Fatalf("a tied rank orders by id: %v", idsIn(tie))
	}
	if !slices.Equal(idsIn(rows), []int64{1, 2}) {
		t.Fatalf("the edit changed the rows it was given: %v", idsIn(rows))
	}
}

func TestPutRow_DropsARecordNoNewerThanTheOneHeld(t *testing.T) {
	rows := ranked(1, "a0", 2, "a1")
	echo := rows[0]
	echo.Title = "echo"
	if got := putRow(rows, echo); got[0].Title != "" {
		t.Fatal("a record with the same updated_at replaced the one held")
	}
	moved := newer(rows[0], "a2")
	if got := putRow(rows, moved); !slices.Equal(idsIn(got), []int64{2, 1}) {
		t.Fatalf("a newer record did not move to its rank: %v", idsIn(got))
	}
}

func TestDropRow_KeepsAnItemThatChangedSince(t *testing.T) {
	rows := ranked(1, "a0", 2, "a1")
	if got := dropRow(rows, 1, testTime.Add(-time.Second)); len(got) != 2 {
		t.Fatal("a stale move removed an item that changed since")
	}
	if got := dropRow(rows, 1, testTime); !slices.Equal(idsIn(got), []int64{2}) {
		t.Fatalf("rows = %v", idsIn(got))
	}
	if got := dropRow(rows, 2, time.Time{}); !slices.Equal(idsIn(got), []int64{1}) {
		t.Fatalf("a delete did not remove the item: %v", idsIn(got))
	}
}

func TestPlaceRow_RanksTheItemWhereTheStoreWill(t *testing.T) {
	rows := ranked(1, "a0", 2, "a1", 3, "a2", 4, "a3")
	cases := []struct {
		name string
		id   int64
		at   domain.Placement
		want []int64
	}{
		{"after", 1, domain.PlaceAfter(3), []int64{2, 3, 1, 4}},
		{"before", 4, domain.PlaceBefore(2), []int64{1, 4, 2, 3}},
		{"top", 3, domain.PlaceTop(), []int64{3, 1, 2, 4}},
		{"bottom", 1, domain.PlaceBottom(), []int64{2, 3, 4, 1}},
		{"own anchor", 2, domain.PlaceAfter(2), []int64{1, 2, 3, 4}},
		{"unknown anchor", 2, domain.PlaceAfter(9), []int64{1, 2, 3, 4}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := placeRow(rows, tc.id, tc.at)
			if !slices.Equal(idsIn(got), tc.want) {
				t.Fatalf("order = %v, want %v", idsIn(got), tc.want)
			}
			if !slices.IsSortedFunc(got, domain.CompareItems) {
				t.Fatalf("rows left (rank, id) order: %+v", got)
			}
		})
	}
	if !slices.Equal(idsIn(rows), []int64{1, 2, 3, 4}) || rows[0].Rank != "a0" {
		t.Fatalf("the edit changed the rows it was given: %+v", rows)
	}
}

func TestPlaceRow_SpreadsATieItLandsIn(t *testing.T) {
	rows := ranked(1, "a0", 2, "a1", 3, "a1")
	got := placeRow(rows, 1, domain.PlaceAfter(2))
	if !slices.Equal(idsIn(got), []int64{2, 1, 3}) || !slices.IsSortedFunc(got, domain.CompareItems) || got[0].Rank == got[2].Rank {
		t.Fatalf("rows = %+v, want 2, 1, 3 with distinct ranks", got)
	}
}

func TestPlacementOf_AnchorsOnANeighbourTheStoreHasPlaced(t *testing.T) {
	rows := ranked(1, "a0", 2, "a1", 3, "a2")
	none := func(int64) bool { return false }
	if got := placementOf(rows, 2, none); got != domain.PlaceAfter(1) {
		t.Errorf("placement = %+v, want after 1", got)
	}
	if got := placementOf(rows, 1, none); got != domain.PlaceBefore(2) {
		t.Errorf("placement = %+v, want before 2", got)
	}
	unsaved := func(id int64) bool { return id == 1 }
	if got := placementOf(rows, 2, unsaved); got != domain.PlaceBefore(3) {
		t.Errorf("placement = %+v; an item whose move is not saved yet is no anchor", got)
	}
	if got := placementOf(ranked(5, "a0"), 5, none); got != domain.PlaceTop() {
		t.Errorf("placement of the only item = %+v, want top", got)
	}
}

func TestTally_CountsByTheCategoryOfEachStatus(t *testing.T) {
	book := newStatusBook(domain.BuiltinStatuses())
	rows := []domain.Item{{Status: domain.StatusTodo}, {Status: domain.StatusInProgress}, {Status: domain.StatusDone}, {Status: domain.StatusCancelled}}
	if got := tally(rows, book); got != (itemCounts{open: 1, active: 1, closed: 2}) {
		t.Fatalf("counts = %+v", got)
	}
}

func TestLoadGuard(t *testing.T) {
	var g loadGuard[[]int]
	appendOne := func(xs []int) []int { return append(slices.Clone(xs), 1) }
	g.note(appendOne)
	first := g.ask()
	g.note(appendOne)
	second := g.ask()
	g.note(appendOne)
	if _, ok := g.receive(first, []int{9}); ok {
		t.Fatal("the answer to an older read was taken")
	}
	got, ok := g.receive(second, []int{0})
	if !ok || !slices.Equal(got, []int{0, 1}) {
		t.Fatalf("got %v %v; want the answer with the one edit made after it was asked for", got, ok)
	}
	if g.pending() {
		t.Fatal("the guard still waits after its answer")
	}
	third := g.ask()
	g.fail(third)
	if _, ok := g.receive(third, nil); ok || g.pending() {
		t.Fatal("a failed read still counts")
	}
}
