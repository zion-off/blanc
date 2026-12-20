package tui

import (
	"reflect"
	"testing"

	tea "charm.land/bubbletea/v2"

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
