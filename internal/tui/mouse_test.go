package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

func TestMouse_ClickSelectsRowAndFocusesItsCard(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	r := h.regionOf(hitRow, forItem(3))
	h.click(r.x+4, r.y)
	if h.m.ws.focus != 2 {
		t.Fatalf("focus = %d", h.m.ws.focus)
	}
	if got := h.selectedTitle(); got != "h1" {
		t.Fatalf("selected = %q", got)
	}
}

func TestMouse_ClickOnCardBackgroundFocusesIt(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	r := h.regionOf(hitCardBody, forList(3))
	h.click(r.x+r.w/2, r.y+r.h/2)
	if h.m.ws.focus != 3 {
		t.Fatalf("focus = %d", h.m.ws.focus)
	}
}

func TestMouse_DoubleClickEditsTheTitle(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	r := h.regionOf(hitRow, forItem(1))
	h.click(r.x+4, r.y)
	h.click(r.x+4, r.y)
	if !h.m.ov.modals.open() {
		t.Fatal("double click must open the title editor")
	}
	h.requireText("w1")
}

func TestMouse_SlowSecondClickIsNotADoubleClick(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	r := h.regionOf(hitRow, forItem(1))
	h.click(r.x+4, r.y)
	h.clock = h.clock.Add(2 * time.Second)
	h.click(r.x+4, r.y)
	if h.m.ov.modals.open() {
		t.Fatal("clicks two seconds apart are not a double click")
	}
}

func TestMouse_AddItemClickOpensTheInput(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.clickRegion(hitAdd, forList(2))
	h.typeText("fresh")
	h.keys("enter")
	if !slices.Contains(be.titles(2), "fresh") {
		t.Fatalf("titles = %v", be.titles(2))
	}
}

func TestMouse_HoverStateFollowsThePointer(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	r := h.regionOf(hitRow, forItem(1))
	h.hoverAt(r.x+4, r.y)
	if h.m.hover.kind != hitRow && h.m.hover.kind != hitRowStatus {
		t.Fatalf("hover = %+v", h.m.hover)
	}
	h.hoverAt(0, 35)
	if h.m.hover.kind == hitRow {
		t.Fatalf("hover must clear when the pointer leaves, got %+v", h.m.hover)
	}
}

func TestMouse_HoverBrightensWithoutUnderlineInColor(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	plain := h.m.frame
	h.keys("c")
	r := h.regionOf(hitShowAll, nil)
	h.hoverAt(r.x+1, r.y)
	hovered := h.m.frame
	if plain == hovered {
		t.Fatal("hover must change the rendering")
	}
	if containsSGR(hovered, "4") {
		t.Fatal("hover must never underline when colour is on")
	}
}

func TestMouse_WheelScrollsTheCardUnderThePointerThenTheGrid(t *testing.T) {
	be := newFakeBackend()
	var titles []string
	for i := range 30 {
		titles = append(titles, "task "+itoa(i+1))
	}
	be.seedList("Long", titles...)
	be.seedList("Other", "x")
	be.seedList("Third", "y")
	h := newHarnessWith(t, be, harnessOpts{width: 80, height: 20})
	r := h.regionOf(hitRow, forItem(1))
	h.wheel(r.x+4, r.y, true)
	if h.m.ws.cards[1].vp.offset == 0 {
		t.Fatal("wheel must scroll the card rows")
	}
	cd := h.m.ws.cards[1]
	for cd.hiddenBelow(cd.rows) > 0 {
		if h.m.ws.scrollY != 0 {
			t.Fatal("the grid scrolled while the card still had rows to scroll")
		}
		h.wheel(r.x+4, r.y, true)
	}
	h.wheel(r.x+4, r.y, true)
	if h.m.ws.scrollY != 0 {
		t.Fatal("the run that reached the end of the card must not pass to the grid")
	}
	h.clock = h.clock.Add(wheelGestureGap + time.Millisecond)
	h.wheel(r.x+4, r.y, true)
	if h.m.ws.scrollY == 0 {
		t.Fatal("after a pause the wheel over a card at its end must scroll the grid")
	}
}

