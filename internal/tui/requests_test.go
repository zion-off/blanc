package tui

import (
	"context"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

func TestRequests_AnEditSendsOnlyItsWriteAndDropsItsEcho(t *testing.T) {
	cases := []struct {
		name string
		do   func(h *harness)
		call string
	}{
		{"toggle", func(h *harness) { h.keys("x") }, "toggle 1"},
		{"set status", func(h *harness) { h.keys("s", "j", "enter") }, "update-item 1"},
		{"add", func(h *harness) { h.keys("a"); h.typeText("new"); h.keys("enter") }, "add-item new"},
		{"move", func(h *harness) { h.keys("J") }, "move 1 kind=3 anchor=2"},
		{"move to list", func(h *harness) { h.keys("m", "enter") }, "move-to-list 1 -> 2"},
		{"delete", func(h *harness) { h.keys("D", "y") }, "delete-item 1"},
		{"rename list", func(h *harness) { h.keys("r"); h.typeText("s"); h.keys("enter") }, "update-list 1"},
		{"new list", func(h *harness) { h.keys("n"); h.typeText("Garden"); h.keys("enter") }, "create-list Garden"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			be := threeLists()
			h := newHarness(t, be, nil)
			be.calls = nil
			tc.do(h)
			h.send(reloadTickMsg{})
			if !slices.Equal(be.calls, []string{tc.call}) {
				t.Fatalf("calls = %v, want only %q", be.calls, tc.call)
			}
			if !slices.Equal(heldRows(h), storedRows(be)) {
				t.Fatalf("the view shows %v, the store has %v", heldRows(h), storedRows(be))
			}
			before := h.screen()
			be.calls = nil
			h.deliver()
			if len(be.calls) != 0 || h.screen() != before {
				t.Fatalf("the echo of the view's own write read %v or changed the screen:\n%s", be.calls, h.screen())
			}
		})
	}
}

// heldRows describes every list and item the view holds, in order.
func heldRows(h *harness) []string {
	var out []string
	for _, l := range h.m.ws.lists {
		out = append(out, l.Name)
		if cd, ok := h.m.ws.cards[l.ID]; ok {
			for _, it := range cd.all {
				out = append(out, "  "+it.Title+" "+it.Status)
			}
		}
	}
	return out
}

func storedRows(be *fakeBackend) []string {
	var out []string
	for _, l := range be.lists {
		out = append(out, l.Name)
		for _, it := range be.sorted(l.ID) {
			out = append(out, "  "+it.Title+" "+it.Status)
		}
	}
	return out
}

func TestRequests_CountsComeFromTheRows(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	be.calls = nil
	h.keys("x")
	if !strings.Contains(h.line(0), "Work 1/2") || slices.Contains(be.calls, "summaries") {
		t.Fatalf("bar = %q, calls = %v; the counts follow the rows without a read", h.line(0), be.calls)
	}
}

func TestRequests_AnItemChangeInAListWithoutRowsReadsTheCounts(t *testing.T) {
	be := threeLists()
	h := newHarnessWith(t, be, harnessOpts{view: ViewSpec{Lists: []string{"Work"}}})
	if _, err := (itemAdapter{be}).MoveToList(context.Background(), h.heldItem(1), 2, domain.PlaceBottom()); err != nil {
		t.Fatal(err)
	}
	be.calls = nil
	h.deliver()
	if !slices.Equal(be.calls, []string{"summaries"}) {
		t.Fatalf("calls = %v, want one read of the counts of the list the view does not hold", be.calls)
	}
}

func TestRequests_ADeleteElsewhereRemovesTheRow(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	if err := (itemAdapter{be}).Delete(context.Background(), []domain.Item{h.heldItem(1)}); err != nil {
		t.Fatal(err)
	}
	be.calls = nil
	h.deliver()
	if h.contains("w1") || len(be.calls) != 0 {
		t.Fatalf("calls = %v:\n%s", be.calls, h.screen())
	}
	stale := h.m.ws.cards[1].all[0]
	revived := domain.Item{ID: 1, ListID: 1, Title: "w1", Status: domain.StatusTodo, Rank: "Z", UpdatedAt: stale.UpdatedAt.Add(time.Hour)}
	h.send(changeMsg{change: domain.Change{Entity: domain.EntityItem, Op: domain.OpUpdated, ListID: 1, Ref: "1", Item: &revived}})
	if h.contains("w1") {
		t.Fatal("a change that was on its way before the delete brought the item back")
	}
}

