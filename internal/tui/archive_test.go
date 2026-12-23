package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func archivedNames(h *harness) []string {
	var names []string
	for _, l := range h.m.ws.archived {
		names = append(names, l.Name)
	}
	return names
}

func (h *harness) clickArchivedModal(row int, button archivedButton) {
	h.t.Helper()
	box := h.m.modalRect()
	x := boxInsetX
	switch button {
	case buttonRestore:
		x += archivedWidth - 1 - textWidth(deleteLabel) - 1 - textWidth(restoreLabel) + 1
	case buttonDelete:
		x += archivedWidth - 2
	}
	h.click(box.x+x, box.y+boxInsetY+archivedFirstRow+row)
}

func (h *harness) showsArchivedRow(name string) bool {
	for _, line := range splitLines(h.screen()) {
		if strings.Contains(line, name) && strings.Contains(line, "Restore") {
			return true
		}
	}
	return false
}

func TestArchive_KeyHidesTheFocusedListAndCountsIt(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.requireText("Archived (0)")

	h.keys("l", "Z")

	if slices.Contains(listNames(h), "Home") || !slices.Equal(archivedNames(h), []string{"Home"}) {
		t.Fatalf("lists = %v, archived = %v", listNames(h), archivedNames(h))
	}
	if h.m.ws.isShown(2) || h.m.ws.cards[2] != nil {
		t.Errorf("an archived list must leave the view, shown = %v", h.m.ws.shown)
	}
	h.requireText("Archived (1)")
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

func (h *harness) hoverHeader(id int64) {
	h.t.Helper()
	r := h.regionOf(hitCardHeader, forList(cardOf(id)))
	h.hoverAt(r.x+r.w/2, r.y)
}

func TestHeader_TrafficLightsAreFollowedByTheListName(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.hoverHeader(1)

	archive := h.regionOf(hitCardArchive, forList(1))
	hide := h.regionOf(hitCardHide, forList(1))
	maximize := h.regionOf(hitCardMaximize, forList(1))
	if archive.y != hide.y || hide.y != maximize.y || archive.x+archive.w != hide.x || hide.x+hide.w != maximize.x {
		t.Fatalf("lights must be adjacent, red, yellow, green: %+v %+v %+v", archive, hide, maximize)
	}
	line := h.line(archive.y)
	card := line[:strings.Index(line, "1 Work")]
	if strings.Count(card, headerLightDot) != 3 {
		t.Errorf("header lacks the three lights: %q", line)
	}
	if strings.Contains(line, "done") || strings.Index(line, headerLightDot) > strings.Index(line, "1 Work") {
		t.Errorf("the list name follows the lights and the header has no done count: %q", line)
	}

	h.clickRegion(hitCardArchive, forList(1))
	if !slices.Equal(archivedNames(h), []string{"Work"}) {
		t.Fatalf("archived = %v", archivedNames(h))
	}
}

func TestHeader_LightThatSlidUnderAStillPointerTakesALaterClick(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.hoverHeader(1)
	r := h.regionOf(hitCardArchive, forList(1))
	h.hoverAt(r.x, r.y)
	h.click(r.x, r.y)
	h.clock = h.clock.Add(2 * time.Second)
	h.click(r.x, r.y)
	if !slices.Equal(archivedNames(h), []string{"Work", "Home"}) || !slices.Equal(h.m.ws.shown, []int64{3}) {
		t.Fatalf("a click on the red light of Home under a still pointer: archived = %v, shown = %v, maxed = %d", archivedNames(h), h.m.ws.shown, h.m.ws.maxed)
	}
}

func TestHeader_LightScrolledUnderAStillPointerTakesAClick(t *testing.T) {
	be := newFakeBackend()
	for _, n := range []string{"A", "B", "C", "D", "E", "F"} {
		be.seedList(n, n+"1")
	}
	h := newHarnessWith(t, be, harnessOpts{width: 100, height: 16})
	hdr := h.regionOf(hitCardHeader, forList(3))
	x, y := hdr.x+cardPadX, hdr.y-wheelStep
	h.hoverAt(x, y)
	h.wheel(x, y, true)
	h.click(x, y)
	if !slices.Equal(archivedNames(h), []string{"C"}) {
		t.Fatalf("a click on the red light of C after the grid scrolled it under the pointer: archived = %v, focus = %d", archivedNames(h), h.m.ws.focus)
	}
}

func TestHeader_ClickOnALightDoesNotStartAHeaderDoubleClick(t *testing.T) {
	h := newHarnessWith(t, threeLists(), harnessOpts{width: 150, height: 20})
	h.hoverHeader(2)
	r := h.regionOf(hitCardHide, forList(2))
	h.hoverAt(r.x, r.y)
	h.click(r.x, r.y)
	if got := h.m.hits.at(r.x, r.y); got.kind != hitCardHeader || got.card != 1 {
		t.Fatalf("after hiding Home the pointer is over %+v, want the header of Work", got)
	}
	h.click(r.x, r.y)
	if h.m.ws.maxed != 0 {
		t.Fatalf("a click on the header of Work after a click on a light at the same place maximized it, maxed = %d", h.m.ws.maxed)
	}
}

func TestArchive_ChipOpensTheModalAndRestoreBringsTheListBack(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.keys("Z")
	h.clickRegion(hitArchived, nil)
	h.requireText("Archived lists")
	h.requireText("Work")

	h.clickArchivedModal(0, buttonRestore)

	if len(archivedNames(h)) != 0 || !slices.Contains(listNames(h), "Work") {
		t.Fatalf("lists = %v, archived = %v", listNames(h), archivedNames(h))
	}
	if !h.m.ws.isShown(1) || h.m.ws.focus != 1 {
		t.Errorf("a restored list must be shown and focused, shown = %v focus = %d", h.m.ws.shown, h.m.ws.focus)
	}
	h.requireText("No archived lists.")
	h.requireText("Archived (0)")
}

func TestArchive_DeleteAsksForConfirmationFirst(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.keys("Z", "V")

	h.clickArchivedModal(0, buttonDelete)
	h.requireText("Delete list")
	if len(be.lists) != 3 {
		t.Fatalf("the list was deleted before confirming: %+v", be.lists)
	}
	h.keys("enter")

	if len(be.lists) != 2 || len(archivedNames(h)) != 0 {
		t.Fatalf("lists = %+v, archived = %v", be.lists, archivedNames(h))
	}
	h.requireText("No archived lists.")
}

func TestArchive_ModalKeysRestoreAndDeleteTheSelectedRow(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.keys("Z", "Z", "V")
	if got := archivedNames(h); len(got) != 2 {
		t.Fatalf("archived = %v", got)
	}

	h.keys("j", "enter")
	if len(archivedNames(h)) != 1 {
		t.Fatalf("enter must restore the selected list, archived = %v", archivedNames(h))
	}
	h.keys("d")
	h.requireText("Delete list")
	h.keys("esc")
	if len(archivedNames(h)) != 1 {
		t.Fatalf("a cancelled confirmation must keep the list, archived = %v", archivedNames(h))
	}
	h.keys("esc")
	if h.m.ov.modals.open() {
		t.Fatal("esc must close the archived lists modal")
	}
}

func TestArchive_ModalScrollsLongLists(t *testing.T) {
	be := newFakeBackend()
	for i := range 20 {
		be.seedList(fmt.Sprintf("Plan %02d", i+1), "item")
	}
	h := newHarnessWith(t, be, harnessOpts{width: 120, height: 36})
	for range 20 {
		h.keys("Z")
	}
	h.keys("V")
	h.requireText("Archived lists   20")
	if h.showsArchivedRow("Plan 20") {
		t.Fatal("the modal must show only a window of the archived lists")
	}
	for range 19 {
		h.keys("j")
	}
	if !h.showsArchivedRow("Plan 20") {
		t.Fatalf("moving to the last row must scroll it into view:\n%s", h.screen())
	}
	box := h.m.modalRect()
	h.wheel(box.x+boxInsetX+5, box.y+boxInsetY+archivedFirstRow, false)
	if !h.contains("Archived lists   20") {
		t.Fatalf("the modal title vanished while scrolling:\n%s", h.screen())
	}
}

func TestArchive_ModalFitsShortTerminals(t *testing.T) {
	be := manyLists(10)
	h := newHarnessWith(t, be, harnessOpts{width: 100, height: 16})
	for range 10 {
		h.keys("Z")
	}
	h.keys("V")
	if lines := splitLines(h.m.frame); len(lines) != 16 {
		t.Fatalf("frame has %d lines", len(lines))
	}
	box := h.m.modalRect()
	if box.y < 0 || box.y+box.h > 16 {
		t.Errorf("modal %+v leaves the 16-row terminal", box)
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

func TestHeader_DoubleClickOnALightActsOnOneList(t *testing.T) {
	for _, c := range []struct {
		name  string
		light hitKind
		want  func(h *harness) bool
	}{
		{"red", hitCardArchive, func(h *harness) bool {
			return slices.Equal(archivedNames(h), []string{"Work"}) && slices.Equal(h.m.ws.shown, []int64{2, 3})
		}},
		{"yellow", hitCardHide, func(h *harness) bool {
			return len(h.m.ws.archived) == 0 && slices.Equal(h.m.ws.shown, []int64{2, 3})
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t, threeLists(), nil)
			h.hoverHeader(1)
			r := h.regionOf(c.light, forList(1))
			h.hoverAt(r.x, r.y)
			h.click(r.x, r.y)
			h.click(r.x, r.y)
			if !c.want(h) || h.m.ws.maxed != 0 {
				t.Fatalf("two clicks on the %s light of Work: archived = %v, shown = %v, maxed = %d", c.name, archivedNames(h), h.m.ws.shown, h.m.ws.maxed)
			}
		})
	}
}

func (h *harness) archivedButton(name, label string) (x, y int, ok bool) {
	for i, line := range splitLines(h.screen()) {
		if strings.Contains(line, name) && strings.Contains(line, label) {
			return runeIndex(line, label) + len(label)/2, i, true
		}
	}
	return 0, 0, false
}

func TestArchive_ModalFitsNarrowTerminals(t *testing.T) {
	for _, size := range [][2]int{{40, 10}, {47, 12}, {48, 12}, {50, 12}, {59, 14}, {60, 14}} {
		width, height := size[0], size[1]
		t.Run(fmt.Sprintf("%dx%d", width, height), func(t *testing.T) {
			h := newHarnessWith(t, threeLists(), harnessOpts{width: width, height: height})
			h.keys("Z", "Z", "V")
			box := h.m.modalRect()
			if box.x < 0 || box.x+box.w > width || box.y < 0 || box.y+box.h > height {
				t.Fatalf("dialog %+v leaves the %dx%d terminal", box, width, height)
			}
			for _, name := range []string{"Work", "Home"} {
				for _, label := range []string{"Restore", "Delete"} {
					if _, _, ok := h.archivedButton(name, label); !ok {
						t.Fatalf("the %s row lacks its %s button:\n%s", name, label, h.screen())
					}
				}
			}
			x, y, _ := h.archivedButton("Work", "Delete")
			h.click(x, y)
			if !h.contains("Delete list") {
				t.Fatalf("Delete at (%d,%d) did not ask for confirmation:\n%s", x, y, h.screen())
			}
			h.keys("esc")
			x, y, _ = h.archivedButton("Work", "Restore")
			h.click(x, y)
			if !slices.Equal(archivedNames(h), []string{"Home"}) {
				t.Fatalf("Restore at (%d,%d) left archived = %v:\n%s", x, y, archivedNames(h), h.screen())
			}
		})
	}
}

func TestArchive_RestoredListReturnsToItsPlaceInTheGrid(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("Z")
	if !slices.Equal(h.m.ws.shown, []int64{2, 3}) {
		t.Fatalf("precondition: shown = %v", h.m.ws.shown)
	}
	h.keys("V", "enter")
	if !slices.Equal(h.m.ws.shown, []int64{1, 2, 3}) {
		t.Fatalf("a restored list must return to its list order, shown = %v", h.m.ws.shown)
	}
	if h.m.ws.number(1) != 1 {
		t.Errorf("the restored Work card is number %d, want 1", h.m.ws.number(1))
	}
	h.keys("esc")
	h.requireText("1 Work")
	h.requireText("2 Home")
}
