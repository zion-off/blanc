package tui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charmbracelet/x/ansi"
)

var layoutSizes = [][2]int{{80, 24}, {120, 36}, {200, 50}, {40, 10}, {46, 12}, {60, 30}, {100, 10}}

func TestLayout_FrameAlwaysFillsExactlyTheTerminal(t *testing.T) {
	for _, size := range layoutSizes {
		w, hgt := size[0], size[1]
		for _, keys := range [][]string{nil, {"z"}, {"s"}, {"v"}, {"n"}} {
			h := newHarnessWith(t, demoBackend(), harnessOpts{width: w, height: hgt})
			h.keys(keys...)
			lines := splitLines(h.m.frame)
			if len(lines) != hgt {
				t.Fatalf("%dx%d keys %v: frame has %d lines", w, hgt, keys, len(lines))
			}
			for i, line := range lines {
				if got := ansi.StringWidth(line); got != w {
					t.Fatalf("%dx%d keys %v: line %d is %d wide: %q", w, hgt, keys, i, got, ansi.Strip(line))
				}
			}
		}
	}
}

func TestLayout_CardsNeverNarrowerThanTheMinimumNorTallerThanTheArea(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {120, 36}, {200, 50}} {
		h := newHarnessWith(t, demoBackend(), harnessOpts{width: size[0], height: size[1]})
		g := h.m.ws.grid
		if len(g.cells) != 6 {
			t.Fatalf("%v: cells = %d", size, len(g.cells))
		}
		for i, c := range g.cells {
			if c.w < minCardWidth {
				t.Errorf("%v: card %d is %d wide", size, i, c.w)
			}
			if limit := cardLimit(h.m.ws.area.h, len(g.cells)); c.h < minCardHeight || c.h > limit {
				t.Errorf("%v: card %d is %d tall, want %d to %d", size, i, c.h, minCardHeight, limit)
			}
		}
	}
}

func TestLayout_ACardIsAsTallAsItsItems(t *testing.T) {
	be := newFakeBackend()
	be.seedList("Empty")
	be.seedList("Few", "a", "b")
	be.seedList("Many", strings.Fields(strings.Repeat("item ", 30))...)
	h := newHarnessWith(t, be, harnessOpts{width: 200, height: 40})
	cells := h.m.ws.grid.cells
	chrome := h.m.ws.cards[1].chrome()
	if want := []int{minCardHeight, chrome + 2*(itemFrameRows+1), cardLimit(h.m.ws.area.h, 3)}; cells[0].h != want[0] || cells[1].h != want[1] || cells[2].h != want[2] {
		t.Fatalf("heights = %d, %d, %d, want %v", cells[0].h, cells[1].h, cells[2].h, want)
	}
}

func TestLayout_ColumnsPerTerminalSize(t *testing.T) {
	want := map[[2]int]int{{80, 24}: 1, {120, 36}: 2, {200, 50}: 4}
	for size, cols := range want {
		h := newHarnessWith(t, demoBackend(), harnessOpts{width: size[0], height: size[1]})
		if got := h.m.ws.grid.cols; got != cols {
			t.Errorf("%v: %d columns, want %d", size, got, cols)
		}
	}
}

func TestLayout_OverflowingGridScrollsAndShowsAScrollbar(t *testing.T) {
	h := newHarnessWith(t, demoBackend(), harnessOpts{width: 80, height: 24})
	if !h.m.ws.grid.scrollbar || !h.hasRegion(hitScrollbar, nil) {
		t.Fatal("expected a scrollbar at 80x24 with six cards")
	}
	h.keys("6")
	if h.m.ws.scrollY == 0 {
		t.Fatal("focusing the last card must scroll it into view")
	}
	h.requireText("6 Party planning")
	h.keys("1")
	if h.m.ws.scrollY != 0 {
		t.Fatalf("focusing the first card must scroll back, scrollY = %d", h.m.ws.scrollY)
	}
}

func TestLayout_FittingGridHasNoScrollbar(t *testing.T) {
	h := newHarnessWith(t, demoBackend(), harnessOpts{width: 200, height: 100})
	if h.m.ws.grid.scrollbar || h.hasRegion(hitScrollbar, nil) {
		t.Fatal("no scrollbar expected when everything fits")
	}
}

func TestLayout_ResizeReflowsTheGrid(t *testing.T) {
	h := newHarnessWith(t, demoBackend(), harnessOpts{width: 200, height: 50})
	h.send(tea.WindowSizeMsg{Width: 80, Height: 24})
	if h.m.ws.grid.cols != 1 {
		t.Fatalf("cols after shrinking = %d", h.m.ws.grid.cols)
	}
	h.send(tea.WindowSizeMsg{Width: 200, Height: 50})
	if h.m.ws.grid.cols != 4 {
		t.Fatalf("cols after growing = %d", h.m.ws.grid.cols)
	}
}

func TestHitTesting_EveryCellPointResolvesToItsOwnCard(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {120, 36}, {200, 50}} {
		h := newHarnessWith(t, demoBackend(), harnessOpts{width: size[0], height: size[1]})
		ws := h.m.ws
		for _, id := range ws.shown {
			cell, ok := ws.cellFor(cardOf(id))
			if !ok {
				continue
			}
			visible := cell.shift(ws.area.x, ws.area.y-ws.scrollY).intersect(ws.area)
			if visible.empty() {
				continue
			}
			for _, p := range [][2]int{{visible.x + 2, visible.y + 1}, {visible.x + visible.w/2, visible.y + visible.h/2}} {
				if got := h.m.hits.at(p[0], p[1]); got.card != cardOf(id) {
					t.Errorf("%v: point %v inside card %d resolves to list %d (%+v)", size, p, id, got.card, got)
				}
			}
		}
	}
}

