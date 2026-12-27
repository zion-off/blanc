package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestInspectorResize_DragLeftWidensAndRightNarrows(t *testing.T) {
	h := maximized(t)
	d := h.regionOf(hitInspectorDivider, nil)
	h.press(d.x, d.y+3)
	h.drag(d.x-10, d.y+3)
	if got := h.inspectorWidth(); got != inspectorWide+10 {
		t.Fatalf("width after dragging left = %d, want %d", got, inspectorWide+10)
	}
	h.drag(d.x-4, d.y+3)
	if got := h.inspectorWidth(); got != inspectorWide+4 {
		t.Fatalf("width after dragging back right = %d, want %d", got, inspectorWide+4)
	}
	h.release(d.x-4, d.y+3)
	h.requireFits()
	if moved := h.regionOf(hitInspectorDivider, nil); moved.x != d.x-4 {
		t.Fatalf("divider at column %d, want %d", moved.x, d.x-4)
	}
}

func TestInspectorResize_ReleaseEndsTheDrag(t *testing.T) {
	h := maximized(t)
	d := h.regionOf(hitInspectorDivider, nil)
	h.press(d.x, d.y+3)
	h.drag(d.x-6, d.y+3)
	h.release(d.x-6, d.y+3)
	if !h.m.drag.idle() {
		t.Fatalf("drag = %+v, want idle", *h.m.drag)
	}
	h.drag(d.x-20, d.y+3)
	if got := h.inspectorWidth(); got != inspectorWide+6 {
		t.Fatalf("width changed after release: %d", got)
	}
}

func TestInspectorResize_ClampsAtBothEnds(t *testing.T) {
	h := maximized(t)
	d := h.regionOf(hitInspectorDivider, nil)
	cardW := h.m.ws.grid.cell(0).w
	h.press(d.x, d.y+3)
	h.drag(0, d.y+3)
	if got := h.inspectorWidth(); got != cardW-listMinWidth {
		t.Fatalf("widest = %d, want %d", got, cardW-listMinWidth)
	}
	h.requireFits()
	h.requireText("w1")
	h.drag(h.m.w-1, d.y+3)
	if got := h.inspectorWidth(); got != inspectorWide {
		t.Fatalf("narrowest = %d, want %d", got, inspectorWide)
	}
	h.release(h.m.w-1, d.y+3)
}

func TestInspectorResize_PressElsewhereDoesNotStartADrag(t *testing.T) {
	h := maximized(t)
	d := h.regionOf(hitInspectorDivider, nil)
	row := h.regionOf(hitRow, forItem(1))
	for _, at := range [][2]int{{row.x + 4, row.y}, {d.x + 6, d.y + 3}, {d.x - 1, d.y + 3}} {
		h.press(at[0], at[1])
		if h.m.drag.kind == dragInspector {
			t.Fatalf("press at %v started an inspector drag", at)
		}
		h.drag(at[0]-12, at[1])
		h.release(at[0]-12, at[1])
		if got := h.inspectorWidth(); got != inspectorWide {
			t.Fatalf("press at %v resized the inspector to %d", at, got)
		}
	}
}

func TestInspectorResize_SurvivesAWindowResize(t *testing.T) {
	h := maximized(t)
	d := h.regionOf(hitInspectorDivider, nil)
	h.press(d.x, d.y+3)
	h.drag(d.x-24, d.y+3)
	h.release(d.x-24, d.y+3)
	chosen := h.inspectorWidth()

	h.send(tea.WindowSizeMsg{Width: 90, Height: 30})
	cardW := h.m.ws.grid.cell(0).w
	if got := h.inspectorWidth(); got != min(chosen, cardW-listMinWidth) {
		t.Fatalf("width after shrinking = %d, want it clamped to %d", got, min(chosen, cardW-listMinWidth))
	}
	h.requireFits()
	h.requireText("ASSIGNEE")

	h.send(tea.WindowSizeMsg{Width: 70, Height: 30})
	if h.contains("ASSIGNEE") {
		t.Fatalf("inspector must stay hidden on a narrow terminal:\n%s", h.screen())
	}

	h.send(tea.WindowSizeMsg{Width: 120, Height: 36})
	if got := h.inspectorWidth(); got != chosen {
		t.Fatalf("width after growing back = %d, want %d", got, chosen)
	}
	h.requireFits()
}

func TestInspectorResize_DividerHighlightsOnHoverAndDrag(t *testing.T) {
	h := maximized(t)
	d := h.regionOf(hitInspectorDivider, nil)
	if h.contains("┃") {
		t.Fatal("divider must be plain before the pointer reaches it")
	}
	h.hoverAt(d.x, d.y+3)
	if !h.contains("┃") {
		t.Fatal("divider must highlight under the pointer")
	}
	h.hoverAt(d.x-5, d.y+3)
	if h.contains("┃") {
		t.Fatal("divider must relax when the pointer leaves")
	}
	h.press(d.x, d.y+3)
	h.drag(d.x-5, d.y+3)
	if !h.contains("┃") {
		t.Fatal("divider must stay highlighted while dragged")
	}
	h.release(d.x-5, d.y+3)
}

func TestInspectorResize_NoDividerWithTheInspectorClosed(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	if h.hasRegion(hitInspectorDivider, nil) {
		t.Fatal("grid cards have no divider")
	}
}

func TestInspectorResize_DragIsIgnoredOnceTheCardIsRestored(t *testing.T) {
	h := maximized(t)
	d := h.regionOf(hitInspectorDivider, nil)
	h.press(d.x, d.y+3)
	h.keys("esc")
	h.drag(d.x-20, d.y+3)
	h.release(d.x-20, d.y+3)
	if h.m.ws.split.width != 0 {
		t.Fatalf("width = %d, want the untouched default", h.m.ws.split.width)
	}
}
