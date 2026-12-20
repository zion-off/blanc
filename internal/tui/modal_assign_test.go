package tui

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/zion-off/blanc/internal/app"
)

type submitted struct {
	value  string
	called bool
}

func assignDialog(current string, suggestions []app.Suggestion) (*assignModal, *submitted) {
	got := &submitted{}
	m := newAssignModal(newTheme(themeDark, nil, cornersSquare), "Assign item", current, func(_ *saveState, v string) tea.Cmd {
		got.value, got.called = v, true
		return nil
	}, discardLog())
	m.menu.update(app.SuggestionUpdate{All: suggestions})
	return m, got
}

func pressAll(m modal, keys ...string) (done bool) {
	for _, k := range keys {
		_, done = m.update(keyMsg(k))
	}
	return done
}

func TestAssignModal_EnterWithNothingSelectedAssignsTheTypedText(t *testing.T) {
	m, got := assignDialog("", testSuggestions)
	for _, r := range "al" {
		m.update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	if done := pressAll(m, "enter"); !done || got.value != "al" {
		t.Fatalf("enter assigned %q (done %t), want the typed text", got.value, done)
	}
}

func TestAssignModal_EnterOnAnEmptyFieldClears(t *testing.T) {
	m, got := assignDialog("sam", testSuggestions)
	pressAll(m, "backspace", "backspace", "backspace")
	if done := pressAll(m, "enter"); !done || !got.called || got.value != "" {
		t.Fatalf("enter on an empty field submitted %q (called %t, done %t), want a clear", got.value, got.called, done)
	}
}

func TestAssignModal_DownSelectsAndEnterAssignsTheSuggestion(t *testing.T) {
	for _, down := range []string{"down", "ctrl+n"} {
		t.Run(down, func(t *testing.T) {
			m, got := assignDialog("", testSuggestions)
			if m.menu.selected != noSelection {
				t.Fatalf("a suggestion is selected before moving: %d", m.menu.selected)
			}
			if done := pressAll(m, down, down, "enter"); !done || got.value != "ci:build" {
				t.Fatalf("assigned %q, want the second suggestion's assignee", got.value)
			}
		})
	}
}

func TestAssignModal_UpWrapsToTheLastAndBackToTheTypedText(t *testing.T) {
	m, got := assignDialog("", testSuggestions)
	pressAll(m, "up")
	if m.menu.selected != len(testSuggestions)-1 {
		t.Fatalf("up with nothing selected = %d, want the last suggestion", m.menu.selected)
	}
	pressAll(m, "ctrl+p", "ctrl+p", "ctrl+p", "up")
	if m.menu.selected != noSelection {
		t.Fatalf("up from the first suggestion = %d, want no selection", m.menu.selected)
	}
	pressAll(m, "a", "enter")
	if got.value != "a" {
		t.Fatalf("assigned %q, want the typed text", got.value)
	}
}

func TestAssignModal_TypingFiltersAndDropsTheSelection(t *testing.T) {
	m, _ := assignDialog("", testSuggestions)
	pressAll(m, "down")
	pressAll(m, "b")
	if m.menu.selected != noSelection {
		t.Fatalf("typing kept selection %d", m.menu.selected)
	}
	var names []string
	for _, s := range m.menu.matches {
		names = append(names, s.Assignee)
	}
	if strings.Join(names, ",") != "ci:build,claude:abc" {
		t.Fatalf("matches for b = %v, prefix matches first", names)
	}
	view := ansi.Strip(m.view())
	if strings.Contains(view, "sam") || !strings.Contains(view, "Build bot") {
		t.Fatalf("the menu does not show the filtered suggestions:\n%s", view)
	}
}

func TestAssignModal_TabCompletesTheFieldToTheHighlightedOrFirstSuggestion(t *testing.T) {
	m, got := assignDialog("", testSuggestions)
	pressAll(m, "s", "tab")
	if v := m.prompt.input.Value(); v != "sam" {
		t.Fatalf("tab completed to %q, want the first match", v)
	}
	if m.menu.selected != noSelection {
		t.Fatalf("completing kept selection %d", m.menu.selected)
	}
	pressAll(m, "backspace", "backspace", "backspace", "down", "down", "down", "tab")
	if v := m.prompt.input.Value(); v != "alex" {
		t.Fatalf("tab completed to %q, want the highlighted suggestion", v)
	}
	if done := pressAll(m, "enter"); !done || got.value != "alex" {
		t.Fatalf("enter after tab assigned %q", got.value)
	}
}

func TestAssignModal_EscCancels(t *testing.T) {
	m, got := assignDialog("", testSuggestions)
	if done := pressAll(m, "down", "esc"); !done || got.called {
		t.Fatalf("esc: done %t, submitted %t", done, got.called)
	}
}

func TestAssignModal_SaysWhenNothingMatches(t *testing.T) {
	m, _ := assignDialog("", testSuggestions)
	pressAll(m, "z", "z")
	if view := ansi.Strip(m.view()); !strings.Contains(view, "No matches") {
		t.Fatalf("no matches is not shown:\n%s", view)
	}
	if done := pressAll(m, "down", "tab", "enter"); !done || m.prompt.input.Value() != "zz" {
		t.Fatalf("with no matches the dialog acts as a plain input, value %q", m.prompt.input.Value())
	}
}

func TestAssignModal_HeightStaysPutWhileTyping(t *testing.T) {
	m, _ := assignDialog("", testSuggestions)
	before := lineCount(m.view())
	pressAll(m, "s", "a", "m")
	if after := lineCount(m.view()); after != before {
		t.Fatalf("height went from %d to %d while typing", before, after)
	}
}

func TestAssignModal_MenuShrinksToFitShortTerminals(t *testing.T) {
	many := make([]app.Suggestion, 20)
	for i := range many {
		many[i] = app.Suggestion{Assignee: "agent:" + itoa(i)}
	}
	for _, size := range [][2]int{{120, 40}, {minScreenWidth, 13}, {minScreenWidth, minScreenHeight}} {
		t.Run(itoa(size[0])+"x"+itoa(size[1]), func(t *testing.T) {
			m, _ := assignDialog("", many)
			m.resize(size[0], size[1])
			view := m.view()
			if h := lineCount(view); h > size[1] {
				t.Fatalf("dialog is %d rows tall in a %d row terminal", h, size[1])
			}
			if w := textWidthMax(view); w > size[0] {
				t.Fatalf("dialog is %d columns wide in a %d column terminal", w, size[0])
			}
			if m.menu.rows() > suggestMaxRows {
				t.Fatalf("menu has %d rows, the cap is %d", m.menu.rows(), suggestMaxRows)
			}
		})
	}
}

func TestAssignModal_SelectionScrollsTheMenu(t *testing.T) {
	many := make([]app.Suggestion, 20)
	for i := range many {
		many[i] = app.Suggestion{Assignee: "agent-" + itoa(i)}
	}
	m, got := assignDialog("", many)
	for range suggestMaxRows + 2 {
		pressAll(m, "down")
	}
	if !strings.Contains(ansi.Strip(m.view()), "agent-7") {
		t.Fatalf("the selected suggestion is not visible:\n%s", ansi.Strip(m.view()))
	}
	pressAll(m, "enter")
	if got.value != "agent-7" {
		t.Fatalf("assigned %q", got.value)
	}
}

func TestAssignModal_ShrinkingKeepsTheSelectionVisibleOrDropsIt(t *testing.T) {
	m, got := assignDialog("", testSuggestions)
	m.resize(120, 40)
	pressAll(m, "up")
	m.resize(120, assignBaseHeight+2)
	if !strings.Contains(ansi.Strip(m.view()), "sam") {
		t.Fatalf("the selected suggestion scrolled out of view:\n%s", ansi.Strip(m.view()))
	}
	m.resize(120, assignBaseHeight)
	if m.menu.selected != noSelection {
		t.Fatalf("selection %d survives a hidden menu", m.menu.selected)
	}
	pressAll(m, "x", "enter")
	if got.value != "x" {
		t.Fatalf("enter with the menu hidden assigned %q, want the typed text", got.value)
	}
}

func TestAssignModal_ClickingASuggestionAssignsIt(t *testing.T) {
	m, got := assignDialog("", testSuggestions)
	m.update(modalMouse{x: m.okX(), y: assignMenuFirstRow + 1, kind: mouseMotion})
	if m.menu.pointed() != 1 {
		t.Fatalf("hover = %d, want the second row", m.menu.pointed())
	}
	if _, done := m.update(modalMouse{x: m.okX(), y: assignMenuFirstRow + 1, kind: mousePress}); !done || got.value != "ci:build" {
		t.Fatalf("click assigned %q (done %t)", got.value, done)
	}
}

func TestAssignModal_OKButtonMovesBelowTheMenu(t *testing.T) {
	m, got := assignDialog("", testSuggestions)
	pressAll(m, "x")
	m.view()
	if _, done := m.update(modalMouse{x: m.okX(), y: m.buttonRow() - 1, kind: mousePress}); done {
		t.Fatal("the row above the buttons is not a button")
	}
	if _, done := m.update(modalMouse{x: m.okX(), y: m.buttonRow(), kind: mousePress}); !done || got.value != "x" {
		t.Fatalf("clicking OK assigned %q (done %t)", got.value, done)
	}
}

func (m *assignModal) okX() int {
	m.view()
	return m.prompt.bar.centerOf(0)
}

func plainAssignView(th *theme, current string, termW, termH int) string {
	plain := newInputModal(th, inputSpec{title: "Assign item", initial: current, allowEmpty: true}, func(*saveState, string) tea.Cmd { return nil })
	plain.resize(termW, termH)
	body := append(plain.field(false), "", plain.bar.render(plain.width))
	return modalBox(th, plain.spec.title, body, plain.width)
}

func TestAssignModal_WithoutSuggestionsIsJustTheFieldAndButtons(t *testing.T) {
	th := newTheme(themeDark, nil, cornersSquare)
	for _, size := range [][2]int{{120, 40}, {minScreenWidth, minScreenHeight}} {
		m, _ := assignDialog("sam", nil)
		m.resize(size[0], size[1])
		want := plainAssignView(th, "sam", size[0], size[1])
		if m.view() != want {
			t.Fatalf("%dx%d: the dialog differs from the field and buttons alone:\n%s\n%s", size[0], size[1], ansi.Strip(m.view()), ansi.Strip(want))
		}
		if m.buttonRow() != assignMenuFirstRow+1 {
			t.Fatalf("button row %d", m.buttonRow())
		}
		pressAll(m, "down", "up", "tab", "ctrl+n")
		if v := m.prompt.input.Value(); v != "sam" {
			t.Fatalf("menu keys changed the field to %q", v)
		}
	}
}

func TestAssignModal_HasNoHintLine(t *testing.T) {
	for _, suggestions := range [][]app.Suggestion{nil, testSuggestions} {
		m, _ := assignDialog("", suggestions)
		m.resize(120, 40)
		if view := ansi.Strip(m.view()); strings.Contains(view, "empty to clear") {
			t.Fatalf("the dialog still carries the hint line:\n%s", view)
		}
	}
}

func TestAssignModal_TheMenuIsAttachedToTheField(t *testing.T) {
	with, _ := assignDialog("", testSuggestions)
	with.resize(120, 40)
	without, _ := assignDialog("", nil)
	without.resize(120, 40)
	if !strings.Contains(ansi.Strip(without.view()), upperHalfBlock) {
		t.Fatal("a lone field must close with its half-block edge")
	}
	if strings.Contains(ansi.Strip(with.view()), upperHalfBlock) {
		t.Fatalf("with a menu the field must run straight into it:\n%s", ansi.Strip(with.view()))
	}
}

func TestAssignModal_AClickAfterTheRowsMovedPointsInsteadOfPicking(t *testing.T) {
	m, got := assignDialog("", []app.Suggestion{{Assignee: "alex"}, {Assignee: "sam"}})
	row := assignMenuFirstRow + 1
	m.update(modalMouse{x: m.okX(), y: row, kind: mouseMotion})
	m.menu.update(app.SuggestionUpdate{All: []app.Suggestion{{Assignee: "claude:abc"}, {Assignee: "ci:build"}, {Assignee: "alex"}, {Assignee: "sam"}}})
	if _, done := m.update(modalMouse{x: m.okX(), y: row, kind: mousePress}); done || got.called {
		t.Fatalf("a click on a row that changed under the pointer assigned %q", got.value)
	}
	if m.menu.pointed() != 1 {
		t.Fatalf("hover = %d, want the row now under the pointer", m.menu.pointed())
	}
	if _, done := m.update(modalMouse{x: m.okX(), y: row, kind: mousePress}); !done || got.value != "ci:build" {
		t.Fatalf("the next click assigned %q (done %t), want what is now under the pointer", got.value, done)
	}
}

func debugLogCapture() (*slog.Logger, *bytes.Buffer) {
	var buf bytes.Buffer
	return slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})), &buf
}

