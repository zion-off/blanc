package tui

import (
	"fmt"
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

func longNotes(lines int) string {
	out := make([]string, lines)
	for i := range out {
		out[i] = fmt.Sprintf("line %d of the notes", i+1)
	}
	return strings.Join(out, "\n")
}

func (h *harness) noteRows() []string {
	h.t.Helper()
	var rows []string
	for _, line := range splitLines(h.screen()) {
		if strings.Contains(line, "of the notes") {
			rows = append(rows, line)
		}
	}
	return rows
}

func notesHarness(t *testing.T, notes string) (*harness, *fakeBackend) {
	t.Helper()
	be := threeLists()
	be.items[0].Notes = notes
	h := newHarnessWith(t, be, harnessOpts{width: 120, height: 40})
	h.keys("z", "N")
	return h, be
}

func TestInspectorNotes_TheEditorOfLongNotesGrowsIntoTheFreeSpaceAndTheFieldsAboveStay(t *testing.T) {
	h, _ := notesHarness(t, longNotes(60))
	rows := len(h.noteRows())
	if rows <= inspectorNotesRows {
		t.Fatalf("the editor shows %d lines, want it to grow past the reserved %d:\n%s", rows, inspectorNotesRows, h.screen())
	}
	for _, want := range []string{"STATUS", "ASSIGNEE", "line 60 of the notes"} {
		h.requireText(want)
	}
	longer, _ := notesHarness(t, longNotes(200))
	if got := len(longer.noteRows()); got != rows {
		t.Fatalf("200 lines show %d rows but 60 lines show %d; the growth must stop at the free space", got, rows)
	}
}

func TestInspectorNotes_TheBoxScrollsWithTheCursorAndShowsWhereItIs(t *testing.T) {
	h, _ := notesHarness(t, longNotes(60))
	hasThumb := func(row int) bool { return strings.Contains(h.noteRows()[row], scrollThumb) }
	last := len(h.noteRows()) - 1
	if !hasThumb(last) || hasThumb(0) {
		t.Fatalf("the cursor is at the end, so the marker must cover the last row only of the two ends:\n%s", h.screen())
	}
	for range 59 {
		h.keys("up")
	}
	h.requireText("line 1 of the notes")
	if !hasThumb(0) || hasThumb(last) {
		t.Fatalf("the cursor is at the start, so the marker must cover the first row only of the two ends:\n%s", h.screen())
	}
	if h.contains("line 60 of the notes") {
		t.Fatal("the end of the notes is still shown after moving to the start")
	}
}

func (h *harness) editorRows() int {
	h.t.Helper()
	n := 0
	for _, r := range h.m.hits.regions {
		if r.target.kind == hitInspectorEditor && !r.area.empty() {
			n++
		}
	}
	return n
}

func TestInspectorNotes_TheBoxReservesEightRowsAndGrowsBeyondThem(t *testing.T) {
	for name, notes := range map[string]string{"empty": "", "short": longNotes(3), "eight": longNotes(8)} {
		t.Run(name, func(t *testing.T) {
			h, _ := notesHarness(t, notes)
			if got := h.editorRows(); got != inspectorNotesRows {
				t.Fatalf("the editor box is %d rows, want the reserved %d", got, inspectorNotesRows)
			}
		})
	}
	h, _ := notesHarness(t, longNotes(12))
	if got := h.editorRows(); got != 12 {
		t.Fatalf("12 lines of notes show in a box of %d rows, want it to grow to 12", got)
	}
}

func TestInspectorNotes_TypingDoesNotMoveTheRowsBelowTheBox(t *testing.T) {
	h, _ := notesHarness(t, "one")
	meta := h.rowOf("META")
	for range 5 {
		h.keys("enter")
		h.typeText("more")
	}
	if got := h.rowOf("META"); got != meta {
		t.Fatalf("META moved from row %d to row %d while typing within the reserved rows", meta, got)
	}
}

func TestInspectorNotes_NotesInViewModeTakeOnlyTheirOwnRows(t *testing.T) {
	be := threeLists()
	be.items[0].Notes = longNotes(3)
	h := newHarnessWith(t, be, harnessOpts{width: 120, height: 40})
	h.keys("z")
	viewMeta := h.rowOf("META")
	h.keys("N")
	if editMeta := h.rowOf("META"); editMeta != viewMeta+inspectorNotesRows-3 {
		t.Fatalf("META at row %d in view mode and %d while editing; only the editor box may add rows", viewMeta, editMeta)
	}
}

func TestInspectorNotes_NotesThatFitTheBoxHaveNoScrollbar(t *testing.T) {
	h, _ := notesHarness(t, longNotes(3))
	for _, row := range h.noteRows() {
		if strings.Contains(row, scrollThumb) {
			t.Fatalf("a scrollbar is shown although the notes fit: %q", row)
		}
	}
}

func TestInspectorNotes_TheWheelOverTheEditorScrollsTheTextNotTheInspector(t *testing.T) {
	h, _ := notesHarness(t, longNotes(60))
	box := h.regionOf(hitInspectorEditor, nil)
	for range 4 {
		h.wheel(box.x+2, box.y, false)
	}
	if h.contains("line 60 of the notes") {
		t.Fatalf("the wheel did not move through the text:\n%s", h.screen())
	}
	h.requireText("STATUS")
	for range 4 {
		h.wheel(box.x+2, box.y, true)
	}
	h.requireText("line 60 of the notes")
}

func TestInspectorNotes_TheWheelLeavesTheCursorAndTypingBringsItBack(t *testing.T) {
	h, be := notesHarness(t, longNotes(60))
	box := h.regionOf(hitInspectorEditor, nil)
	for range 6 {
		h.wheel(box.x+2, box.y, false)
	}
	h.requireText("line 4")
	h.typeText("!")
	h.requireText("line 60 of the notes!")
	h.keys("ctrl+s")
	if got := be.items[0].Notes; got != longNotes(59)+"\nline 60 of the notes!" {
		t.Fatalf("the wheel changed the text: %q", got[len(got)-40:])
	}
}

func TestInspector_TheKeyHintIsPinnedToTheRowOfTheCardFooter(t *testing.T) {
	be := threeLists()
	be.items[0].Notes = longNotes(40)
	h := newHarnessWith(t, be, harnessOpts{width: 120, height: 40})
	h.keys("z")
	footer := h.rowOf("＋ Add item")
	lines := splitLines(h.screen())
	if !strings.Contains(lines[footer], "status · A assign") {
		t.Fatalf("the last line of the hint is not on the footer row %d: %q", footer, lines[footer])
	}
	if !strings.Contains(lines[footer-1], "Edit:") {
		t.Fatalf("the first line of the hint is not right above the footer row: %q", lines[footer-1])
	}
	for range 20 {
		h.wheel(h.regionOf(hitInspectorPane, nil).x+4, 12, true)
	}
	if lines = splitLines(h.screen()); !strings.Contains(lines[footer], "status · A assign") {
		t.Fatalf("the hint moved when the inspector scrolled: %q", lines[footer])
	}
}

func TestInspectorNotes_TheWheelOverNotesThatFitScrollsTheInspector(t *testing.T) {
	be := threeLists()
	be.items[0].Notes = longNotes(3)
	h := newHarnessWith(t, be, harnessOpts{width: 120, height: 16})
	h.keys("z", "N")
	before := h.screen()
	box := h.regionOf(hitInspectorEditor, nil)
	for range 4 {
		h.wheel(box.x+2, box.y, true)
	}
	if h.screen() == before {
		t.Fatalf("the wheel over notes that fit left the inspector where it was:\n%s", before)
	}
}