func TestHitTesting_GapsAndOutsideResolveToNothing(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	if got := h.m.hits.at(500, 500); got.kind != hitNone {
		t.Fatalf("far outside = %+v", got)
	}
	cell, _ := h.m.ws.cellFor(1)
	gap := h.m.hits.at(h.m.ws.area.x+cell.x+cell.w, h.m.ws.area.y+3)
	if gap.kind != hitNone {
		t.Fatalf("the gap between cards must not be clickable, got %+v", gap)
	}
}

func TestHitTesting_RegionsStayInsideTheScreen(t *testing.T) {
	h := newHarnessWith(t, demoBackend(), harnessOpts{width: 80, height: 24})
	h.keys("6", "s")
	for _, r := range h.m.hits.regions {
		if r.area.empty() || r.target.kind == hitBlocker {
			continue
		}
		if r.area.x < 0 || r.area.y < 0 || r.area.x+r.area.w > 80 || r.area.y+r.area.h > 24 {
			t.Fatalf("region %+v of kind %d leaves the screen", r.area, r.target.kind)
		}
	}
}

func TestHitTesting_PopoverBlocksTheCardsBehindIt(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("s")
	p := h.m.ov.popover
	got := h.m.hits.at(p.box.x+p.box.w/2, p.box.y+1)
	if got.kind != hitPopoverOption && got.kind != hitBlocker {
		t.Fatalf("a click on the popover reached %+v", got)
	}
}

func headerOf(t *testing.T, h *harness, width int) string {
	t.Helper()
	c := h.m.ws.cards[1]
	c.setBody(8, 40)
	view := &cardView{
		t: h.m.th, c: c, rect: rect{0, 0, width, 12}, number: 1, focused: true, statuses: h.m.ws.statuses, marks: h.m.ws.marks,
		keys: h.m.keys, now: testTime, emit: h.m.hits.emitter(rect{}, rect{}),
	}
	return ansi.Strip(view.lines()[cardPadY])
}

func TestHeader_AssigneeIsDroppedOnNarrowCards(t *testing.T) {
	be := newFakeBackend()
	be.seedList("Quite a long list name indeed", "a")
	be.lists[0].Assignee = "someone"
	h := newHarnessWith(t, be, harnessOpts{width: 120, height: 20})

	wide := headerOf(t, h, 72)
	if !contains(wide, "@someone") || contains(wide, "done") {
		t.Fatalf("wide header = %q", wide)
	}
	narrow := headerOf(t, h, 33)
	if contains(narrow, "@someone") {
		t.Fatalf("below 34 columns the assignee is dropped: %q", narrow)
	}
	if got := ansi.StringWidth(narrow); got != 33 {
		t.Fatalf("narrow header width = %d", got)
	}
}

func TestHeader_AssigneeShrinksBeforeTheName(t *testing.T) {
	be := newFakeBackend()
	be.seedList("Groceries", "a")
	be.lists[0].Assignee = "someone-with-a-very-long-handle"
	h := newHarnessWith(t, be, harnessOpts{width: 120, height: 20})
	header := headerOf(t, h, 46)
	if !contains(header, "Groceries") || !contains(header, "…") {
		t.Fatalf("header = %q", header)
	}
}

func TestHeader_LongNamesTruncateWithAnEllipsis(t *testing.T) {
	be := newFakeBackend()
	name := "An extraordinarily long list name that cannot possibly fit in forty six columns"
	be.seedList(name, "a")
	be.lists[0].Assignee = "sam"
	h := newHarnessWith(t, be, harnessOpts{width: 60, height: 20})
	row := h.line(h.rowOf("1 An"))
	if !contains(row, "…") || contains(row, "done") {
		t.Fatalf("header = %q", row)
	}
}

func TestRows_DoneDimmedAndCancelledStruckThroughAndStatusNeverDroppedOnWideCards(t *testing.T) {
	be := demoBackend()
	h := newHarnessWith(t, be, harnessOpts{width: 120, height: 150})
	for _, want := range []string{"In progress", "Blocked", "Done", "Shipped"} {
		h.requireText(want)
	}
	h.keys("z")
	h.requireText("Cancelled")
	if !containsSGR(h.m.frame, "9") {
		t.Fatal("cancelled items must be struck through")
	}
}

func TestLayout_NavigatingScrollsTheFocusedCardIntoView(t *testing.T) {
	h := newHarnessWith(t, demoBackend(), harnessOpts{width: 80, height: 24})
	h.keys("6")
	h.m.ws.scrollY = 0
	h.keys("j")
	cell, _ := h.m.ws.cellFor(h.m.ws.focus)
	if ws := h.m.ws; cell.y < ws.scrollY || cell.y+cell.h > ws.scrollY+ws.area.h {
		t.Fatalf("card %+v is outside the view at scroll %d", cell, ws.scrollY)
	}
}

func TestLayout_CardsInOneColumnDropAboveOrBelow(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	src := h.regionOf(hitCardHeader, forList(1))
	below, _ := h.m.ws.cellFor(2)
	x := h.m.ws.area.x + below.x + 2
	h.press(src.x+src.w/2, src.y)
	h.drag(x, h.m.ws.area.y+below.y+below.h-1)
	if d := h.m.drag; !d.dropStacked || !d.dropAfter {
		t.Fatalf("drag over the lower half of the card below = %+v", *d)
	}
	h.release(x, h.m.ws.area.y+below.y+below.h-1)
	if want := []int64{2, 1, 3}; !slices.Equal(h.m.ws.shown, want) {
		t.Fatalf("order = %v, want %v", h.m.ws.shown, want)
	}
}