func TestAssignModal_AClickThatOnlyPointsIsLogged(t *testing.T) {
	m, _ := assignDialog("", []app.Suggestion{{Assignee: "alex"}, {Assignee: "sam"}})
	log, out := debugLogCapture()
	m.log = log
	m.update(modalMouse{x: m.okX(), y: assignMenuFirstRow, kind: mouseMotion})
	m.menu.update(app.SuggestionUpdate{All: []app.Suggestion{{Assignee: "claude:abc"}, {Assignee: "alex"}, {Assignee: "sam"}}})
	m.update(modalMouse{x: m.okX(), y: assignMenuFirstRow, kind: mousePress})
	if want := `msg="suggestion click only pointed; the menu changed under the pointer" row=0 assignee=claude:abc pointed=alex`; !strings.Contains(out.String(), want) {
		t.Fatalf("log = %q, want %q", out.String(), want)
	}
}

func TestAssignModal_APressWithNoMoveSinceTheRowsArrivedOnlyPoints(t *testing.T) {
	m, got := assignDialog("", testSuggestions)
	row := assignMenuFirstRow + 1
	if _, done := m.update(modalMouse{x: m.okX(), y: row, kind: mousePress}); done || got.called {
		t.Fatalf("a press with no move since the rows arrived assigned %q", got.value)
	}
	if m.menu.pointed() != 1 {
		t.Fatalf("hover = %d, want the row under the pointer", m.menu.pointed())
	}
	if _, done := m.update(modalMouse{x: m.okX(), y: row, kind: mousePress}); !done || got.value != "ci:build" {
		t.Fatalf("the next press assigned %q (done %t)", got.value, done)
	}
}