func TestMouse_AGridScrollIsNotTakenByACardThatMovesUnderThePointer(t *testing.T) {
	be := newFakeBackend()
	be.seedList("Short", "a")
	be.seedList("Long", strings.Fields(strings.Repeat("task ", 30))...)
	h := newHarnessWith(t, be, harnessOpts{width: 80, height: 20})
	short := h.regionOf(hitRow, forItem(1))
	long := h.m.ws.cards[2]
	x, y := short.x+4, short.y+short.h+2
	if got := h.m.hits.at(x, y).card; got == long.id {
		t.Fatal("setup: the long card is already under the pointer")
	}
	for range 3 {
		h.wheel(x, y, true)
	}
	if got := h.m.hits.at(x, y).card; got != long.id {
		t.Fatalf("setup: scrolling the grid left card %d under the pointer", got)
	}
	if long.vp.offset != 0 {
		t.Fatalf("the card took the run over, offset = %d", long.vp.offset)
	}
	h.clock = h.clock.Add(wheelGestureGap + time.Millisecond)
	h.wheel(x, y, true)
	if long.vp.offset == 0 {
		t.Fatal("a new run over the card must scroll it")
	}
}

func TestMouse_WheelOnTheBarScrollsChips(t *testing.T) {
	h := newHarnessWith(t, manyLists(12), harnessOpts{width: 100, height: 30})
	h.wheel(10, 0, true)
	if h.m.ws.chipOff == 0 {
		t.Fatal("wheel over the bar must scroll the chips")
	}
}

func TestMouse_DragRowReordersWithinTheCard(t *testing.T) {
	be := newFakeBackend()
	be.seedList("A", "a1", "a2", "a3")
	h := newHarness(t, be, nil)
	src := h.regionOf(hitRow, forItem(1))
	dst := h.regionOf(hitRow, forItem(3))
	h.press(src.x+4, src.y)
	h.drag(dst.x+4, dst.y)
	h.release(dst.x+4, dst.y)
	if got := be.titles(1); !slices.Equal(got, []string{"a2", "a3", "a1"}) {
		t.Fatalf("titles = %v", got)
	}
}

func TestMouse_ClickWithoutMovementDoesNotMove(t *testing.T) {
	be := newFakeBackend()
	be.seedList("A", "a1", "a2")
	h := newHarness(t, be, nil)
	src := h.regionOf(hitRow, forItem(1))
	h.press(src.x+4, src.y)
	h.release(src.x+4, src.y)
	for _, c := range be.calls {
		if len(c) >= 4 && c[:4] == "move" {
			t.Fatalf("calls = %v", be.calls)
		}
	}
}

func TestMouse_DragRowOntoAnotherCardMovesTheItem(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	src := h.regionOf(hitRow, forItem(1))
	dst := h.regionOf(hitRow, forItem(3))
	h.press(src.x+4, src.y)
	h.drag(dst.x+4, dst.y)
	h.release(dst.x+4, dst.y)
	if !slices.Contains(be.titles(2), "w1") || slices.Contains(be.titles(1), "w1") {
		t.Fatalf("work=%v home=%v", be.titles(1), be.titles(2))
	}
}

func TestMouse_DragRowOntoAChipMovesTheItemToTheBottom(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	src := h.regionOf(hitRow, forItem(1))
	chip := h.regionOf(hitChip, forList(3))
	h.press(src.x+4, src.y)
	h.drag(chip.x+1, chip.y)
	h.release(chip.x+1, chip.y)
	if got := be.titles(3); !slices.Equal(got, []string{"r1", "w1"}) {
		t.Fatalf("reading = %v", got)
	}
}

