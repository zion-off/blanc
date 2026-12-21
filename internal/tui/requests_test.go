package tui

import (
	"context"
	"slices"
	"strings"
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
