package cli_test

import (
	"strings"
	"testing"

	"github.com/zion-off/blanc/internal/cli"
)

func twoLists(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t)
	h.must("list", "add", "Work")
	h.must("list", "add", "Home")
	return h
}

func TestItemMvToAnotherListGoesToTheBottomByDefault(t *testing.T) {
	h := twoLists(t).terminal()
	h.withStdin("")
	h.must("item", "add", "Work", "a")
	h.must("item", "add", "Home", "x")
	h.must("item", "add", "Home", "y")

	if out := h.must("item", "mv", "1", "--list", "Home"); out != "moved item 1 to Home\n" {
		t.Errorf("confirmation = %q", out)
	}
	h.tty = false
	if got := titles(t, h, "Home"); !sameOrder(got, "x", "y", "a") {
		t.Errorf("Home = %v", got)
	}
	if got := titles(t, h, "Work"); len(got) != 0 {
		t.Errorf("Work = %v, want empty", got)
	}
}

func TestItemMvToAnotherListWithPlacement(t *testing.T) {
	h := twoLists(t)
	h.must("item", "add", "Work", "a")
	h.must("item", "add", "Work", "b")
	h.must("item", "add", "Work", "c")
	h.must("item", "add", "Home", "x")
	h.must("item", "add", "Home", "y")

	h.must("item", "mv", "1", "--list", "Home", "--top")
	h.must("item", "mv", "2", "--list", "2", "--after", "4")
	h.must("item", "mv", "3", "--list", "Home", "--before", "5")
	if got := titles(t, h, "Home"); !sameOrder(got, "a", "x", "b", "c", "y") {
		t.Errorf("Home = %v", got)
	}
}

func TestItemMvToAnotherListRejectsAnAnchorFromElsewhere(t *testing.T) {
	h := twoLists(t)
	h.must("item", "add", "Work", "a")
	h.must("item", "add", "Work", "b")
	h.must("item", "add", "Home", "x")
	h.expectExit(cli.ExitUsage, "item", "mv", "1", "--list", "Home", "--before", "2")
	if got := titles(t, h, "Work"); len(got) != 2 {
		t.Errorf("item moved despite the bad anchor: %v", got)
	}
}

func TestItemMvToMissingListFails(t *testing.T) {
	h := twoLists(t)
	h.must("item", "add", "Work", "a")
	h.expectExit(cli.ExitFailure, "item", "mv", "1", "--list", "Nowhere")
	if !strings.Contains(h.Err.String(), "run 'blanc list ls'") {
		t.Errorf("stderr = %q", h.Err)
	}
	h.expectExit(cli.ExitFailure, "item", "mv", "99", "--list", "Home")
}

func TestItemMvToTheSameListSaysWhenNothingChanges(t *testing.T) {
	h := twoLists(t).terminal()
	h.must("item", "add", "Work", "a")
	h.must("item", "add", "Work", "b")
	h.must("item", "add", "Work", "c")

	cases := []struct {
		args []string
		want string
	}{
		{[]string{"3", "--list", "Work"}, "item 3 is already last in Work\n"},
		{[]string{"1", "--list", "Work", "--top"}, "item 1 is already first in Work\n"},
		{[]string{"2", "--list", "Work", "--after", "1"}, "item 2 is already after item 1 in Work\n"},
		{[]string{"2", "--list", "Work", "--before", "3"}, "item 2 is already before item 3 in Work\n"},
		{[]string{"1", "--list", "Work"}, "moved item 1 to Work\n"},
	}
	for _, tc := range cases {
		if out := h.must(append([]string{"item", "mv"}, tc.args...)...); out != tc.want {
			t.Errorf("blanc item mv %v = %q, want %q", tc.args, out, tc.want)
		}
	}
	h.tty = false
	if got := titles(t, h, "Work"); !sameOrder(got, "b", "c", "a") {
		t.Errorf("order after the last move = %v", got)
	}
}

