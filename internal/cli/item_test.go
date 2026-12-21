package cli_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/zion-off/blanc/internal/cli"
)

func titles(t *testing.T, h *harness, args ...string) []string {
	t.Helper()
	var items []struct {
		Title string `json:"title"`
	}
	if err := json.Unmarshal([]byte(h.must(append([]string{"item", "ls", "--json"}, args...)...)), &items); err != nil {
		t.Fatal(err)
	}
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.Title
	}
	return out
}

func sameOrder(got []string, want ...string) bool {
	return strings.Join(got, "|") == strings.Join(want, "|")
}

func seeded(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t)
	h.must("list", "add", "Work")
	return h
}

func TestItemAddPrintsIDWhenPiped(t *testing.T) {
	h := seeded(t)
	if out := h.must("item", "add", "Work", "write report"); out != "1\n" {
		t.Errorf("add output = %q", out)
	}
	if out := h.must("item", "add", "1", "second", "-s", "in-progress", "-a", "sam", "-n", "details"); out != "2\n" {
		t.Errorf("add by list id output = %q", out)
	}
	if out := h.must("item", "ls", "Work"); out != "1\ttodo\t\twrite report\n2\tin-progress\tsam\tsecond\n" {
		t.Errorf("ls = %q", out)
	}
}

func TestItemAddResolvesSignedListRefByName(t *testing.T) {
	h := newHarness(t)
	h.must("list", "add", "Home")
	h.must("list", "add", "+1")
	h.must("item", "add", "+1", "milk")
	if got := titles(t, h, "+1"); !sameOrder(got, "milk") {
		t.Errorf("list +1 = %v, want [milk]", got)
	}
	if got := titles(t, h, "Home"); len(got) != 0 {
		t.Errorf("list Home = %v, want it empty", got)
	}
}

func TestItemAddConfirmationOnTerminal(t *testing.T) {
	h := seeded(t).terminal()
	if out := h.must("item", "add", "Work", "write report"); out != "added item 1 to Work\n" {
		t.Errorf("confirmation = %q", out)
	}
}

func TestItemAddFromStdinKeepsOrder(t *testing.T) {
	h := seeded(t).withStdin("one\n\n  two  \nthree\n")
	if out := h.must("item", "add", "Work", "-"); out != "1\n2\n3\n" {
		t.Errorf("ids = %q", out)
	}
	if got := titles(t, h, "Work"); !sameOrder(got, "one", "two", "three") {
		t.Errorf("order = %v", got)
	}
}

func TestItemAddFromStdinWithoutTitleArgument(t *testing.T) {
	h := seeded(t).withStdin("alpha\nbeta\n")
	h.must("item", "add", "Work")
	if got := titles(t, h, "Work"); !sameOrder(got, "alpha", "beta") {
		t.Errorf("order = %v", got)
	}
}

func TestItemAddFromStdinAtTopKeepsInputOrder(t *testing.T) {
	h := seeded(t)
	h.must("item", "add", "Work", "existing")
	h.withStdin("a\nb\n").must("item", "add", "Work", "-", "--top")
	if got := titles(t, h, "Work"); !sameOrder(got, "a", "b", "existing") {
		t.Errorf("order = %v", got)
	}
}

func TestItemAddStdinJSONIsAnArray(t *testing.T) {
	h := seeded(t).withStdin("a\nb\n")
	var got []map[string]any
	if err := json.Unmarshal([]byte(h.must("item", "add", "Work", "-", "--json")), &got); err != nil || len(got) != 2 {
		t.Fatalf("json = %v, %v", got, err)
	}
}

func TestItemAddNeedsATitleOnATerminal(t *testing.T) {
	h := seeded(t).terminal()
	h.expectExit(cli.ExitUsage, "item", "add", "Work")
	if !strings.Contains(h.Err.String(), "missing title") {
		t.Errorf("stderr = %q", h.Err)
	}
}

