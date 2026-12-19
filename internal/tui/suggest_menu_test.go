package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/zion-off/blanc/internal/app"
)

var testSuggestions = []app.Suggestion{
	{Assignee: "claude:abc", Label: "Write the report", Detail: "idle · ~/workspace/blanc"},
	{Assignee: "ci:build", Label: "Build bot"},
	{Assignee: "alex"},
	{Assignee: "sam"},
}

func offeredMenu(typed string) *suggestionMenu {
	menu := newSuggestionMenu(newTheme(themeDark, nil, cornersSquare), typed)
	menu.update(app.SuggestionUpdate{All: testSuggestions})
	return menu
}

func menuKey(m *suggestionMenu, key string) (menuOutcome, string) { return m.key(keyMsg(key)) }

func TestSuggestionMenu_NarrowsWithMatchSuggestions(t *testing.T) {
	menu := offeredMenu("b")
	var names []string
	for _, s := range menu.matches {
		names = append(names, s.Assignee)
	}
	if strings.Join(names, ",") != "ci:build,claude:abc" {
		t.Fatalf("matches for b = %v, prefix matches first", names)
	}
	menu.filter("")
	if len(menu.matches) != len(testSuggestions) {
		t.Fatalf("clearing the text left %d matches", len(menu.matches))
	}
}

func TestSuggestionMenu_NothingIsSelectedUntilTheUserMoves(t *testing.T) {
	menu := offeredMenu("")
	if out, _ := menuKey(menu, "enter"); out != menuPass || menu.selected != noSelection {
		t.Fatalf("enter with no selection = %v, selected %d", out, menu.selected)
	}
	for _, k := range []string{"down", "ctrl+n"} {
		if out, _ := menuKey(menu, k); out != menuMoved {
			t.Fatalf("%s = %v", k, out)
		}
	}
	if out, value := menuKey(menu, "enter"); out != menuPick || value != "ci:build" {
		t.Fatalf("enter = %v %q, want the second suggestion", out, value)
	}
	menu.filter("a")
	if menu.selected != noSelection {
		t.Fatal("typing must drop the selection")
	}
}

func TestSuggestionMenu_UpWrapsToTheLastAndBackToNothing(t *testing.T) {
	menu := offeredMenu("")
	menuKey(menu, "up")
	if menu.selected != len(testSuggestions)-1 {
		t.Fatalf("up from nothing = %d, want the last", menu.selected)
	}
	for range len(testSuggestions) {
		menuKey(menu, "ctrl+p")
	}
	if menu.selected != noSelection {
		t.Fatalf("up past the first = %d, want nothing", menu.selected)
	}
}

func TestSuggestionMenu_TabOffersTheHighlightedOrFirstMatch(t *testing.T) {
	menu := offeredMenu("")
	if out, value := menuKey(menu, "tab"); out != menuComplete || value != "claude:abc" {
		t.Fatalf("tab = %v %q, want the first match", out, value)
	}
	menuKey(menu, "down")
	menuKey(menu, "down")
	menuKey(menu, "down")
	if _, value := menuKey(menu, "tab"); value != "alex" {
		t.Fatalf("tab = %q, want the highlighted match", value)
	}
}

func TestSuggestionMenu_PassesEveryKeyWithoutSuggestionsOrMatches(t *testing.T) {
	empty := newSuggestionMenu(newTheme(themeDark, nil, cornersSquare), "")
	noMatch := offeredMenu("zz")
	for _, menu := range []*suggestionMenu{empty, noMatch} {
		for _, k := range []string{"down", "up", "ctrl+n", "ctrl+p", "tab", "enter", "esc"} {
			if out, _ := menuKey(menu, k); out != menuPass {
				t.Fatalf("%s = %v, want it passed to the field", k, out)
			}
		}
	}
	if empty.rows() != 0 || len(empty.lines(40, noHover)) != 0 {
		t.Fatal("a menu without suggestions draws rows")
	}
}