func TestItemMvWithoutListKeepsItsBehaviour(t *testing.T) {
	h := twoLists(t).terminal()
	h.must("item", "add", "Work", "a")
	h.must("item", "add", "Work", "b")
	if out := h.must("item", "mv", "2", "--top"); out != "moved item 2\n" {
		t.Errorf("confirmation = %q", out)
	}
	h.expectExit(cli.ExitUsage, "item", "mv", "2")
	if !strings.Contains(h.Err.String(), "--list LIST") {
		t.Errorf("usage hint = %q", h.Err)
	}
}

func TestItemLsSearch(t *testing.T) {
	h := seeded(t)
	h.must("item", "add", "Work", "Write the REPORT", "-s", "in-progress")
	h.must("item", "add", "Work", "Email Sam", "-n", "about the report")
	h.must("item", "add", "Work", "Pay 100% of the bill")
	h.must("item", "add", "Work", "snake_case rename")
	h.must("item", "add", "Work", "snakeXcase")

	if got := titles(t, h, "Work", "--search", "report"); !sameOrder(got, "Write the REPORT", "Email Sam") {
		t.Errorf("title and notes search = %v", got)
	}
	if got := titles(t, h, "Work", "-S", "report", "--status", "in-progress"); !sameOrder(got, "Write the REPORT") {
		t.Errorf("search with status filter = %v", got)
	}
	if got := titles(t, h, "Work", "--search", "100%"); !sameOrder(got, "Pay 100% of the bill") {
		t.Errorf("percent must be literal: %v", got)
	}
	if got := titles(t, h, "Work", "--search", "snake_case"); !sameOrder(got, "snake_case rename") {
		t.Errorf("underscore must be literal: %v", got)
	}
	if got := titles(t, h, "Work", "--search", "nothing matches this"); len(got) != 0 {
		t.Errorf("no match = %v", got)
	}
}

func TestThemeIsShownAndHandedToTheTUI(t *testing.T) {
	h := newHarness(t)
	if out := h.must("config", "show"); !strings.Contains(out, "theme\tauto\n") {
		t.Errorf("default theme missing:\n%s", out)
	}

	h.userConfig(`theme = "dark"`)
	if out := h.must("config", "show"); !strings.Contains(out, "theme\tdark\n") {
		t.Errorf("configured theme missing:\n%s", out)
	}
	if out := h.must("config", "show", "--json"); !strings.Contains(out, `"theme":"dark"`) && !strings.Contains(out, `"theme": "dark"`) {
		t.Errorf("json lacks the theme:\n%s", out)
	}

	h.terminal().must()
	if h.tui.runtime.Config.Theme != "dark" {
		t.Errorf("TUI got theme %q, want dark", h.tui.runtime.Config.Theme)
	}
}

func TestInvalidThemeIsAUsageError(t *testing.T) {
	h := newHarness(t)
	h.userConfig(`theme = "neon"`)
	h.expectExit(cli.ExitUsage, "config", "show")
	if !strings.Contains(h.Err.String(), "theme") {
		t.Errorf("stderr = %q", h.Err)
	}
}

func TestItemMvWithinItsListSaysWhenNothingChanges(t *testing.T) {
	h := twoLists(t)
	h.must("item", "add", "Work", "a")
	h.must("item", "add", "Work", "b")
	h.must("item", "add", "Work", "c")
	before := h.must("item", "show", "1", "--json")

	h.terminal()
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"1", "--top"}, "item 1 is already first in Work\n"},
		{[]string{"3", "--bottom"}, "item 3 is already last in Work\n"},
		{[]string{"2", "--after", "1"}, "item 2 is already after item 1 in Work\n"},
		{[]string{"2", "--before", "3"}, "item 2 is already before item 3 in Work\n"},
	}
	for _, tc := range cases {
		if out := h.must(append([]string{"item", "mv"}, tc.args...)...); out != tc.want {
			t.Errorf("blanc item mv %v = %q, want %q", tc.args, out, tc.want)
		}
	}
	h.tty = false
	if after := h.must("item", "show", "1", "--json"); after != before {
		t.Errorf("item already in place was written:\nbefore %s\nafter  %s", before, after)
	}
	if got := titles(t, h, "Work"); !sameOrder(got, "a", "b", "c") {
		t.Errorf("order = %v", got)
	}
}