func TestMouse_DragRowOntoCardHeaderLandsOnTop(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	src := h.regionOf(hitRow, forItem(1))
	hdr := h.regionOf(hitCardHeader, forList(3))
	h.press(src.x+4, src.y)
	h.drag(hdr.x+hdr.w/2, hdr.y)
	h.release(hdr.x+hdr.w/2, hdr.y)
	if got := be.titles(3); !slices.Equal(got, []string{"w1", "r1"}) {
		t.Fatalf("reading = %v", got)
	}
}

func TestMouse_DragCardHeaderReordersCards(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	src := h.regionOf(hitCardHeader, forList(1))
	cell, _ := h.m.ws.cellFor(2)
	dst := cell.shift(h.m.ws.area.x, h.m.ws.area.y)
	h.press(src.x+src.w/2, src.y)
	h.drag(dst.x+dst.w-3, dst.y+dst.h-1)
	h.release(dst.x+dst.w-3, dst.y+dst.h-1)
	if !slices.Equal(h.m.ws.shown, []int64{2, 1, 3}) {
		t.Fatalf("shown = %v", h.m.ws.shown)
	}
}

func TestMouse_DragCardToTheLeftHalfPlacesItBefore(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	src := h.regionOf(hitCardHeader, forList(2))
	dst := h.regionOf(hitCardHeader, forList(1))
	h.press(src.x+src.w/2, src.y)
	h.drag(dst.x+3, dst.y)
	h.release(dst.x+3, dst.y)
	if !slices.Equal(h.m.ws.shown, []int64{2, 1, 3}) {
		t.Fatalf("shown = %v", h.m.ws.shown)
	}
}

func TestMouse_DragAutoScrollsTheCardRows(t *testing.T) {
	be := newFakeBackend()
	var titles []string
	for i := range 30 {
		titles = append(titles, "task "+itoa(i+1))
	}
	be.seedList("Long", titles...)
	h := newHarnessWith(t, be, harnessOpts{width: 80, height: 24})
	src := h.regionOf(hitRow, forItem(1))
	h.press(src.x+4, src.y)
	last := h.regionOf(hitAdd, forList(1))
	h.send(tea.MouseMotionMsg{X: last.x + 4, Y: last.y - 1, Button: tea.MouseLeft})
	cd := h.m.ws.cards[1]
	before := cd.vp.offset
	h.send(dragScrollMsg{})
	if cd.vp.offset <= before {
		t.Fatalf("auto-scroll did not move the rows: %d -> %d", before, cd.vp.offset)
	}
}

func TestMouse_DragAutoScrollsTheGridAtTheEdge(t *testing.T) {
	h := newHarnessWith(t, manyLists(6), harnessOpts{width: 80, height: 24})
	src := h.regionOf(hitRow, forItem(1))
	h.press(src.x+4, src.y)
	h.send(tea.MouseMotionMsg{X: 10, Y: 23, Button: tea.MouseLeft})
	h.send(tea.MouseMotionMsg{X: 11, Y: 23, Button: tea.MouseLeft})
	before := h.m.ws.scrollY
	h.send(dragScrollMsg{})
	if h.m.ws.scrollY <= before {
		t.Fatalf("grid did not scroll at the bottom edge: %d -> %d", before, h.m.ws.scrollY)
	}
}

func TestMouse_ScrollbarClickJumpsTheGrid(t *testing.T) {
	h := newHarnessWith(t, manyLists(6), harnessOpts{width: 80, height: 24})
	r := h.regionOf(hitScrollbar, nil)
	h.click(r.x, r.y+r.h-1)
	if h.m.ws.scrollY == 0 {
		t.Fatal("clicking the lower scrollbar must scroll down")
	}
}

func TestMouse_ModalClickOutsideDismisses(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("e")
	if !h.m.ov.modals.open() {
		t.Fatal("editor not open")
	}
	h.click(0, 35)
	if h.m.ov.modals.open() {
		t.Fatal("clicking outside must dismiss the modal")
	}
}

func TestMouse_RightClickIsIgnored(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.send(tea.MouseClickMsg{X: 5, Y: 5, Button: tea.MouseRight})
	if h.m.ov.modals.open() || h.m.ov.popover != nil {
		t.Fatal("right click must do nothing")
	}
}