func TestItemAddEmptyStdinIsAUsageError(t *testing.T) {
	h := seeded(t).withStdin("\n  \n")
	h.expectExit(cli.ExitUsage, "item", "add", "Work", "-")
}

func TestItemAddPlacement(t *testing.T) {
	h := seeded(t)
	h.must("item", "add", "Work", "b")
	h.must("item", "add", "Work", "a", "--top")
	h.must("item", "add", "Work", "d")
	h.must("item", "add", "Work", "c", "--after", "1")
	h.must("item", "add", "Work", "x", "--before", "2")
	if got := titles(t, h, "Work"); !sameOrder(got, "x", "a", "b", "c", "d") {
		t.Errorf("order = %v", got)
	}
}

func TestItemAddConflictingPlacementIsAUsageError(t *testing.T) {
	h := seeded(t)
	h.expectExit(cli.ExitUsage, "item", "add", "Work", "x", "--top", "--after", "1")
	if !strings.Contains(h.Err.String(), "choose only one") {
		t.Errorf("stderr = %q", h.Err)
	}
}

func TestItemAddUnknownStatusFails(t *testing.T) {
	h := seeded(t)
	h.expectExit(cli.ExitFailure, "item", "add", "Work", "x", "--status", "nope")
	if !strings.Contains(h.Err.String(), "status \"nope\" not found") {
		t.Errorf("stderr = %q", h.Err)
	}
}

func TestItemAddToMissingListSaysHowToFindLists(t *testing.T) {
	h := newHarness(t)
	h.expectExit(cli.ExitFailure, "item", "add", "Nowhere", "x")
	if !strings.Contains(h.Err.String(), "run 'blanc list ls'") {
		t.Errorf("stderr = %q", h.Err)
	}
}

func TestItemMv(t *testing.T) {
	h := seeded(t)
	h.withStdin("a\nb\nc\nd\n").must("item", "add", "Work", "-")
	h.must("item", "mv", "4", "--top")
	h.must("item", "mv", "1", "--bottom")
	h.must("item", "mv", "3", "--before", "4")
	h.must("item", "mv", "2", "--after", "1")
	if got := titles(t, h, "Work"); !sameOrder(got, "c", "d", "a", "b") {
		t.Errorf("order = %v", got)
	}
}

func TestItemMvRequiresAPlacement(t *testing.T) {
	h := seeded(t)
	h.must("item", "add", "Work", "a")
	h.expectExit(cli.ExitUsage, "item", "mv", "1")
	h.expectExit(cli.ExitUsage, "item", "mv", "1", "--top", "--bottom")
}

func TestItemMvAnchorFromAnotherListIsRejected(t *testing.T) {
	h := seeded(t)
	h.must("list", "add", "Home")
	h.must("item", "add", "Work", "a")
	h.must("item", "add", "Home", "b")
	h.expectExit(cli.ExitUsage, "item", "mv", "1", "--before", "2")
}

func TestItemDoneAndReopenAreIdempotent(t *testing.T) {
	h := seeded(t).terminal()
	h.must("item", "add", "Work", "a")
	if out := h.must("item", "done", "1"); out != "item 1 marked done\n" {
		t.Errorf("done = %q", out)
	}
	if out := h.must("item", "done", "1"); out != "item 1 is already done\n" {
		t.Errorf("repeat done = %q", out)
	}
	if out := h.must("item", "reopen", "1"); out != "item 1 reopened\n" {
		t.Errorf("reopen = %q", out)
	}
	if out := h.must("item", "reopen", "1"); out != "item 1 is already open\n" {
		t.Errorf("repeat reopen = %q", out)
	}
}

func TestItemDoneManyAndPipedIsSilent(t *testing.T) {
	h := seeded(t)
	h.withStdin("a\nb\n").must("item", "add", "Work", "-")
	if out := h.must("item", "done", "1", "2"); out != "" {
		t.Errorf("piped done = %q, want nothing", out)
	}
	if out := h.must("item", "ls", "Work", "--status", "done"); !strings.Contains(out, "a") || !strings.Contains(out, "b") {
		t.Errorf("done items = %q", out)
	}
}