func TestSuggestionMenu_ReservesItsRowsAndSaysWhenNothingMatches(t *testing.T) {
	menu := offeredMenu("zz")
	lines := menu.lines(30, noHover)
	if len(lines) != len(testSuggestions) || !strings.Contains(ansi.Strip(lines[0]), "No matches") {
		t.Fatalf("rows = %q", lines)
	}
}

func TestSuggestionMenu_LimitShrinksScrollsAndDropsAHiddenSelection(t *testing.T) {
	menu := offeredMenu("")
	menuKey(menu, "up")
	menu.limit(2)
	if menu.rows() != 2 || !strings.Contains(ansi.Strip(strings.Join(menu.lines(30, noHover), "\n")), "sam") {
		t.Fatalf("the selection scrolled out of a %d-row menu", menu.rows())
	}
	menu.limit(0)
	if menu.selected != noSelection {
		t.Fatal("a selection survives a hidden menu")
	}
	menu.limit(100)
	if menu.rows() != min(len(testSuggestions), suggestMaxRows) {
		t.Fatalf("rows = %d", menu.rows())
	}
}

func TestSuggestionMenu_RowsShowLabelAssigneeAndDetail(t *testing.T) {
	menu := offeredMenu("")
	first := ansi.Strip(menu.lines(48, noHover)[0])
	for _, want := range []string{"Write the report", "claude:abc · idle"} {
		if !strings.Contains(first, want) {
			t.Errorf("first row lacks %q: %q", want, first)
		}
	}
	if idx, ok := menu.at(1); !ok || menu.pick(idx) != "ci:build" {
		t.Fatalf("row 1 = %d %t", idx, ok)
	}
	if _, ok := menu.at(len(testSuggestions)); ok {
		t.Fatal("a row past the menu is a suggestion")
	}
}

func TestSuggestionMenu_LabelKeepsMostOfANarrowRow(t *testing.T) {
	menu := newSuggestionMenu(newTheme(themeDark, nil, cornersSquare), "")
	menu.update(app.SuggestionUpdate{All: testSuggestions})
	rows := menu.lines(20, noHover)
	if first := ansi.Strip(rows[0]); !strings.Contains(first, "Write the r") || textWidth(first) != 20 {
		t.Fatalf("first row = %q, want the label to keep most of the width", first)
	}
	if plain := ansi.Strip(rows[2]); strings.TrimSpace(plain) != "alex" {
		t.Fatalf("a row without a label or detail = %q", plain)
	}
}

func manySuggestions(n int) []app.Suggestion {
	out := make([]app.Suggestion, n)
	for i := range out {
		out[i] = app.Suggestion{Assignee: "agent-" + itoa(i)}
	}
	return out
}

func TestSuggestionMenu_ShowsAScrollbarOnlyWhenThereAreMoreMatchesThanRows(t *testing.T) {
	menu := newSuggestionMenu(newTheme(themeDark, nil, cornersSquare), "")
	menu.update(app.SuggestionUpdate{All: manySuggestions(3)})
	for _, line := range menu.lines(30, noHover) {
		if strings.Contains(ansi.Strip(line), scrollThumb) {
			t.Fatalf("a menu that fits shows a scrollbar: %q", ansi.Strip(line))
		}
	}
	menu.update(app.SuggestionUpdate{All: manySuggestions(20)})
	thumbs := 0
	for _, line := range menu.lines(30, noHover) {
		if textWidth(line) != 30 {
			t.Fatalf("row is %d columns wide, want 30", textWidth(line))
		}
		thumbs += strings.Count(ansi.Strip(line), scrollThumb)
	}
	if thumbs == 0 {
		t.Fatal("a menu with more matches than rows needs a scrollbar")
	}
}

func TestSuggestionMenu_TheThumbMovesDownAsTheMenuScrolls(t *testing.T) {
	menu := newSuggestionMenu(newTheme(themeDark, nil, cornersSquare), "")
	menu.update(app.SuggestionUpdate{All: manySuggestions(20)})
	first := thumbRow(menu)
	menu.scroll(100)
	last := thumbRow(menu)
	if first != 0 || last != menu.rows()-1 {
		t.Fatalf("thumb at row %d, then %d; want the first and the last of %d rows", first, last, menu.rows())
	}
}