func containsSGR(frame string, param string) bool {
	for i := 0; i < len(frame); i++ {
		if frame[i] != 0x1b || i+1 >= len(frame) || frame[i+1] != '[' {
			continue
		}
		j := i + 2
		for j < len(frame) && (frame[j] == ';' || frame[j] >= '0' && frame[j] <= '9') {
			j++
		}
		if j >= len(frame) || frame[j] != 'm' {
			continue
		}
		params := splitParams(frame[i+2 : j])
		for k := 0; k < len(params); k++ {
			if params[k] == "38" || params[k] == "48" {
				if k+1 < len(params) && params[k+1] == "2" {
					k += 4
				} else {
					k += 2
				}
				continue
			}
			if params[k] == param {
				return true
			}
		}
	}
	return false
}

func splitParams(s string) []string {
	var out []string
	start := 0
	for i := 0; i <= len(s); i++ {
		if i == len(s) || s[i] == ';' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return out
}

func TestMouse_DragRowAboveTheFirstRowLandsOnTop(t *testing.T) {
	be := newFakeBackend()
	be.seedList("A", "a1", "a2", "a3")
	be.seedList("B", "b1", "b2")
	h := newHarness(t, be, nil)
	gap := h.regionOf(hitCardHeader, forList(1))
	src := h.regionOf(hitRow, forItem(3))
	h.press(src.x+4, src.y)
	h.drag(gap.x+gap.w/2, gap.y+1)
	h.release(gap.x+gap.w/2, gap.y+1)
	if got := be.titles(1); !slices.Equal(got, []string{"a3", "a1", "a2"}) {
		t.Fatalf("same card: A = %v, want [a3 a1 a2]", got)
	}
	gap = h.regionOf(hitCardHeader, forList(2))
	src = h.regionOf(hitRow, forItem(1))
	h.press(src.x+4, src.y)
	h.drag(gap.x+gap.w/2, gap.y+1)
	h.release(gap.x+gap.w/2, gap.y+1)
	if got := be.titles(2); !slices.Equal(got, []string{"a1", "b1", "b2"}) {
		t.Fatalf("other card: B = %v, want [a1 b1 b2]", got)
	}
}

func TestMouse_DragAboveTheFirstRowScrollsTheCardUp(t *testing.T) {
	be := newFakeBackend()
	var titles []string
	for i := range 30 {
		titles = append(titles, "task "+itoa(i+1))
	}
	be.seedList("Long", titles...)
	h := newHarnessWith(t, be, harnessOpts{width: 80, height: 24})
	cd := h.m.ws.cards[1]
	cd.scroll(10, cd.rows)
	h.send(tea.WindowSizeMsg{Width: 80, Height: 24})
	src := h.regionOf(hitRow, func(t hitTarget) bool { return t.index == cd.metrics().stack(cd.rows).at(cd.vp.offset)+1 })
	h.press(src.x+4, src.y)
	hdr := h.regionOf(hitCardHeader, forList(1))
	h.send(tea.MouseMotionMsg{X: hdr.x + 10, Y: hdr.y + 1, Button: tea.MouseLeft})
	before := cd.vp.offset
	h.send(dragScrollMsg{})
	if cd.vp.offset >= before {
		t.Fatalf("auto-scroll above the first row did not move the rows up: %d -> %d", before, cd.vp.offset)
	}
}

func TestMouse_ClickAboveTheFirstRowFocusesWithoutDraggingTheCard(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	hdr := h.regionOf(hitCardHeader, forList(3))
	h.press(hdr.x+hdr.w/2, hdr.y-1)
	if h.m.ws.focus != 3 {
		t.Fatalf("focus = %d", h.m.ws.focus)
	}
	if h.m.drag.kind != dragNone {
		t.Fatalf("a press above the first row started a drag: %+v", *h.m.drag)
	}
}