func TestItemReopenWorksForCustomClosedStatus(t *testing.T) {
	h := seeded(t)
	h.must("status", "add", "shipped", "--category", "closed")
	h.must("item", "add", "Work", "a", "-s", "shipped")
	h.must("item", "reopen", "1")
	if out := h.must("item", "ls", "Work"); !strings.Contains(out, "1\ttodo") {
		t.Errorf("ls = %q", out)
	}
}

func TestItemSetStatus(t *testing.T) {
	h := seeded(t).terminal()
	h.must("item", "add", "Work", "a")
	if out := h.must("item", "set-status", "1", "blocked"); out != "item 1 is now blocked\n" {
		t.Errorf("set-status = %q", out)
	}
	if out := h.must("item", "set-status", "1", "blocked"); out != "item 1 already has status blocked\n" {
		t.Errorf("repeat set-status = %q", out)
	}
	h.expectExit(cli.ExitFailure, "item", "set-status", "1", "nope")
}

func TestItemEditOnlyChangesGivenFields(t *testing.T) {
	h := seeded(t)
	h.must("item", "add", "Work", "a", "-a", "sam", "-n", "keep me")
	h.must("item", "edit", "1", "--title", "renamed")
	h.must("item", "edit", "1", "-s", "in-progress")
	out := h.must("item", "show", "1")
	for _, want := range []string{"title\trenamed", "status\tin-progress", "assignee\tsam", "notes\tkeep me"} {
		if !strings.Contains(out, want) {
			t.Errorf("show lacks %q:\n%s", want, out)
		}
	}
	h.must("item", "edit", "1", "-a", "")
	if out := h.must("item", "show", "1"); !strings.Contains(out, "assignee\t\n") {
		t.Errorf("assignee not cleared:\n%s", out)
	}
	h.expectExit(cli.ExitUsage, "item", "edit", "1")
}

func TestItemEditCreatedByReplacesTheCreatorAndRecordsTheAuthor(t *testing.T) {
	h := seeded(t)
	h.must("item", "add", "Work", "a")
	h.must("--author", "mark:7", "item", "edit", "1", "--created-by", "claude:abc")
	var got map[string]any
	if err := json.Unmarshal([]byte(h.must("item", "show", "1", "--json")), &got); err != nil {
		t.Fatal(err)
	}
	if got["created_by"] != "claude:abc" || got["updated_by"] != "mark:7" {
		t.Errorf("created_by = %v, updated_by = %v; want claude:abc and mark:7", got["created_by"], got["updated_by"])
	}
	h.expectExit(cli.ExitUsage, "item", "edit", "1", "--created-by", "")
	h.expectExit(cli.ExitUsage, "item", "edit", "1", "--created-by", "two\nlines")
}

func TestItemShowTerminalAndJSON(t *testing.T) {
	h := seeded(t).terminal()
	h.must("item", "add", "Work", "a", "-n", "line one\nline two")
	out := h.must("item", "show", "1")
	for _, want := range []string{"ID:", "List:", "Work", "Title:", "Notes:       line one", "line two", "Created by:  user", "Updated by:  user"} {
		if !strings.Contains(out, want) {
			t.Errorf("show lacks %q:\n%s", want, out)
		}
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(h.must("item", "show", "1", "--json")), &got); err != nil {
		t.Fatal(err)
	}
	if got["notes"] != "line one\nline two" || got["list_id"].(float64) != 1 {
		t.Errorf("json = %v", got)
	}
	if meta, ok := got["meta"].(map[string]any); !ok || len(meta) != 0 || got["created_by"] != "user" || got["updated_by"] != "user" {
		t.Errorf("json must carry an empty meta object and the authors: %v", got)
	}
}

