package tui

import (
	tea "charm.land/bubbletea/v2"
	"strings"
	"testing"
)

func (h *harness) writes() int {
	n := 0
	for _, call := range h.be.calls {
		if strings.HasPrefix(call, "update-item") {
			n++
		}
	}
	return n
}

func (h *harness) clickField(kind hitKind) {
	h.t.Helper()
	h.clickRegion(kind, nil)
}

func (h *harness) editorOpen() bool { return h.m.ov.editor.active() }

func TestInspectorEdit_ClickingTheAssigneeEditsItInPlace(t *testing.T) {
	h := maximized(t)
	h.clickField(hitInspectorAssignee)
	if !h.editorOpen() || h.m.ov.modals.open() {
		t.Fatal("the assignee must open an inline editor, not a dialog")
	}
	h.typeText("sam")
	h.keys("enter")
	if got := h.be.items[0].Assignee; got != "sam" {
		t.Fatalf("assignee = %q", got)
	}
	if h.editorOpen() {
		t.Fatal("a saved edit must close the editor")
	}
	h.requireText("@sam")
}

func TestInspectorEdit_ClickingTheTitleEditsItAndEnterSaves(t *testing.T) {
	h := maximized(t)
	h.clickField(hitInspectorTitle)
	h.typeText("!")
	h.keys("enter")
	if got := h.be.items[0].Title; got != "w1!" {
		t.Fatalf("title = %q", got)
	}
}

func TestInspectorEdit_ExistingKeysStartTheSameEdit(t *testing.T) {
	for key, field := range map[string]string{"e": "w1", "A": "ASSIGNEE", "enter": "w1"} {
		h := maximized(t)
		h.keys(key)
		if !h.editorOpen() || h.m.ov.modals.open() {
			t.Fatalf("%s must open the inline editor", key)
		}
		h.requireText(field)
	}
}

func TestInspectorEdit_EscapeCancelsWithoutWriting(t *testing.T) {
	h := maximized(t)
	h.keys("e")
	h.typeText("zzz")
	h.keys("esc")
	if h.editorOpen() || h.writes() != 0 || h.be.items[0].Title != "w1" {
		t.Fatalf("open=%v writes=%d title=%q", h.editorOpen(), h.writes(), h.be.items[0].Title)
	}
	h.requireText("w1")
}

func TestInspectorEdit_ClickingElsewhereSavesAndAnUnchangedValueIsNotWritten(t *testing.T) {
	h := maximized(t)
	h.clickField(hitInspectorAssignee)
	h.typeText("sam")
	row := h.regionOf(hitRow, forItem(2))
	h.click(row.x+3, row.y)
	if got := h.be.items[0].Assignee; got != "sam" {
		t.Fatalf("click-away must save, assignee = %q", got)
	}
	if h.editorOpen() {
		t.Fatal("click-away must close the editor")
	}
	before := h.writes()
	h.clickField(hitInspectorAssignee)
	h.click(row.x+3, row.y)
	if h.editorOpen() || h.writes() != before {
		t.Fatalf("an unchanged value must not be written: open=%v writes=%d->%d", h.editorOpen(), before, h.writes())
	}
}

func TestInspectorEdit_ClickingInsideTheEditorKeepsItOpen(t *testing.T) {
	h := maximized(t)
	h.clickField(hitInspectorAssignee)
	h.typeText("sam")
	h.clickField(hitInspectorEditor)
	if !h.editorOpen() || h.writes() != 0 {
		t.Fatalf("open=%v writes=%d", h.editorOpen(), h.writes())
	}
}

func TestInspectorEdit_ValidationErrorShowsUnderTheRowAndKeepsTheText(t *testing.T) {
	h := maximized(t)
	h.keys("e")
	for range 2 {
		h.keys("backspace")
	}
	h.keys("enter")
	if !h.editorOpen() {
		t.Fatal("a rejected save must keep the editor open")
	}
	h.requireText("title must not be empty")
	if h.be.items[0].Title != "w1" {
		t.Fatalf("title = %q", h.be.items[0].Title)
	}
	h.typeText("new")
	h.keys("enter")
	if h.be.items[0].Title != "new" || h.editorOpen() {
		t.Fatalf("title = %q, open=%v", h.be.items[0].Title, h.editorOpen())
	}
}

func TestInspectorEdit_ErrorsAreShownUnderTheRowInsteadOfAToast(t *testing.T) {
	h := maximized(t)
	h.keys("A")
	h.typeText(strings.Repeat("x", 101))
	h.keys("enter")
	row := h.rowOf("assignee must be at")
	if row <= h.rowOf("ASSIGNEE") {
		t.Fatalf("the error must sit under the assignee row:\n%s", h.screen())
	}
	if toast, _ := h.m.toast.current(); toast != "" {
		t.Fatalf("a toast %q duplicates the inline error", toast)
	}
}

func TestInspectorEdit_DialogsStayWhenTheInspectorIsHidden(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	for _, key := range []string{"e", "A", "N"} {
		h.keys(key)
		if !h.m.ov.modals.open() || h.editorOpen() {
			t.Fatalf("%s must open a dialog on the card grid", key)
		}
		h.keys("esc")
		h.m.ov.modals.stack = nil
	}
	narrow := newHarnessWith(t, threeLists(), harnessOpts{width: 70, height: 24})
	narrow.keys("z", "A")
	if !narrow.m.ov.modals.open() || narrow.editorOpen() {
		t.Fatal("a narrow terminal has no inspector, so A must open the dialog")
	}
}

func TestInspectorEdit_NoLineIsWiderThanANarrowTerminalWhileEditing(t *testing.T) {
	width := inspectorMin + 2*gridMarginX
	h := newHarnessWith(t, threeLists(), harnessOpts{width: width, height: 24})
	h.keys("z", "A")
	h.typeText(strings.Repeat("long-assignee-", 8))
	h.requireFits()
	h.keys("enter")
	h.requireFits()
	h.keys("e")
	h.typeText(strings.Repeat("long title ", 12))
	h.requireFits()
}

func TestInspectorEdit_AnEditorThatLosesItsInspectorIsDropped(t *testing.T) {
	h := maximized(t)
	h.keys("A")
	h.send(tea.WindowSizeMsg{Width: 70, Height: 24})
	if h.editorOpen() {
		t.Fatal("the editor must close when the inspector disappears")
	}
	h.keys("A")
	if !h.m.ov.modals.open() {
		t.Fatal("keys must reach the normal handlers again once the editor is dropped")
	}
}

func TestInspectorEdit_AnEditorWithoutAnErrorTakesNoExtraRow(t *testing.T) {
	h := maximized(t)
	h.keys("A")
	if got := h.rowOf("UPDATED") - h.rowOf("ASSIGNEE"); got != 1 {
		t.Fatalf("UPDATED is %d rows below ASSIGNEE while editing, want 1:\n%s", got, h.screen())
	}
}
