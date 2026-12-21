package tui

import (
	"context"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/domain"
)

func TestPopover_SOpensAnchoredToTheSelectedRow(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("s")
	p := h.m.ov.popover
	if p == nil {
		t.Fatal("popover not open")
	}
	h.requireText("New status…")
	if h.contains("Status · ") {
		t.Fatal("the popover must not repeat a heading")
	}
	for _, name := range []string{"To do", "In progress", "Blocked", "Done", "Cancelled"} {
		h.requireText(name)
	}
	row := h.rowOf("New status…")
	if row < 1 {
		t.Fatalf("popover on row %d", row)
	}
	if p.box.x < 0 || p.box.y < 0 || p.box.x+p.box.w > 120 || p.box.y+p.box.h > 36 {
		t.Fatalf("popover %+v leaves the screen", p.box)
	}
}

func TestPopover_CurrentStatusIsMarked(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("s")
	if !strings.Contains(h.screen(), "1 ✓ To do") {
		t.Fatalf("current status not marked:\n%s", h.screen())
	}
}

func TestPopover_DigitPicksTheStatus(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.keys("s", "3")
	if h.m.ov.popover != nil {
		t.Fatal("popover must close after a pick")
	}
	if got := be.statusOf("w1"); got != be.statuses[2].Key {
		t.Fatalf("status = %q, want %q", got, be.statuses[2].Key)
	}
}

func TestPopover_JKAndEnterPick(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.keys("s", "j", "j", "enter")
	if got := be.statusOf("w1"); got != be.statuses[2].Key {
		t.Fatalf("status = %q, want %q", got, be.statuses[2].Key)
	}
}

func TestPopover_CursorClampsAtBothEnds(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("s", "k", "k")
	if h.m.ov.popover.cursor != 0 {
		t.Fatalf("cursor = %d", h.m.ov.popover.cursor)
	}
	for range 30 {
		h.keys("j")
	}
	if got, want := h.m.ov.popover.cursor, h.m.ov.popover.optionCount()-1; got != want {
		t.Fatalf("cursor = %d, want %d", got, want)
	}
}

func TestPopover_EscapeClosesWithoutChanging(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.keys("s", "j", "esc")
	if h.m.ov.popover != nil || be.statusOf("w1") != "todo" {
		t.Fatalf("popover=%v status=%q", h.m.ov.popover, be.statusOf("w1"))
	}
}

func TestPopover_ClickingTheCurrentStatusIsANoop(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.keys("s", "1")
	for _, c := range be.calls {
		if strings.HasPrefix(c, "update-item") {
			t.Fatalf("picking the current status must not write: %v", be.calls)
		}
	}
}

func TestPopover_ClickOnStatusTextOpensItAndClickOnOptionPicks(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.clickRegion(hitRowStatus, forItem(1))
	if h.m.ov.popover == nil {
		t.Fatal("clicking the status text must open the popover")
	}
	h.clickRegion(hitPopoverOption, func(t hitTarget) bool { return t.index == 3 })
	if got := be.statusOf("w1"); got != "done" {
		t.Fatalf("status = %q", got)
	}
	if h.m.ov.popover != nil {
		t.Fatal("popover still open")
	}
}

func TestPopover_ClickOutsideDismisses(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.keys("s")
	h.click(110, 30)
	if h.m.ov.popover != nil {
		t.Fatal("outside click must dismiss the popover")
	}
	if be.statusOf("w1") != "todo" {
		t.Fatal("outside click must not change the status")
	}
}

func TestPopover_NewStatusFlowCreatesAndAppliesTheStatus(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.keys("s")
	for range 20 {
		h.keys("j")
	}
	h.keys("enter")
	h.requireText("New status")
	h.typeText("Waiting")
	h.keys("enter")
	h.requireText("Category of")
	h.keys("j", "enter")
	if !slices.ContainsFunc(be.statuses, func(s domain.Status) bool { return s.Key == "waiting" && s.Category == domain.CategoryActive }) {
		t.Fatalf("statuses = %+v", be.statuses)
	}
	if got := be.statusOf("w1"); got != "waiting" {
		t.Fatalf("status = %q", got)
	}
}

func TestPopover_ListsCustomStatusesWithTheirCategory(t *testing.T) {
	be := demoBackend()
	h := newHarness(t, be, nil)
	h.keys("s")
	h.requireText("In review")
	h.requireText("Shipped")
	h.requireText("Someday")
}