func thumbRow(menu *suggestionMenu) int {
	for i, line := range menu.lines(30, noHover) {
		if strings.Contains(ansi.Strip(line), scrollThumb) {
			return i
		}
	}
	return -1
}

func TestSuggestionMenu_ScrollReportsWhetherItMoved(t *testing.T) {
	menu := newSuggestionMenu(newTheme(themeDark, nil, cornersSquare), "")
	menu.update(app.SuggestionUpdate{All: manySuggestions(20)})
	if menu.scroll(-1) {
		t.Fatal("scrolling up from the top moved the menu")
	}
	if !menu.scroll(1) {
		t.Fatal("scrolling down did not move the menu")
	}
}

func TestInlineAssign_WheelOverTheMenuScrollsTheMenuNotTheInspector(t *testing.T) {
	h := inlineAssign(t, manySuggestions(20))
	menu := h.inlineMenu()
	row := h.regionOf(hitInspectorSuggestion, nil)
	h.wheel(row.x+2, row.y, true)
	if menu.vp.offset == 0 {
		t.Fatalf("the wheel over the menu did not scroll it:\n%s", h.screen())
	}
	if h.m.ws.focused().inspector.offset != 0 {
		t.Fatal("the inspector scrolled instead of the menu")
	}
}

func TestInlineAssign_MenuRowsSitDirectlyBelowTheField(t *testing.T) {
	h := inlineAssign(t, testSuggestions)
	field, firstRow := -1, 1<<30
	for _, r := range h.m.hits.regions {
		switch r.target.kind {
		case hitInspectorEditor:
			field = max(field, r.area.y+r.area.h)
		case hitInspectorSuggestion:
			firstRow = min(firstRow, r.area.y)
		}
	}
	if field < 0 || firstRow != field {
		t.Fatalf("the menu starts at row %d, the field ends at row %d:\n%s", firstRow, field, h.screen())
	}
}

func TestInlineAssign_WheelPastEitherEndOfTheMenuScrollsTheInspector(t *testing.T) {
	be := threeLists()
	be.items[0].Notes = strings.Repeat("A line of notes.\n", 30)
	be.assignees.offer(manySuggestions(20))
	h := newHarnessWith(t, be, harnessOpts{width: 120, height: 24})
	h.keys("z", "A")
	menu := h.inlineMenu()
	inspector := func() int { return h.m.ws.focused().inspector.offset }
	wheelOverMenu := func(down bool) {
		row := h.regionOf(hitInspectorSuggestion, nil)
		h.wheel(row.x+2, row.y, down)
	}
	for menu.scroll(1) {
	}
	wheelOverMenu(true)
	scrolled := inspector()
	if scrolled == 0 {
		t.Fatalf("at the bottom of the menu the wheel must scroll the inspector:\n%s", h.screen())
	}
	for menu.scroll(-1) {
	}
	wheelOverMenu(false)
	if inspector() >= scrolled {
		t.Fatalf("at the top of the menu the wheel must scroll the inspector back, offset %d then %d:\n%s", scrolled, inspector(), h.screen())
	}
}

func TestSuggestionMenu_AnUpdateKeepsTheSelectionOnItsAssignee(t *testing.T) {
	menu := offeredMenu("")
	menuKey(menu, "down")
	menuKey(menu, "down")
	arrived := append([]app.Suggestion{{Assignee: "early:x", Label: "Early plugin"}}, testSuggestions...)
	menu.update(app.SuggestionUpdate{All: arrived, Loading: true})
	if out, value := menuKey(menu, "enter"); out != menuPick || value != "ci:build" {
		t.Fatalf("enter after an update = %v %q, want the suggestion that was selected", out, value)
	}
	menu.update(app.SuggestionUpdate{All: testSuggestions[2:]})
	if menu.selected != noSelection {
		t.Fatalf("selection = %d after its assignee left the list, want none", menu.selected)
	}
}