func TestItemShowMissingAndBadID(t *testing.T) {
	h := seeded(t)
	h.expectExit(cli.ExitFailure, "item", "show", "99")
	h.expectExit(cli.ExitUsage, "item", "show", "abc")
	if !strings.Contains(h.Err.String(), "invalid item id 'abc'") {
		t.Errorf("stderr = %q", h.Err)
	}
}

func TestItemLsFilters(t *testing.T) {
	h := seeded(t)
	h.must("item", "add", "Work", "a", "-a", "sam")
	h.must("item", "add", "Work", "b", "-s", "blocked")
	h.must("item", "add", "Work", "c", "-s", "done", "-a", "Sam")
	if got := titles(t, h, "Work", "-s", "todo", "-s", "done"); !sameOrder(got, "a", "c") {
		t.Errorf("status filter = %v", got)
	}
	if got := titles(t, h, "Work", "--status=todo,blocked"); !sameOrder(got, "a", "b") {
		t.Errorf("comma status filter = %v", got)
	}
	if got := titles(t, h, "Work", "-a", "sam"); !sameOrder(got, "a", "c") {
		t.Errorf("assignee filter = %v", got)
	}
	h.expectExit(cli.ExitFailure, "item", "ls", "Work", "-s", "nope")
}

func TestItemLsEmptyJSONIsAnArray(t *testing.T) {
	h := seeded(t)
	if out := h.must("item", "ls", "Work", "--json"); strings.TrimSpace(out) != "[]" {
		t.Errorf("json = %q", out)
	}
}

func TestItemTitleTabsAreFlattenedInTables(t *testing.T) {
	h := seeded(t)
	h.must("item", "add", "Work", "a\tb")
	if out := h.must("item", "ls", "Work"); strings.Count(out, "\t") != 3 {
		t.Errorf("tab inside a cell broke the columns: %q", out)
	}
}

func TestItemRmConfirmation(t *testing.T) {
	h := seeded(t)
	h.withStdin("a\nb\n").must("item", "add", "Work", "-")
	h.withStdin("").expectExit(cli.ExitUsage, "item", "rm", "1")
	h.must("item", "rm", "1", "2", "--yes")
	if got := titles(t, h, "Work"); len(got) != 0 {
		t.Errorf("items remain: %v", got)
	}
	h.expectExit(cli.ExitFailure, "item", "rm", "1", "-y")
}

func TestItemRmValidatesAllIDsBeforeDeleting(t *testing.T) {
	h := seeded(t)
	h.must("item", "add", "Work", "a")
	h.expectExit(cli.ExitFailure, "item", "rm", "1", "99", "-y")
	if got := titles(t, h, "Work"); len(got) != 1 {
		t.Errorf("item deleted despite a bad id: %v", got)
	}
}

func TestItemRmPromptOnTerminal(t *testing.T) {
	h := seeded(t).terminal().withStdin("yes\n")
	h.must("item", "add", "Work", "a")
	h.must("item", "rm", "1")
	if !strings.Contains(h.Err.String(), "delete 1 item? [y/N]") {
		t.Errorf("prompt = %q", h.Err)
	}
}

func TestItemRmIgnoresRepeatedIDs(t *testing.T) {
	h := seeded(t)
	h.withStdin("a\nb\n").must("item", "add", "Work", "-")
	h.withStdin("").must("item", "rm", "1", "1", "-y")
	if got := titles(t, h, "Work"); !sameOrder(got, "b") {
		t.Errorf("items after rm = %v", got)
	}
}

func TestItemAddFromStdinAddsNothingWhenALineFails(t *testing.T) {
	h := seeded(t).withStdin("ok1\n" + strings.Repeat("x", 100_000) + "\n")
	h.expectExit(cli.ExitUsage, "item", "add", "Work", "-")
	if h.Out.String() != "" {
		t.Errorf("stdout = %q, want nothing", h.Out)
	}
	if !strings.Contains(h.Err.String(), "title 2 of 2: title must be at most 500 characters; no items were added") {
		t.Errorf("stderr = %q", h.Err)
	}
	h.withStdin("")
	if got := titles(t, h, "Work"); len(got) != 0 {
		t.Errorf("items = %v", got)
	}
}