func TestPopover_StaysOnScreenNearTheBottomEdge(t *testing.T) {
	be := newFakeBackend()
	var titles []string
	for i := range 30 {
		titles = append(titles, "task "+itoa(i+1))
	}
	be.seedList("Long", titles...)
	h := newHarnessWith(t, be, harnessOpts{width: 80, height: 24})
	for range 17 {
		h.keys("j")
	}
	h.keys("s")
	p := h.m.ov.popover
	if p == nil {
		t.Fatal("popover not open")
	}
	if p.box.y+p.box.h > 24 || p.box.y < 0 {
		t.Fatalf("popover %+v does not fit in 80x24", p.box)
	}
}

func TestPopover_OptionHitRowsMatchTheRenderedRows(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("s")
	p := h.m.ov.popover
	lines := splitLines(h.screen())
	for i, s := range p.statuses {
		if row := lines[p.optionRect(i).y]; !strings.Contains(row, s.Name) {
			t.Errorf("option %d (%s) hit row shows %q", i, s.Name, row)
		}
	}
	if row := lines[p.optionRect(len(p.statuses)).y]; !strings.Contains(row, "New status") {
		t.Errorf("new status hit row shows %q", row)
	}
}

func TestPopover_ClickingTheRenderedRowPicksThatStatus(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.keys("s")
	row := h.rowOf("Blocked")
	h.click(40, row)
	if got := be.statusOf("w1"); got != "blocked" {
		t.Fatalf("status = %q", got)
	}
}

func TestPopover_TallerThanTheScreenIsClippedNotOverflowing(t *testing.T) {
	be := threeLists()
	be.statuses = append(be.statuses, domainStatus("a", "A", "open"), domainStatus("b", "B", "open"), domainStatus("c", "C", "open"), domainStatus("d", "D", "open"))
	h := newHarnessWith(t, be, harnessOpts{width: 46, height: 10})
	h.keys("s")
	if got := len(splitLines(h.m.frame)); got != 10 {
		t.Fatalf("frame has %d lines", got)
	}
}

func TestPopover_ItemScrolledOffTheGridDoesNotOpen(t *testing.T) {
	be := newFakeBackend()
	for i := range 6 {
		be.seedList("List "+itoa(i+1), "a", "b", "c")
	}
	h := newHarnessWith(t, be, harnessOpts{width: 100, height: 24})
	for range 5 {
		h.wheel(0, 12, true)
	}
	if h.m.ws.scrollY == 0 || h.m.ws.focus != 1 {
		t.Fatalf("setup: scrollY = %d, focus = %d", h.m.ws.scrollY, h.m.ws.focus)
	}
	h.keys("s")
	if p := h.m.ov.popover; p != nil {
		t.Fatalf("popover opened at %+v for a row scrolled off the grid", p.box)
	}
	h.requireText("The item is not visible.")
}

func TestPopover_FollowsItsRowWhenTheTerminalResizes(t *testing.T) {
	be := newFakeBackend()
	be.seedList("Work", "w1", "w2", "w3")
	be.seedList("Home", "h1", "h2")
	h := newHarnessWith(t, be, harnessOpts{width: 100, height: 24})
	h.keys("l", "s")
	if h.m.ov.popover == nil {
		t.Fatal("popover not open")
	}
	h.send(tea.WindowSizeMsg{Width: 60, Height: 24})
	p := h.m.ov.popover
	if p == nil {
		t.Fatal("popover closed by the resize")
	}
	if want := h.regionOf(hitRowStatus, forItem(4)); p.anchor != want {
		t.Fatalf("popover anchored at %+v after the resize, h1's status is at %+v", p.anchor, want)
	}
}

func TestPopover_FollowsItsRowWhenItemsChangeElsewhere(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.keys("j", "s")
	remove := func(id int64) {
		t.Helper()
		if err := (itemAdapter{be}).Delete(context.Background(), []domain.Item{h.heldItem(id)}); err != nil {
			t.Fatal(err)
		}
		h.send(changeMsg{change: domain.Change{Entity: domain.EntityItem, Op: domain.OpDeleted, ListID: 1}})
		h.send(reloadTickMsg{})
	}

	remove(1)
	p := h.m.ov.popover
	if p == nil {
		t.Fatal("popover closed when another item was removed")
	}
	if want := h.regionOf(hitRowStatus, forItem(2)); p.anchor != want {
		t.Fatalf("popover anchored at %+v, w2's status moved to %+v", p.anchor, want)
	}

	remove(2)
	if p := h.m.ov.popover; p != nil {
		t.Fatalf("popover still open at %+v for a removed item", p.box)
	}
}