func TestSuggestionMenu_AnUpdateKeepsTheSelectedRowInView(t *testing.T) {
	menu := offeredMenu("")
	menu.limit(3)
	menuKey(menu, "up")
	arrived := append([]app.Suggestion{{Assignee: "p:1"}, {Assignee: "p:2"}, {Assignee: "p:3"}}, testSuggestions...)
	menu.update(app.SuggestionUpdate{All: arrived})
	if text := ansi.Strip(strings.Join(menu.lines(30, noHover), "\n")); !strings.Contains(text, "sam") {
		t.Fatalf("the selected row scrolled out of view after the update:\n%s", text)
	}
}

func TestSuggestionMenu_TheLoadingRowIsLastAndCannotBeSelectedOrPicked(t *testing.T) {
	menu := newSuggestionMenu(newTheme(themeDark, nil, cornersSquare), "")
	menu.update(app.SuggestionUpdate{All: testSuggestions, Loading: true})
	if menu.rows() != len(testSuggestions)+1 {
		t.Fatalf("rows = %d, want the suggestions and the loading row", menu.rows())
	}
	lines := menu.lines(30, noHover)
	if last := ansi.Strip(lines[len(lines)-1]); strings.TrimSpace(last) != "Loading…" {
		t.Fatalf("last row = %q, want the loading row", last)
	}
	if _, ok := menu.at(len(testSuggestions)); ok {
		t.Fatal("the loading row is a suggestion that can be clicked")
	}
	for range len(testSuggestions) + 2 {
		menuKey(menu, "down")
	}
	if menu.selected != len(testSuggestions)-1 {
		t.Fatalf("down past the end selected %d, want the last suggestion", menu.selected)
	}
	menuKey(menu, "ctrl+p")
	menuKey(menu, "ctrl+p")
	menuKey(menu, "ctrl+p")
	menuKey(menu, "ctrl+p")
	menuKey(menu, "up")
	if menu.selected != len(testSuggestions)-1 {
		t.Fatalf("up from nothing selected %d, want the last suggestion and not the loading row", menu.selected)
	}
}

func TestSuggestionMenu_LoadingTakesThePlaceOfNoMatches(t *testing.T) {
	empty := newSuggestionMenu(newTheme(themeDark, nil, cornersSquare), "")
	empty.update(app.SuggestionUpdate{Loading: true})
	if lines := empty.lines(30, noHover); len(lines) != 1 || strings.TrimSpace(ansi.Strip(lines[0])) != "Loading…" {
		t.Fatalf("rows while the first update is loading = %q", lines)
	}
	for _, k := range []string{"down", "up", "tab", "enter"} {
		if out, _ := menuKey(empty, k); out != menuPass {
			t.Fatalf("%s = %v with only the loading row, want it passed to the field", k, out)
		}
	}
	menu := offeredMenu("zz")
	menu.update(app.SuggestionUpdate{All: testSuggestions, Loading: true})
	if text := ansi.Strip(strings.Join(menu.lines(30, noHover), "\n")); strings.Contains(text, "No matches") || !strings.Contains(text, "Loading…") {
		t.Fatalf("rows while loading with no match = %q", text)
	}
	menu.update(app.SuggestionUpdate{All: testSuggestions})
	if text := ansi.Strip(strings.Join(menu.lines(30, noHover), "\n")); !strings.Contains(text, "No matches") || strings.Contains(text, "Loading…") {
		t.Fatalf("rows once loaded with no match = %q", text)
	}
}

