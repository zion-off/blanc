package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestInspectorNotes_ClickingTheNotesEditsThemInPlaceAndEnterAddsALine(t *testing.T) {
	be := threeLists()
	be.items[0].Notes = "first"
	h := newHarness(t, be, nil)
	h.keys("z")
	h.clickField(hitInspectorNotes)
	if !h.editorOpen() || h.m.ov.modals.open() {
		t.Fatal("the notes must open an inline editor")
	}
	h.keys("enter")
	h.typeText("second")
	h.keys("ctrl+s")
	if got := be.items[0].Notes; got != "first\nsecond" {
		t.Fatalf("notes = %q", got)
	}
	if h.editorOpen() {
		t.Fatal("ctrl+s must close the editor")
	}
	h.requireText("second")
}

func TestInspectorNotes_NKeyStartsTheEditAndEmptyNotesAreClickable(t *testing.T) {
	h := maximized(t)
	h.keys("N")
	if !h.editorOpen() || h.m.ov.modals.open() {
		t.Fatal("N must open the inline notes editor")
	}
	h.keys("esc")
	h.clickField(hitInspectorNotes)
	if !h.editorOpen() {
		t.Fatal("the empty-notes line must be clickable")
	}
}

func TestInspectorNotes_EscapeCancelsWithoutAConfirmation(t *testing.T) {
	be := threeLists()
	be.items[0].Notes = "keep"
	h := newHarness(t, be, nil)
	h.keys("z", "N")
	h.typeText(" changed")
	h.keys("esc")
	if h.editorOpen() || h.m.ov.modals.open() || h.writes() != 0 || be.items[0].Notes != "keep" {
		t.Fatalf("open=%v modal=%v writes=%d notes=%q", h.editorOpen(), h.m.ov.modals.open(), h.writes(), be.items[0].Notes)
	}
}

func TestInspectorNotes_ClickingElsewhereSavesAndUnchangedNotesAreNotWritten(t *testing.T) {
	be := threeLists()
	be.items[0].Notes = "keep"
	h := newHarness(t, be, nil)
	h.keys("z", "N")
	row := h.regionOf(hitRow, forItem(2))
	h.click(row.x+3, row.y)
	if h.editorOpen() || h.writes() != 0 {
		t.Fatalf("open=%v writes=%d", h.editorOpen(), h.writes())
	}
	h.keys("N")
	h.typeText("!")
	h.click(row.x+3, row.y)
	if got := be.items[0].Notes; got != "keep!" {
		t.Fatalf("notes = %q", got)
	}
}

func TestInspectorNotes_WrapToTheInspectorWidthAndStayInsideTheTerminal(t *testing.T) {
	width := inspectorMin + 2*gridMarginX
	h := newHarnessWith(t, threeLists(), harnessOpts{width: width, height: 24})
	h.keys("z", "N")
	h.typeText(strings.Repeat("word ", 30))
	h.requireFits()
	if h.contains(strings.Repeat("word ", 30)) {
		t.Fatalf("the notes were not wrapped:\n%s", h.screen())
	}
}

func TestInspectorNotes_TheInspectorScrollsToKeepTheCursorVisible(t *testing.T) {
	h := newHarnessWith(t, threeLists(), harnessOpts{width: 120, height: 16})
	h.keys("z", "N")
	for i := range 30 {
		h.typeText("line" + itoa(i))
		h.keys("enter")
	}
	h.typeText("the end")
	h.requireText("the end")
	h.requireFits()
	if h.contains("line0\n") || h.contains("No notes") {
		t.Fatalf("the top of the inspector should have scrolled away:\n%s", h.screen())
	}
	h.keys("ctrl+s")
	if got := h.be.items[0].Notes; !strings.HasSuffix(got, "line29\nthe end") {
		t.Fatalf("notes = %q", got)
	}
}

func TestInspectorNotes_ErrorIsShownAndTheTextKept(t *testing.T) {
	h := maximized(t)
	h.keys("N")
	h.send(tea.PasteMsg{Content: strings.Repeat("x", 10001)})
	h.keys("ctrl+s")
	h.requireText("notes must be at most")
	if !h.editorOpen() {
		t.Fatal("a rejected save must keep the editor open")
	}
}