func TestAssignModal_AButtonThatStayedPutIsPressedAfterTheListChanges(t *testing.T) {
	m, got := assignDialog("", manySuggestions(10))
	pressAll(m, "x")
	m.view()
	m.update(modalMouse{x: m.okX(), y: m.buttonRow(), kind: mouseMotion})
	m.menu.update(app.SuggestionUpdate{All: manySuggestions(12)})
	if _, done := m.update(modalMouse{x: m.okX(), y: m.buttonRow(), kind: mousePress}); !done || got.value != "x" {
		t.Fatalf("OK, which did not move, assigned %q (done %t), want the typed text", got.value, done)
	}
}

func TestAssignModal_AButtonPressedWithNoMoveSinceTheDialogOpenedIsPressed(t *testing.T) {
	m, got := assignDialog("", nil)
	pressAll(m, "x")
	m.view()
	if _, done := m.update(modalMouse{x: m.okX(), y: m.buttonRow(), kind: mousePress}); !done || got.value != "x" {
		t.Fatalf("OK pressed with no pointer move since the dialog opened assigned %q (done %t), want the typed text", got.value, done)
	}
}

func TestAssignModal_ARowThatKeepsItsAssigneeIsPickedAtOnce(t *testing.T) {
	m, got := assignDialog("", []app.Suggestion{{Assignee: "alex"}, {Assignee: "sam"}})
	row := assignMenuFirstRow + 1
	m.update(modalMouse{x: m.okX(), y: row, kind: mouseMotion})
	m.menu.update(app.SuggestionUpdate{All: []app.Suggestion{{Assignee: "alex"}, {Assignee: "sam"}, {Assignee: "zoe"}}})
	if _, done := m.update(modalMouse{x: m.okX(), y: row, kind: mousePress}); !done || got.value != "sam" {
		t.Fatalf("a click on the assignee still under the pointer assigned %q (done %t)", got.value, done)
	}
}