func TestAuthorFlagIsRecordedOnTheItem(t *testing.T) {
	h := seeded(t)
	var created, edited map[string]any
	if err := json.Unmarshal([]byte(h.must("--author", "claude:abc", "item", "add", "Work", "a", "--json")), &created); err != nil {
		t.Fatal(err)
	}
	if created["created_by"] != "claude:abc" || created["updated_by"] != "claude:abc" {
		t.Errorf("created = %v", created)
	}
	if err := json.Unmarshal([]byte(h.must("--author", "mark:7", "item", "edit", "1", "--title", "b", "--json")), &edited); err != nil {
		t.Fatal(err)
	}
	if edited["created_by"] != "claude:abc" || edited["updated_by"] != "mark:7" {
		t.Errorf("edited = %v", edited)
	}
	h.expectExit(cli.ExitUsage, "--author", "two\nlines", "item", "ls", "Work")
}

func metaOf(t *testing.T, raw string) map[string]string {
	t.Helper()
	var got struct {
		Meta map[string]string `json:"meta"`
	}
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatal(err)
	}
	return got.Meta
}

func TestItemMetadataFlagsSetAndRemoveSingleKeys(t *testing.T) {
	h := seeded(t)
	added := h.must("item", "add", "Work", "a", "--meta", "claude.session=abc", "--meta", "pr=12", "--json")
	if got := metaOf(t, added); len(got) != 2 || got["claude.session"] != "abc" || got["pr"] != "12" {
		t.Errorf("meta after add = %v", got)
	}
	edited := h.must("item", "edit", "1", "--meta", "pr=13", "--meta", "ci=green", "--unset-meta", "claude.session", "--json")
	if got := metaOf(t, edited); len(got) != 2 || got["pr"] != "13" || got["ci"] != "green" {
		t.Errorf("meta after edit = %v", got)
	}
	out := h.must("item", "show", "1")
	for _, want := range []string{"meta_ci\tgreen", "meta_pr\t13"} {
		if !strings.Contains(out, want) {
			t.Errorf("show lacks %q:\n%s", want, out)
		}
	}
	h.must("item", "edit", "1", "--unset-meta", "ci", "--unset-meta", "pr")
	if got := metaOf(t, h.must("item", "show", "1", "--json")); len(got) != 0 {
		t.Errorf("meta after removing every key = %v", got)
	}
}

func TestItemMetadataFlagsRejectBadInput(t *testing.T) {
	h := seeded(t)
	h.must("item", "add", "Work", "a")
	for _, args := range [][]string{
		{"item", "edit", "1", "--meta", "novalue"},
		{"item", "edit", "1", "--meta", "=v"},
		{"item", "edit", "1", "--meta", "k=1", "--unset-meta", "k"},
		{"item", "add", "Work", "b", "--meta", "novalue"},
		{"item", "edit", "1", "--meta", "Bad Key=v"},
		{"item", "edit", "1", "--meta", "k=two\nlines"},
		{"item", "add", "Work", "b", "--meta", "Bad Key=v"},
	} {
		h.expectExit(cli.ExitUsage, args...)
	}
	if got := metaOf(t, h.must("item", "show", "1", "--json")); len(got) != 0 {
		t.Errorf("a rejected edit must change nothing: %v", got)
	}
}

func TestListMetadataFlags(t *testing.T) {
	h := seeded(t)
	got := metaOf(t, h.must("list", "edit", "Work", "--meta", "mark.run=7", "--json"))
	if len(got) != 1 || got["mark.run"] != "7" {
		t.Errorf("meta after set = %v", got)
	}
	if got := metaOf(t, h.must("list", "edit", "Work", "--unset-meta", "mark.run", "--json")); len(got) != 0 {
		t.Errorf("meta after unset = %v", got)
	}
	h.expectExit(cli.ExitUsage, "list", "edit", "Work")
}
