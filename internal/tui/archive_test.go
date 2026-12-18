package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func archivedNames(h *harness) []string {
	var names []string
	for _, l := range h.m.ws.archived {
		names = append(names, l.Name)
	}
	return names
}

func TestArchive_KeyHidesTheFocusedListAndCountsIt(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.keys("l", "Z")

	if slices.Contains(listNames(h), "Home") || !slices.Equal(archivedNames(h), []string{"Home"}) {
		t.Fatalf("lists = %v, archived = %v", listNames(h), archivedNames(h))
	}
	if h.m.ws.isShown(2) || h.m.ws.cards[2] != nil {
		t.Errorf("an archived list must leave the view, shown = %v", h.m.ws.shown)
	}
	h.requireText("Archived “Home”")
	if !strings.Contains(h.line(0), "Work") || strings.Contains(h.line(0), "Home") {
		t.Errorf("bar = %q", h.line(0))
	}
}

func listNames(h *harness) []string {
	var names []string
	for _, l := range h.m.ws.lists {
		names = append(names, l.Name)
	}
	return names
}

func TestArchive_HeaderButtonSitsLeftOfMaximize(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	r := h.regionOf(hitCardHeader, forList(1))
	h.hoverAt(r.x+5, r.y)

	archive := h.regionOf(hitCardArchive, forList(1))
	maximize := h.regionOf(hitCardMaximize, forList(1))
	if archive.x+archive.w != maximize.x || archive.y != maximize.y {
		t.Fatalf("archive %+v must sit directly left of maximize %+v", archive, maximize)
	}
	if !strings.Contains(h.line(archive.y), archiveGlyph) {
		t.Errorf("header lacks the archive glyph: %q", h.line(archive.y))
	}

	h.clickRegion(hitCardArchive, forList(1))
	if !slices.Equal(archivedNames(h), []string{"Work"}) {
		t.Fatalf("archived = %v", archivedNames(h))
	}
}

func TestArchive_ViewsSkipArchivedListsWithAWarning(t *testing.T) {
	be := threeLists()
	be.lists[0].Archived = true
	h := newHarnessWith(t, be, harnessOpts{view: ViewSpec{Name: "w", Lists: []string{"Work", "Home"}}})
	if !slices.Equal(h.m.ws.shown, []int64{2}) {
		t.Fatalf("shown = %v", h.m.ws.shown)
	}
	h.requireText(fmt.Sprintf("list %q is archived; skipped", "Work"))
}
