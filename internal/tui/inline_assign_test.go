package tui

import (
	"errors"
	"strings"
	"testing"

	"github.com/zion-off/blanc/internal/app"
)

func inlineAssign(t *testing.T, suggestions []app.Suggestion) *harness {
	t.Helper()
	be := threeLists()
	be.assignees.offer(suggestions)
	h := newHarness(t, be, nil)
	h.keys("z", "A")
	if !h.editorOpen() || h.m.ov.modals.open() {
		t.Fatal("A in the maximized view must open the inline editor")
	}
	return h
}

func (h *harness) inlineMenu() *suggestionMenu { return h.m.ov.editor.s.menu }

func TestInlineAssign_ShowsPluginSuggestionsForTheItem(t *testing.T) {
	h := inlineAssign(t, testSuggestions)
	h.requireText("Write the")
	h.requireText("Build bot")
	if s := h.be.assignees.lastSubject(); s.Item == nil || s.Item.ID != h.be.items[0].ID {
		t.Fatalf("asked for %+v, want the selected item", s)
	}
	h.typeText("bu")
	if h.contains("Write the") || !h.contains("Build bot") {
		t.Fatalf("typing does not narrow the menu:\n%s", h.screen())
	}
}

func TestInlineAssign_WithoutSuggestionsDrawsNoMenu(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{{"failed", errors.New("store unavailable")}, {"empty", nil}} {
		t.Run(tc.name, func(t *testing.T) {
			be := threeLists()
			be.assignees.err = tc.err
			h := newHarness(t, be, nil)
			h.keys("z", "A")
			with := h.screen()
			h.m.ov.editor.s.menu = nil
			h.m.refresh()
			if without := h.screen(); with != without {
				t.Fatalf("the field differs from the field without a menu:\n%s\n%s", with, without)
			}
			h.keys("down", "tab")
			h.typeText("sam")
			h.keys("enter")
			if got := h.be.items[0].Assignee; got != "sam" {
				t.Fatalf("assignee = %q", got)
			}
		})
	}
}

func TestInlineAssign_EnterSavesTheTypedTextUntilTheUserMoves(t *testing.T) {
	h := inlineAssign(t, testSuggestions)
	h.typeText("a")
	if h.inlineMenu().selected != noSelection {
		t.Fatal("a suggestion is selected before moving")
	}
	h.keys("enter")
	if got := h.be.items[0].Assignee; got != "a" {
		t.Fatalf("assignee = %q, want the typed text", got)
	}
}

func TestInlineAssign_EmptyEnterClears(t *testing.T) {
	be := threeLists()
	be.items[0].Assignee = "sam"
	be.assignees.offer(testSuggestions)
	h := newHarness(t, be, nil)
	h.keys("z", "A", "backspace", "backspace", "backspace", "enter")
	if got := be.items[0].Assignee; got != "" {
		t.Fatalf("assignee = %q, want it cleared", got)
	}
}

func TestInlineAssign_MovingAndEnterSavesTheSuggestion(t *testing.T) {
	for _, keys := range [][]string{{"down", "down"}, {"ctrl+n", "ctrl+n"}, {"up", "ctrl+p", "ctrl+p"}} {
		t.Run(strings.Join(keys, "+"), func(t *testing.T) {
			h := inlineAssign(t, testSuggestions)
			h.keys(keys...)
			h.keys("enter")
			if got := h.be.items[0].Assignee; got != "ci:build" {
				t.Fatalf("assignee = %q, want ci:build", got)
			}
			if h.editorOpen() {
				t.Fatal("picking a suggestion must close the editor")
			}
		})
	}
}

func TestInlineAssign_TabCompletesAndEscCancels(t *testing.T) {
	h := inlineAssign(t, testSuggestions)
	h.typeText("s")
	h.keys("tab")
	if got := h.m.ov.editor.s.widget.value(); got != "sam" {
		t.Fatalf("tab completed to %q", got)
	}
	if h.writes() != 0 || !h.editorOpen() {
		t.Fatal("tab must not save")
	}
	h.keys("esc")
	if h.editorOpen() || h.writes() != 0 || h.be.items[0].Assignee != "" {
		t.Fatalf("esc: open %t, writes %d, assignee %q", h.editorOpen(), h.writes(), h.be.items[0].Assignee)
	}
}

