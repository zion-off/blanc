package tui

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestInspectorSplit_DefaultsToTheStandardWidth(t *testing.T) {
	var s inspectorSplit
	if got := s.widthFor(120); got != inspectorWide {
		t.Fatalf("default width = %d, want %d", got, inspectorWide)
	}
}

func TestInspectorSplit_HiddenBelowTheMinimumCardWidth(t *testing.T) {
	s := inspectorSplit{width: 50}
	if got := s.widthFor(inspectorMin - 1); got != 0 {
		t.Fatalf("width on a narrow card = %d, want 0", got)
	}
}

func TestInspectorSplit_ClampsToTheInspectorAndListMinimums(t *testing.T) {
	cases := []struct {
		name    string
		divider int
		want    int
	}{
		{"inside the range", 70, 50},
		{"far left keeps the list usable", 1, 120 - listMinWidth},
		{"far right keeps the inspector", 119, inspectorWide},
	}
	for _, tc := range cases {
		var s inspectorSplit
		s.moveDivider(120, tc.divider)
		if got := s.widthFor(120); got != tc.want {
			t.Errorf("%s: width = %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestInspectorSplit_ReclampsWhenTheCardShrinks(t *testing.T) {
	var s inspectorSplit
	s.moveDivider(160, 60)
	if got := s.widthFor(100); got != 100-listMinWidth {
		t.Fatalf("width after shrinking = %d, want %d", got, 100-listMinWidth)
	}
	if got := s.widthFor(160); got != 100 {
		t.Fatalf("width after growing back = %d, want 100", got)
	}
}

func TestInspectorSplit_IgnoresMovesOnCardsWithoutAnInspector(t *testing.T) {
	var s inspectorSplit
	s.moveDivider(inspectorMin-1, 10)
	if s.width != 0 {
		t.Fatalf("width = %d, want unchanged", s.width)
	}
}

func TestMaximize_InspectorHonoursTheChosenWidth(t *testing.T) {
	h := maximized(t)
	h.m.ws.split.width = 60
	h.send(keyMsg("j"))
	lines := splitLines(h.screen())
	sep := runeIndex(lines[1+gridMarginY+cardPadY], "│")
	cardW := h.m.ws.grid.cell(0).w
	if want := gridMarginX + cardW - 60; sep != want {
		t.Fatalf("divider at column %d, want %d", sep, want)
	}
	h.requireFits()
}

func maximized(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t, threeLists(), nil)
	h.keys("z")
	return h
}

func (h *harness) inspectorWidth() int {
	h.t.Helper()
	return h.m.ws.inspectorWidth(h.m.ws.grid.cell(0).w)
}

func (h *harness) requireFits() {
	h.t.Helper()
	for i, line := range splitLines(h.m.frame) {
		if w := ansi.StringWidth(line); w > h.m.w {
			h.t.Fatalf("line %d is %d columns wide on a %d column terminal", i, w, h.m.w)
		}
	}
}