func TestAssignModal_ASuggestionThatGrewUnderAStillPointerIsNotPicked(t *testing.T) {
	m, got := assignDialog("", []app.Suggestion{{Assignee: "alex"}, {Assignee: "sam"}})
	pointer := m.buttonRow()
	m.update(modalMouse{x: m.okX(), y: pointer, kind: mouseMotion})
	m.menu.update(app.SuggestionUpdate{All: []app.Suggestion{{Assignee: "claude:abc"}, {Assignee: "ci:build"}, {Assignee: "alex"}, {Assignee: "sam"}}})
	if _, done := m.update(modalMouse{x: m.okX(), y: pointer, kind: mousePress}); done || got.called {
		t.Fatalf("a click where the OK button was assigned %q, the suggestion that grew under the pointer", got.value)
	}
	if _, done := m.update(modalMouse{x: m.okX(), y: pointer, kind: mousePress}); !done || got.value != "sam" {
		t.Fatalf("the next click assigned %q (done %t), want the suggestion now under the pointer", got.value, done)
	}
}

func TestAssignModal_AButtonThatMovedUnderAStillPointerIsNotPressed(t *testing.T) {
	m, got := assignDialog("", []app.Suggestion{{Assignee: "alex"}})
	log, out := debugLogCapture()
	m.log = log
	m.update(modalMouse{x: m.okX(), y: assignMenuFirstRow, kind: mouseMotion})
	m.menu.update(app.SuggestionUpdate{All: []app.Suggestion{{Assignee: "alex"}, {Assignee: "sam"}}})
	pressAll(m, "x")
	m.view()
	if _, done := m.update(modalMouse{x: m.okX(), y: m.buttonRow(), kind: mousePress}); done || got.called {
		t.Fatal("a click on a button after the menu changed under a still pointer pressed it")
	}
	if want := `msg="dialog button press only pointed; the buttons may have moved under the pointer" dialog=assign`; !strings.Contains(out.String(), want) {
		t.Fatalf("log = %q, want %q", out.String(), want)
	}
	if _, done := m.update(modalMouse{x: m.okX(), y: m.buttonRow(), kind: mousePress}); !done || got.value != "x" {
		t.Fatalf("the next click assigned %q (done %t), want the typed text", got.value, done)
	}
}