// gatedMoves holds every move until it is released, and counts them.
type gatedMoves struct {
	ItemService
	release chan struct{}
	moves   atomic.Int64
}

func (g *gatedMoves) Move(ctx context.Context, held domain.Item, at domain.Placement) (domain.ItemsWritten, error) {
	g.moves.Add(1)
	<-g.release
	return g.ItemService.Move(ctx, held, at)
}

func TestMoves_ThreeQuickPressesMoveTheItemThreePlaces(t *testing.T) {
	be := fiveItems()
	svc := be.services()
	gate := &gatedMoves{ItemService: svc.Items, release: make(chan struct{}, 8)}
	svc.Items = gate
	h := newHarnessOn(t, svc, harnessOpts{})
	h.be = be
	h.run(h.m.Init())
	h.pressAsync("J")
	h.pressAsync("J")
	h.pressAsync("J")
	if got := rowTitlesOf(h.m.ws.cards[1]); !slices.Equal(got, []string{"two", "three", "four", "one", "five"}) {
		t.Fatalf("rows = %v; each press moves the item at once", got)
	}
	if h.selectedTitle() != "one" {
		t.Fatalf("selected = %q; the cursor follows the moved item", h.selectedTitle())
	}
	gate.release <- struct{}{}
	h.awaitResult()
	gate.release <- struct{}{}
	h.awaitResult()
	if n := gate.moves.Load(); n != 2 {
		t.Errorf("%d moves sent, want 2: the first press and the other two merged", n)
	}
	if got := be.titles(1); !slices.Equal(got, []string{"two", "three", "four", "one", "five"}) {
		t.Fatalf("store order = %v", got)
	}
	if got := rowTitlesOf(h.m.ws.cards[1]); !slices.Equal(got, be.titles(1)) {
		t.Fatalf("rows = %v, store = %v", got, be.titles(1))
	}
	if h.m.ws.marks.shown(rowMark(1)) || h.m.ws.cards[1].moves.saving() {
		t.Fatal("the move left a mark or a busy queue behind")
	}
}

func TestMoves_AReadThatArrivesWhileMovesSaveWaitsForThem(t *testing.T) {
	be := fiveItems()
	svc := be.services()
	gate := &gatedMoves{ItemService: svc.Items, release: make(chan struct{}, 8)}
	svc.Items = gate
	h := newHarnessOn(t, svc, harnessOpts{})
	h.be = be
	h.run(h.m.Init())
	h.pressAsync("J")
	h.send(h.m.ctl.reload(plan(false, 1))())
	if got := rowTitlesOf(h.m.ws.cards[1]); got[1] != "one" {
		t.Fatalf("rows = %v; a read taken before the move saved undid it", got)
	}
	gate.release <- struct{}{}
	h.awaitResult()
	if got := rowTitlesOf(h.m.ws.cards[1]); !slices.Equal(got, []string{"two", "one", "three", "four", "five"}) {
		t.Fatalf("rows = %v", got)
	}
}

type failingMoves struct{ ItemService }

func (failingMoves) Move(context.Context, domain.Item, domain.Placement) (domain.ItemsWritten, error) {
	return domain.ItemsWritten{}, domain.Conflict("item", "1")
}

func TestMoves_AFailedMoveReadsTheCardAgain(t *testing.T) {
	be := fiveItems()
	svc := be.services()
	svc.Items = failingMoves{svc.Items}
	h := newHarnessOn(t, svc, harnessOpts{})
	h.be = be
	h.run(h.m.Init())
	be.calls = nil
	h.keys("J")
	if got := rowTitlesOf(h.m.ws.cards[1]); got[0] != "one" {
		t.Fatalf("rows = %v; a failed move goes back to the stored order", got)
	}
	if !slices.Equal(be.calls, []string{"items 1"}) {
		t.Fatalf("calls = %v, want the card read again", be.calls)
	}
}

func TestAssign_ThePickerReadsTheStoreOncePerOpening(t *testing.T) {
	be := threeLists()
	assignees := app.NewAssignees(storeLists{be}, itemAdapter{be}, fixedOffers{}, app.NewRecorder(nil, domain.Author{}, nil), discardLog())
	h := newHarnessWith(t, be, harnessOpts{assignees: assignees})
	for range 2 {
		be.calls = nil
		h.keys("A")
		h.settleFor(50 * time.Millisecond)
		if !slices.Equal(be.calls, []string{"items all"}) {
			t.Fatalf("calls = %v, want one read of every list", be.calls)
		}
		h.keys("esc")
	}
}
