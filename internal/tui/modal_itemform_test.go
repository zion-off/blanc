package tui

import (
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

type formResult struct {
	draft  domain.ItemDraft
	called bool
}

func itemForm(suggestions []app.Suggestion) (*itemFormModal, *formResult) {
	got := &formResult{}
	m := newItemFormModal(newTheme(themeDark, nil, cornersSquare), "New item", domain.BuiltinStatuses(), func(_ *saveState, d domain.ItemDraft) tea.Cmd {
		got.draft, got.called = d, true
		return nil
	}, discardLog())
	m.menu.update(app.SuggestionUpdate{All: suggestions})
	return m, got
}

func pressForm(m *itemFormModal, keys ...string) (done bool) {
	for _, k := range keys {
		_, done = m.update(keyMsg(k))
	}
	return done
}

func typeForm(m *itemFormModal, text string) {
	for _, r := range text {
		m.update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

func arrow(m *itemFormModal, code rune) { m.update(tea.KeyPressMsg{Code: code}) }

func formClick(m *itemFormModal, x, y int) (done bool) {
	m.update(modalMouse{x: x, y: y, kind: mouseMotion})
	_, done = m.update(modalMouse{x: x, y: y, kind: mousePress})
	return done
}

func statusAfter(m *itemFormModal, delta int) string {
	n := len(m.statuses)
	return m.statuses[(defaultStatusIndex(m.statuses)+delta+n)%n].Key
}

func TestItemForm_EnterInTheTitleAddsWithTheDefaults(t *testing.T) {
	m, got := itemForm(nil)
	typeForm(m, "  Write report ")
	if done := pressForm(m, "enter"); !done {
		t.Fatal("enter in the title did not close the dialog")
	}
	want := domain.ItemDraft{Title: "Write report", Status: domain.StatusTodo}
	if !reflect.DeepEqual(got.draft, want) {
		t.Fatalf("draft = %+v, want %+v", got.draft, want)
	}
}

func TestItemForm_AnEmptyTitleIsRefusedAndTakesTheFocusBack(t *testing.T) {
	m, got := itemForm(nil)
	pressForm(m, "tab", "tab", "tab")
	typeForm(m, "some notes")
	if done := pressForm(m, "ctrl+s"); done || got.called {
		t.Fatalf("a draft without a title was submitted (done %t, called %t)", done, got.called)
	}
	if m.focus != formTitle {
		t.Errorf("focus = %d, want the title", m.focus)
	}
	if m.save.failure() == "" {
		t.Error("no refusal is shown")
	}
	if m.notes.Value() != "some notes" {
		t.Errorf("notes = %q, the refusal must keep what was typed", m.notes.Value())
	}
}

func TestItemForm_TabAndShiftTabWalkTheFieldsAndWrap(t *testing.T) {
	m, _ := itemForm(nil)
	want := []itemFormField{formAssignee, formStatus, formNotes, formTitle}
	for _, f := range want {
		pressForm(m, "tab")
		if m.focus != f {
			t.Fatalf("tab moved the focus to %d, want %d", m.focus, f)
		}
	}
	pressForm(m, "shift+tab")
	if m.focus != formNotes {
		t.Fatalf("shift+tab from the title moved the focus to %d, want the notes", m.focus)
	}
}

func TestItemForm_TypedAssigneeIsSubmittedWithEnter(t *testing.T) {
	m, got := itemForm(testSuggestions)
	typeForm(m, "Fix")
	pressForm(m, "tab")
	typeForm(m, " sam ")
	if done := pressForm(m, "enter"); !done || got.draft.Assignee != "sam" || got.draft.Title != "Fix" {
		t.Fatalf("draft = %+v (done %t), want title Fix assigned to sam", got.draft, done)
	}
}

func TestItemForm_PickingASuggestionFillsTheAssigneeAndMovesOn(t *testing.T) {
	for _, pick := range []string{"enter", "tab"} {
		t.Run(pick, func(t *testing.T) {
			m, got := itemForm(testSuggestions)
			pressForm(m, "tab", "down")
			if done := pressForm(m, pick); done || got.called {
				t.Fatalf("%s submitted the draft instead of filling the assignee", pick)
			}
			if v := m.assignee.Value(); v != testSuggestions[0].Assignee {
				t.Errorf("assignee = %q, want %q", v, testSuggestions[0].Assignee)
			}
			if m.focus != formStatus {
				t.Errorf("focus = %d, want the status", m.focus)
			}
		})
	}
}

func TestItemForm_TabWithoutAHighlightedSuggestionKeepsTheTypedText(t *testing.T) {
	m, _ := itemForm(testSuggestions)
	pressForm(m, "tab")
	typeForm(m, "al")
	pressForm(m, "tab")
	if v := m.assignee.Value(); v != "al" {
		t.Fatalf("assignee = %q, want the typed text", v)
	}
}

func TestItemForm_TheMenuPushesTheFieldsAndButtonsDownAndTheDialogGrows(t *testing.T) {
	m, _ := itemForm(testSuggestions)
	closed, closedHeight := m.layout(), lineCount(m.view())
	pressForm(m, "tab")
	open, openHeight := m.layout(), lineCount(m.view())
	if closed.menuRows != 0 || open.menuRows == 0 {
		t.Fatalf("menu rows = %d closed, %d open", closed.menuRows, open.menuRows)
	}
	if open.status != closed.status+open.menuRows || open.notesFirst != closed.notesFirst+open.menuRows || open.buttons != closed.buttons+open.menuRows {
		t.Errorf("status %d, notes %d, buttons %d with the menu open; want each %d rows below %d, %d, %d", open.status, open.notesFirst, open.buttons, open.menuRows, closed.status, closed.notesFirst, closed.buttons)
	}
	if openHeight != closedHeight+open.menuRows {
		t.Errorf("height = %d with the menu open, want %d", openHeight, closedHeight+open.menuRows)
	}
}

func TestItemForm_TheLayoutMatchesTheRowsTheViewDraws(t *testing.T) {
	for _, focusAssignee := range []bool{false, true} {
		m, _ := itemForm(testSuggestions)
		if focusAssignee {
			pressForm(m, "tab")
		}
		lay := m.layout()
		rows := splitLines(ansi.Strip(m.view()))
		for label, top := range map[string]int{"Title": lay.titleTop, "Assignee": lay.assigneeTop, "Status": lay.status - inputFieldPadRows, "Notes": lay.notesFirst - inputFieldPadRows} {
			if got := rows[top+inputFieldPadRows+boxInsetY]; !strings.Contains(got, label) {
				t.Errorf("assignee focused %t: row %d is %q, want the %s field", focusAssignee, top+inputFieldPadRows, got, label)
			}
		}
		if got := rows[lay.buttons+boxInsetY]; !strings.Contains(got, "Cancel") {
			t.Errorf("assignee focused %t: buttons expected on row %d, got %q", focusAssignee, lay.buttons, got)
		}
	}
}

func TestItemForm_ClicksFollowTheFieldsTheMenuPushedDown(t *testing.T) {
	m, _ := itemForm(testSuggestions)
	formClick(m, itemFormLabelWidth+5, m.layout().assigneeTop+inputFieldPadRows)
	formClick(m, itemFormLabelWidth+5, m.layout().notesFirst)
	if m.focus != formNotes {
		t.Fatalf("a click on the pushed-down notes focused %d", m.focus)
	}
}

func TestItemForm_EveryFieldIsPaddedAboveAndBelow(t *testing.T) {
	m, _ := itemForm(nil)
	rows := splitLines(ansi.Strip(m.view()))
	lay := m.layout()
	for _, top := range []int{lay.titleTop, lay.assigneeTop, lay.statusTop, lay.notesTop} {
		if !strings.Contains(rows[top+boxInsetY], lowerHalfBlock) {
			t.Errorf("row %d does not open a field with a lower half block: %q", top, rows[top+boxInsetY])
		}
	}
}

func TestItemForm_ArrowsChangeTheStatusAndWrap(t *testing.T) {
	m, got := itemForm(nil)
	typeForm(m, "x")
	pressForm(m, "tab", "tab")
	arrow(m, tea.KeyRight)
	pressForm(m, "space")
	arrow(m, tea.KeyLeft)
	arrow(m, tea.KeyLeft)
	arrow(m, tea.KeyLeft)
	pressForm(m, "enter")
	if want := statusAfter(m, -1); got.draft.Status != want {
		t.Fatalf("status = %q, want %q", got.draft.Status, want)
	}
}

func TestItemForm_EnterInTheNotesAddsALineAndCtrlSSaves(t *testing.T) {
	m, got := itemForm(nil)
	typeForm(m, "x")
	pressForm(m, "tab", "tab", "tab")
	typeForm(m, "a")
	if done := pressForm(m, "enter"); done || got.called {
		t.Fatal("enter in the notes submitted the draft")
	}
	typeForm(m, "b")
	if done := pressForm(m, "ctrl+s"); !done || got.draft.Notes != "a\nb" {
		t.Fatalf("notes = %q (done %t), want two lines", got.draft.Notes, done)
	}
}

func TestItemForm_EscClosesWithoutSubmitting(t *testing.T) {
	m, got := itemForm(nil)
	typeForm(m, "x")
	if done := pressForm(m, "esc"); !done || got.called {
		t.Fatalf("esc: done %t, called %t", done, got.called)
	}
}

func TestItemForm_ClickingAFieldFocusesIt(t *testing.T) {
	m, _ := itemForm(testSuggestions)
	rows := map[itemFormField]int{formAssignee: m.layout().assigneeTop + inputFieldPadRows, formTitle: m.layout().titleTop + inputFieldPadRows}
	for _, f := range []itemFormField{formAssignee, formTitle} {
		formClick(m, itemFormLabelWidth+5, rows[f])
		if m.focus != f {
			t.Fatalf("click on row %d focused %d, want %d", rows[f], m.focus, f)
		}
	}
	formClick(m, itemFormLabelWidth+5, m.layout().notesFirst+1)
	if m.focus != formNotes {
		t.Fatalf("click in the notes focused %d", m.focus)
	}
}

func TestItemForm_ClickingTheStatusArrowsCyclesIt(t *testing.T) {
	m, got := itemForm(nil)
	typeForm(m, "x")
	status := m.layout().status
	formClick(m, itemFormLabelWidth+inputFieldPad+6, status)
	formClick(m, itemFormLabelWidth+inputFieldPad+6, status)
	formClick(m, itemFormLabelWidth+inputFieldPad, status)
	if m.focus != formStatus {
		t.Fatalf("focus = %d, want the status", m.focus)
	}
	pressForm(m, "enter")
	if want := statusAfter(m, 1); got.draft.Status != want {
		t.Fatalf("status = %q, want %q", got.draft.Status, want)
	}
}

func TestItemForm_ClickingASuggestionFillsTheAssignee(t *testing.T) {
	m, got := itemForm(testSuggestions)
	formClick(m, itemFormLabelWidth+5, m.layout().assigneeTop+inputFieldPadRows)
	if done := formClick(m, itemFormLabelWidth+5, m.layout().menuTop+3); done || got.called {
		t.Fatal("clicking a suggestion submitted the draft")
	}
	if v := m.assignee.Value(); v != testSuggestions[3].Assignee {
		t.Fatalf("assignee = %q, want %q", v, testSuggestions[3].Assignee)
	}
	if m.focus != formStatus {
		t.Errorf("focus = %d, want the status", m.focus)
	}
}

func TestItemForm_TheButtonsAddAndCancel(t *testing.T) {
	m, got := itemForm(nil)
	typeForm(m, "x")
	m.view()
	buttons := m.layout().buttons
	if done := formClick(m, m.bar.centerOf(1), buttons); !done || got.called {
		t.Fatalf("Cancel: done %t, called %t", done, got.called)
	}
	if done := formClick(m, m.bar.centerOf(0), buttons); !done || got.draft.Title != "x" {
		t.Fatalf("Add: done %t, draft %+v", done, got.draft)
	}
}

func TestNewItem_IsCenteredOnTheTerminalAndAddsEveryField(t *testing.T) {
	be := threeLists()
	h := newHarnessWith(t, be, harnessOpts{width: 150, height: 30})
	h.keys("l", "l", "a")
	box := h.m.modalRect()
	if got, want := box.x, (150-box.w)/2; got != want {
		t.Errorf("dialog x = %d, want terminal-centered %d", got, want)
	}
	if got, want := box.y, (30-box.h)/2; got != want {
		t.Errorf("dialog y = %d, want terminal-centered %d", got, want)
	}
	h.typeText("Plan trip")
	h.keys("tab")
	h.typeText("sam")
	h.keys("tab", "space", "tab")
	h.typeText("Book flights")
	h.keys("ctrl+s")
	if h.m.ov.modals.open() {
		t.Fatalf("the dialog stayed open:\n%s", h.screen())
	}
	var got domain.Item
	for _, it := range be.items {
		if it.Title == "Plan trip" {
			got = it
		}
	}
	want := be.statuses[defaultStatusIndex(be.statuses)+1].Key
	if got.Assignee != "sam" || got.Status != want || got.Notes != "Book flights" || got.ListID != h.m.ws.focus.list() {
		t.Fatalf("item = %+v, want assignee sam, status %q, notes %q in list %d", got, want, "Book flights", h.m.ws.focus)
	}
}

func TestItemForm_EmptyNotesPaintEveryRowOnTheFieldBackground(t *testing.T) {
	m, _ := itemForm(nil)
	rows := m.notesView()
	blank := m.label(formNotes, false) + m.painter().fieldFill("")
	for i := 1; i < len(rows); i++ {
		if rows[i] != blank {
			t.Errorf("notes row %d = %q, want a row painted entirely on the field background %q", i, rows[i], blank)
		}
	}
}

func TestItemFormLayout_ZoneAtNamesTheFieldUnderARow(t *testing.T) {
	lay := layoutItemForm(3, itemFormNotesRows)
	cases := map[int]itemFormZone{
		lay.titleTop - 1:                        zoneNone,
		lay.titleTop:                            zoneTitle,
		lay.assigneeTop + itemFormFieldRows - 1: zoneAssignee,
		lay.menuTop:                             zoneMenu,
		lay.menuTop + lay.menuRows - 1:          zoneMenu,
		lay.statusTop:                           zoneStatus,
		lay.notesTop:                            zoneNotes,
		lay.notesTop + lay.notesRows + 2*inputFieldPadRows - 1: zoneNotes,
		lay.notesTop + lay.notesRows + 2*inputFieldPadRows:     zoneNone,
		lay.buttons:     zoneButtons,
		lay.buttons + 1: zoneNone,
	}
	for y, want := range cases {
		if got := lay.zoneAt(y); got != want {
			t.Errorf("zone at row %d = %d, want %d", y, got, want)
		}
	}
	if lay.onNotesText(lay.notesTop) || !lay.onNotesText(lay.notesFirst) {
		t.Error("the padding above the notes counts as text")
	}
}