func TestInlineAssign_ClickingASuggestionPicksItAndElsewhereSavesTheText(t *testing.T) {
	h := inlineAssign(t, testSuggestions)
	second := h.regionOf(hitInspectorSuggestion, func(t hitTarget) bool { return t.index == 1 })
	h.hoverAt(second.x+2, second.y)
	h.click(second.x+2, second.y)
	if got := h.be.items[0].Assignee; got != "ci:build" {
		t.Fatalf("clicking the second suggestion saved %q", got)
	}

	h = inlineAssign(t, testSuggestions)
	h.typeText("robin")
	row := h.regionOf(hitRow, forItem(2))
	h.click(row.x+3, row.y)
	if got := h.be.items[0].Assignee; got != "robin" {
		t.Fatalf("click-away saved %q, want the typed text", got)
	}
}

func TestInlineAssign_ClickingAnEmptyMenuRowSavesTheTypedText(t *testing.T) {
	for _, tc := range []struct {
		typed string
		row   int
	}{{"bu", 2}, {"zzz", 0}} {
		h := inlineAssign(t, testSuggestions)
		menu := h.regionOf(hitInspectorSuggestion, func(t hitTarget) bool { return t.index == 0 })
		h.typeText(tc.typed)
		h.click(menu.x+2, menu.y+tc.row)
		if h.editorOpen() {
			t.Fatalf("typed %q: a click on menu row %d that holds no suggestion left the field open", tc.typed, tc.row)
		}
		if got := h.be.items[0].Assignee; got != tc.typed {
			t.Fatalf("typed %q: the click saved %q, want the typed text", tc.typed, got)
		}
	}
}

func TestInlineAssign_HoverHighlightsAMenuRowWithoutClosing(t *testing.T) {
	h := inlineAssign(t, testSuggestions)
	r := h.regionOf(hitInspectorSuggestion, func(t hitTarget) bool { return t.index == 2 })
	plain := strings.Split(h.m.frame, "\n")
	h.hoverAt(r.x+2, r.y)
	if !h.editorOpen() || h.m.hover.kind != hitInspectorSuggestion || h.m.hover.index != 2 {
		t.Fatalf("hover = %+v, editor open %t", h.m.hover, h.editorOpen())
	}
	lit := strings.Split(h.m.frame, "\n")
	if lit[r.y] == plain[r.y] || lit[r.y-1] != plain[r.y-1] {
		t.Fatalf("hovering the third suggestion did not paint its row alone:\n%q\n%q", plain[r.y-1:r.y+1], lit[r.y-1:r.y+1])
	}
}

func TestInlineAssign_LateSuggestionsForAClosedFieldOrAnotherItemAreIgnored(t *testing.T) {
	be := threeLists()
	be.assignees.offer(testSuggestions)
	h := newHarness(t, be, nil)
	h.keys("z")
	_, stale := h.m.Update(keyMsg("A"))
	closed := h.inlineMenu()
	h.keys("esc", "j")
	be.assignees.offer(nil)
	h.keys("A")
	h.run(stale)
	if len(closed.all) != 0 || len(h.inlineMenu().all) != 0 {
		t.Fatalf("late suggestions reached a field: closed %d, open %d", len(closed.all), len(h.inlineMenu().all))
	}
	if h.contains("Build bot") {
		t.Fatalf("stale suggestions are on screen:\n%s", h.screen())
	}
}

func TestInlineAssign_SuggestionsArrivingAfterTypingAreNarrowed(t *testing.T) {
	be := threeLists()
	be.assignees.offer(testSuggestions)
	h := newHarness(t, be, nil)
	h.keys("z")
	_, load := h.m.Update(keyMsg("A"))
	h.typeText("bu")
	h.run(load)
	if got := h.m.ov.editor.s.widget.value(); got != "bu" {
		t.Fatalf("the late suggestions replaced the text with %q", got)
	}
	if m := h.inlineMenu().matches; len(m) != 1 || m[0].Assignee != "ci:build" {
		t.Fatalf("matches = %+v", m)
	}
}