func TestSuggestionMenu_TheLoadingRowStaysInViewWhenTheMenuIsFull(t *testing.T) {
	menu := newSuggestionMenu(newTheme(themeDark, nil, cornersSquare), "")
	menu.update(app.SuggestionUpdate{All: manySuggestions(20), Loading: true})
	lines := menu.lines(30, noHover)
	if len(lines) != suggestMaxRows || strings.TrimSpace(ansi.Strip(lines[len(lines)-1])) != "Loading…" {
		t.Fatalf("rows = %q, want the loading row as the last visible row", lines)
	}
	if _, ok := menu.at(len(lines) - 1); ok {
		t.Fatal("the loading row picks a match hidden behind it")
	}
	for range 30 {
		menuKey(menu, "down")
	}
	lines = menu.lines(30, noHover)
	if strings.TrimSpace(ansi.Strip(lines[len(lines)-1])) != "Loading…" || !strings.Contains(ansi.Strip(lines[len(lines)-2]), "agent-19") {
		t.Fatalf("rows after moving to the last match = %q, want it right above the loading row", lines)
	}
	if _, ok := menu.at(len(lines) - 1); ok {
		t.Fatal("the loading row is a suggestion that can be clicked")
	}
	menu.update(app.SuggestionUpdate{All: manySuggestions(20)})
	if lines = menu.lines(30, noHover); strings.Contains(ansi.Strip(strings.Join(lines, "\n")), "Loading…") {
		t.Fatalf("rows once loaded = %q, want no loading row", lines)
	}
}

func TestSuggestionMenu_ALoadingMenuOfOneRowShowsOnlyTheLoadingRow(t *testing.T) {
	menu := newSuggestionMenu(newTheme(themeDark, nil, cornersSquare), "")
	menu.update(app.SuggestionUpdate{All: testSuggestions, Loading: true})
	menuKey(menu, "down")
	menu.limit(1)
	if menu.selected != noSelection {
		t.Fatalf("selected = %d, want none once no suggestion is drawn", menu.selected)
	}
	if lines := menu.lines(30, noHover); len(lines) != 1 || strings.TrimSpace(ansi.Strip(lines[0])) != "Loading…" {
		t.Fatalf("rows = %q, want only the loading row", lines)
	}
	if out, _ := menuKey(menu, "down"); out != menuPass || menu.selected != noSelection {
		t.Fatalf("down = %v, selected %d; a suggestion that is not drawn cannot be selected", out, menu.selected)
	}
}

func TestSuggestionMenu_AnUpdateThatChangesNothingIsNotAChange(t *testing.T) {
	menu := offeredMenu("")
	menu.pointAt(noHover)
	menu.update(app.SuggestionUpdate{All: testSuggestions})
	if assignee, ok := menu.pickAt(1); !ok || assignee != "ci:build" {
		t.Fatalf("pickAt = %q, %t after an update that changed nothing, want the row picked", assignee, ok)
	}
}

func TestSuggestionMenu_TheLoadingRowGoingAwayCountsAsAChange(t *testing.T) {
	menu := newSuggestionMenu(newTheme(themeDark, nil, cornersSquare), "")
	menu.update(app.SuggestionUpdate{All: manySuggestions(8), Loading: true})
	menu.scroll(10)
	offset := menu.vp.offset
	row := 2
	menu.pointAt(menu.vp.offset + row)
	menu.update(app.SuggestionUpdate{All: manySuggestions(8)})
	if menu.vp.offset == offset {
		t.Fatalf("offset stayed %d; the case needs the rows to shift when the loading row goes", offset)
	}
	if assignee, ok := menu.pickAt(menu.vp.offset + row); ok {
		t.Fatalf("a click after the loading row went picked %q, which moved under the pointer", assignee)
	}
}

func TestSuggestionMenu_TheLoadingRowCutsALongReportToTheMenuWidth(t *testing.T) {
	menu := newSuggestionMenu(newTheme(themeDark, nil, cornersSquare), "")
	menu.update(app.SuggestionUpdate{Loading: true, Progress: app.Report{Source: "claude", Text: "Looking up every session in the workspace"}})
	lines := menu.lines(30, noHover)
	row := ansi.Strip(lines[len(lines)-1])
	if ansi.StringWidth(row) != 30 || !strings.HasPrefix(strings.TrimSpace(row), "Loading… claude: Looking") || !strings.HasSuffix(strings.TrimSpace(row), "…") {
		t.Fatalf("loading row = %q, want the report cut to 30 columns", row)
	}
}
