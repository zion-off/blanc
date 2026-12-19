package tui

import (
	"fmt"
	"testing"

	"github.com/zion-off/blanc/internal/domain"
)

func TestInspectorScroll_ResolveClampsAndRevealsAndResetsPerItem(t *testing.T) {
	var s inspectorScroll
	s.resolve(1, 30, 10, -1, -1)
	s.by(50)
	if got := s.resolve(1, 30, 10, -1, -1); got != 20 {
		t.Fatalf("offset = %d, want the last window start 20", got)
	}
	s.by(-100)
	if got := s.resolve(1, 30, 10, -1, -1); got != 0 {
		t.Fatalf("offset = %d, want 0", got)
	}
	if got := s.resolve(1, 30, 10, 14, 18); got != 9 {
		t.Fatalf("offset = %d, want the editor bottom in view at 9", got)
	}
	if got := s.resolve(1, 30, 10, 3, 5); got != 3 {
		t.Fatalf("offset = %d, want the editor top in view at 3", got)
	}
	s.by(5)
	if got := s.resolve(2, 30, 10, -1, -1); got != 0 {
		t.Fatalf("offset = %d, want a new item to start at the top", got)
	}
}

func manyKeys(n int) domain.Meta {
	meta := domain.Meta{}
	for i := range n {
		meta[fmt.Sprintf("key%02d", i)] = "value"
	}
	return meta
}

func TestInspectorScroll_WheelRevealsTheRestOfALongInspector(t *testing.T) {
	be := threeLists()
	be.items[0].Meta = manyKeys(12)
	h := newHarnessWith(t, be, harnessOpts{width: 120, height: 24})
	h.keys("z")
	if h.contains("+ add") {
		t.Fatalf("the add line should be below the fold:\n%s", h.screen())
	}
	pane := h.regionOf(hitInspectorPane, nil)
	for range 8 {
		h.wheel(pane.x+4, pane.y+4, true)
	}
	h.requireText("+ add")
	h.requireFits()
	for range 20 {
		h.wheel(pane.x+4, pane.y+4, false)
	}
	h.requireText("STATUS")
}

func TestInspectorScroll_StartsAtTheTopForAnotherItem(t *testing.T) {
	be := threeLists()
	be.items[0].Meta = manyKeys(12)
	h := newHarnessWith(t, be, harnessOpts{width: 120, height: 24})
	h.keys("z")
	pane := h.regionOf(hitInspectorPane, nil)
	for range 8 {
		h.wheel(pane.x+4, pane.y+4, true)
	}
	h.keys("j")
	h.requireText("STATUS")
}

func TestInspectorScroll_AnEditorOnALongInspectorIsRevealed(t *testing.T) {
	be := threeLists()
	be.items[0].Meta = manyKeys(12)
	h := newHarnessWith(t, be, harnessOpts{width: 120, height: 24})
	h.keys("z", "M")
	h.typeText("new")
	h.requireText("new")
	h.keys("enter")
	h.typeText("value")
	h.keys("enter")
	if got := be.items[0].Meta["new"]; got != "value" {
		t.Fatalf("meta = %v", be.items[0].Meta)
	}
}