func TestInlineAssign_OtherFieldsGetNoMenu(t *testing.T) {
	h := inlineAssign(t, testSuggestions)
	h.keys("esc", "e")
	if h.inlineMenu() != nil || h.contains("Build bot") {
		t.Fatal("the title editor shows assignee suggestions")
	}
}

func TestInlineAssign_ClosingTheFieldStopsTheSourcesStillAnswering(t *testing.T) {
	h, source, read := streamedHarness(t, "z", "A")
	source.updates <- app.SuggestionUpdate{All: testSuggestions[:1], Loading: true}
	h.step(read)
	h.keys("esc")
	if !source.cancelled() {
		t.Fatal("closing the inline editor did not cancel the sources still answering")
	}
}

func TestInlineAssign_AClickAfterTheRowsMovedPointsInsteadOfPicking(t *testing.T) {
	h := inlineAssign(t, []app.Suggestion{{Assignee: "alex"}, {Assignee: "sam"}})
	r := h.regionOf(hitInspectorSuggestion, func(t hitTarget) bool { return t.index == 1 })
	h.hoverAt(r.x+2, r.y)
	h.inlineMenu().update(app.SuggestionUpdate{All: []app.Suggestion{{Assignee: "claude:abc"}, {Assignee: "alex"}, {Assignee: "sam"}}})
	h.m.refresh()
	h.click(r.x+2, r.y)
	if got := h.be.items[0].Assignee; got != "" || !h.editorOpen() {
		t.Fatalf("a click on a row that changed under the pointer assigned %q", got)
	}
	h.click(r.x+2, r.y)
	if got := h.be.items[0].Assignee; got != "alex" {
		t.Fatalf("the next click assigned %q, want what is now under the pointer", got)
	}
}

func TestInlineAssign_ASuggestionThatGrewUnderAStillPointerIsNotPicked(t *testing.T) {
	h := inlineAssign(t, []app.Suggestion{{Assignee: "alex"}, {Assignee: "sam"}})
	last := h.regionOf(hitInspectorSuggestion, func(t hitTarget) bool { return t.index == 1 })
	below := last.y + 1
	h.hoverAt(last.x+2, below)
	h.inlineMenu().update(app.SuggestionUpdate{All: []app.Suggestion{{Assignee: "alex"}, {Assignee: "sam"}, {Assignee: "zoe"}, {Assignee: "max"}}})
	h.m.refresh()
	if !h.hasRegion(hitInspectorSuggestion, func(t hitTarget) bool { return t.index == 2 }) {
		t.Fatalf("the menu did not grow under the pointer:\n%s", h.screen())
	}
	h.click(last.x+2, below)
	if got := h.be.items[0].Assignee; got != "" || !h.editorOpen() {
		t.Fatalf("a click on a suggestion that grew under a still pointer assigned %q", got)
	}
}

func TestInlineAssign_ARowThatKeepsItsAssigneeIsPickedAtOnce(t *testing.T) {
	h := inlineAssign(t, []app.Suggestion{{Assignee: "alex"}, {Assignee: "sam"}})
	r := h.regionOf(hitInspectorSuggestion, func(t hitTarget) bool { return t.index == 1 })
	h.hoverAt(r.x+2, r.y)
	h.inlineMenu().update(app.SuggestionUpdate{All: []app.Suggestion{{Assignee: "alex"}, {Assignee: "sam"}, {Assignee: "zoe"}}})
	h.m.refresh()
	h.click(r.x+2, r.y)
	if got := h.be.items[0].Assignee; got != "sam" {
		t.Fatalf("a click on the assignee still under the pointer saved %q", got)
	}
}

func TestInlineAssign_TheLoadingRowIsShownButPicksNothing(t *testing.T) {
	h, source, read := streamedHarness(t, "z", "A")
	source.updates <- app.SuggestionUpdate{All: testSuggestions[:2], Loading: true}
	h.step(read)
	h.requireText("Loading…")
	for i := range 3 {
		if has := h.hasRegion(hitInspectorSuggestion, func(t hitTarget) bool { return t.index == i }); has != (i < 2) {
			t.Fatalf("suggestion region %d present = %t, want one per suggestion and none for the loading row", i, has)
		}
	}
	h.click(4, h.rowOf("Loading…"))
	if got := h.be.items[0].Assignee; got != "" {
		t.Fatalf("clicking the loading row assigned %q", got)
	}
}
