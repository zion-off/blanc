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
	menu.offer(testSuggestions)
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
	menu.offer(testSuggestions)
	rows := menu.lines(20, noHover)
	if first := ansi.Strip(rows[0]); !strings.Contains(first, "Write the r") || textWidth(first) != 20 {
		t.Fatalf("first row = %q, want the label to keep most of the width", first)
	}
	if plain := ansi.Strip(rows[2]); strings.TrimSpace(plain) != "alex" {
		t.Fatalf("a row without a label or detail = %q", plain)
	}
}