func TestAssignModal_AClickWhereTheLoadingRowWasOnlyPoints(t *testing.T) {
	m, got := assignDialog("", manySuggestions(10))
	m.menu.update(app.SuggestionUpdate{All: manySuggestions(10), Loading: true})
	loadingRow := assignMenuFirstRow + m.menu.rows() - 1
	m.update(modalMouse{x: m.okX(), y: loadingRow, kind: mouseMotion})
	m.menu.update(app.SuggestionUpdate{All: manySuggestions(10)})
	if _, done := m.update(modalMouse{x: m.okX(), y: loadingRow, kind: mousePress}); done || got.called {
		t.Fatalf("a click where the loading row was assigned %q", got.value)
	}
	if _, done := m.update(modalMouse{x: m.okX(), y: loadingRow, kind: mousePress}); !done || got.value != "agent-5" {
		t.Fatalf("the next click assigned %q (done %t), want the suggestion now in that row", got.value, done)
	}
}

func TestAssignModal_TheLoadingRowAddsToTheHeightAndCannotBeClicked(t *testing.T) {
	m, got := assignDialog("", testSuggestions)
	before := lineCount(m.view())
	m.menu.update(app.SuggestionUpdate{All: testSuggestions, Loading: true})
	if after := lineCount(m.view()); after != before+1 {
		t.Fatalf("height with the loading row = %d, want %d", after, before+1)
	}
	if m.buttonRow() != assignMenuFirstRow+len(testSuggestions)+2 {
		t.Fatalf("button row = %d, want it below the loading row", m.buttonRow())
	}
	loadingRow := assignMenuFirstRow + len(testSuggestions)
	m.update(modalMouse{x: m.okX(), y: loadingRow, kind: mouseMotion})
	if m.menu.pointed() != noHover {
		t.Fatalf("hover = %d on the loading row", m.menu.pointed())
	}
	if _, done := m.update(modalMouse{x: m.okX(), y: loadingRow, kind: mousePress}); done || got.called {
		t.Fatalf("clicking the loading row assigned %q (done %t)", got.value, done)
	}
	pressAll(m, "x")
	if _, done := m.update(modalMouse{x: m.okX(), y: m.buttonRow(), kind: mousePress}); !done || got.value != "x" {
		t.Fatalf("clicking OK below the loading row assigned %q (done %t)", got.value, done)
	}
}
