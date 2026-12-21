package tui

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

func TestCards_HAndLMoveFocusBetweenCards(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	if h.m.ws.focus != 1 {
		t.Fatalf("initial focus = %d", h.m.ws.focus)
	}
	h.keys("l")
	if h.m.ws.focus != 2 {
		t.Fatalf("focus after l = %d, want 2", h.m.ws.focus)
	}
	h.keys("l", "l")
	if h.m.ws.focus != 3 {
		t.Fatalf("focus must stop at the last card, got %d", h.m.ws.focus)
	}
	h.keys("h")
	if h.m.ws.focus != 2 {
		t.Fatalf("focus after h = %d, want 2", h.m.ws.focus)
	}
}

func TestCards_TabAndShiftTabStillCycleCards(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("tab")
	if h.m.ws.focus != 2 {
		t.Fatalf("focus after tab = %d", h.m.ws.focus)
	}
	h.keys("shift+tab")
	if h.m.ws.focus != 1 {
		t.Fatalf("focus after shift+tab = %d", h.m.ws.focus)
	}
}

func TestCards_DigitJumpsToCard(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("3")
	if h.m.ws.focus != 3 {
		t.Fatalf("focus after 3 = %d", h.m.ws.focus)
	}
	h.clock = h.clock.Add(time.Second)
	h.keys("9")
	if h.m.ws.focus != 3 {
		t.Fatalf("jumping to a missing card must keep focus, got %d", h.m.ws.focus)
	}
}

func TestCards_ConsecutiveJumpsAfterAPauseEachJump(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("3")
	h.clock = h.clock.Add(time.Second)
	h.keys("1")
	if h.m.ws.focus != 1 {
		t.Fatalf("a second digit after a pause must jump again, focus = %d", h.m.ws.focus)
	}
	h.clock = h.clock.Add(time.Second)
	h.keys("2")
	if h.m.ws.focus != 2 {
		t.Fatalf("focus = %d", h.m.ws.focus)
	}
}

func TestCards_FastDigitsFormACountAndUndoTheJump(t *testing.T) {
	be := newFakeBackend()
	var titles []string
	for i := range 15 {
		titles = append(titles, "t"+itoa(i+1))
	}
	be.seedList("A", titles...)
	be.seedList("B", "b1")
	h := newHarness(t, be, nil)
	h.keys("1", "2", "j")
	if h.m.ws.focus != 1 {
		t.Fatalf("12j must not leave card A, focus = %d", h.m.ws.focus)
	}
	if got := h.selectedTitle(); got != "t13" {
		t.Fatalf("selected = %q, want t13", got)
	}
}

func TestCards_DigitFollowedByMotionIsACountNotAJump(t *testing.T) {
	be := newFakeBackend()
	be.seedList("A", "a1", "a2", "a3", "a4", "a5")
	be.seedList("B", "b1")
	be.seedList("C", "c1")
	h := newHarness(t, be, nil)
	h.keys("2", "j")
	if h.m.ws.focus != 1 {
		t.Fatalf("2j must move the selection inside the card, focus moved to %d", h.m.ws.focus)
	}
	if got := h.selectedTitle(); got != "a3" {
		t.Fatalf("selected = %q, want a3", got)
	}
}

func TestCards_ItemNavigationWithJK(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("j")
	if got := h.selectedTitle(); got != "w2" {
		t.Fatalf("selected = %q", got)
	}
	h.keys("k")
	if got := h.selectedTitle(); got != "w1" {
		t.Fatalf("selected = %q", got)
	}
}

func TestCards_SelectionIsRememberedPerCard(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("j", "l", "h")
	if got := h.selectedTitle(); got != "w2" {
		t.Fatalf("selection lost when leaving and returning: %q", got)
	}
}

func TestCards_HideUndoAndFocusMovesOn(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("c")
	if h.m.ws.isShown(1) || h.m.ws.focus != 2 {
		t.Fatalf("shown=%v focus=%d", h.m.ws.shown, h.m.ws.focus)
	}
	h.keys("u")
	if !slices.Equal(h.m.ws.shown, []int64{1, 2, 3}) {
		t.Fatalf("undo must restore the card at its old position, shown = %v", h.m.ws.shown)
	}
}

func TestCards_UndoRestoresInReverseOrder(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("c", "c")
	if !slices.Equal(h.m.ws.shown, []int64{3}) {
		t.Fatalf("shown = %v", h.m.ws.shown)
	}
	h.keys("u")
	if !slices.Equal(h.m.ws.shown, []int64{2, 3}) {
		t.Fatalf("shown = %v", h.m.ws.shown)
	}
	h.keys("u")
	if !slices.Equal(h.m.ws.shown, []int64{1, 2, 3}) {
		t.Fatalf("shown = %v", h.m.ws.shown)
	}
}

func TestCards_HideLastCardLeavesAnEmptyState(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("c", "c", "c")
	if len(h.m.ws.shown) != 0 {
		t.Fatalf("shown = %v", h.m.ws.shown)
	}
	h.requireText("0 of 3 shown")
	h.keys("u")
	if len(h.m.ws.shown) != 1 {
		t.Fatalf("shown = %v", h.m.ws.shown)
	}
}

func TestCards_MoveCardWithHandL(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("L")
	if !slices.Equal(h.m.ws.shown, []int64{2, 1, 3}) {
		t.Fatalf("shown after L = %v", h.m.ws.shown)
	}
	if h.m.ws.focus != 1 {
		t.Fatalf("focus must follow the moved card, got %d", h.m.ws.focus)
	}
	h.keys("H")
	if !slices.Equal(h.m.ws.shown, []int64{1, 2, 3}) {
		t.Fatalf("shown after H = %v", h.m.ws.shown)
	}
	h.keys("H")
	if !slices.Equal(h.m.ws.shown, []int64{1, 2, 3}) {
		t.Fatalf("moving the first card left must be a no-op, got %v", h.m.ws.shown)
	}
}

func TestCards_NumbersFollowTheCardOrder(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("L")
	h.requireText("1 Home")
	h.requireText("2 Work")
}

func TestCards_ShowAllAndHideAll(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.m.ctl.perform(action{Kind: actHideAll})
	h.m.refresh()
	h.requireText("0 of 3 shown")
	h.m.ctl.perform(action{Kind: actShowAll})
	h.m.refresh()
	h.requireText("3 of 3 shown")
}

func TestCards_ToggleDoneWithXAndSpace(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.keys("x")
	if be.statusOf("w1") != "done" {
		t.Fatalf("status = %q", be.statusOf("w1"))
	}
	h.keys("j", "space")
	if be.statusOf("w2") != "done" {
		t.Fatalf("status = %q", be.statusOf("w2"))
	}
	h.requireText("Work 2/2")
}

func TestCards_ToggleOnEmptyCardIsHarmless(t *testing.T) {
	be := newFakeBackend()
	be.seedList("Empty")
	h := newHarness(t, be, nil)
	h.keys("x", "s", "j", "e")
	h.requireText("No items yet")
}

func TestCards_ScrollingKeepsSelectionVisible(t *testing.T) {
	be := newFakeBackend()
	var titles []string
	for i := range 30 {
		titles = append(titles, "task "+itoa(i+1))
	}
	be.seedList("Long", titles...)
	h := newHarnessWith(t, be, harnessOpts{width: 80, height: 24})
	h.keys("G")
	h.requireText("task 30")
	h.keys("g", "g")
	h.requireText("task 1 ")
}

func TestCards_MoreIndicatorCountsHiddenRows(t *testing.T) {
	be := newFakeBackend()
	var titles []string
	for i := range 30 {
		titles = append(titles, "task "+itoa(i+1))
	}
	be.seedList("Long", titles...)
	h := newHarnessWith(t, be, harnessOpts{width: 80, height: 24})
	h.requireText("▾ 14 more")
}

func TestCards_AddItemKeyCreatesItem(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.keys("a")
	h.typeText("fresh")
	h.keys("enter")
	if !slices.Contains(be.titles(1), "fresh") {
		t.Fatalf("titles = %v", be.titles(1))
	}
	h.requireText("fresh")
}

func TestCards_EditTitleWithE(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.keys("e")
	h.keys("ctrl+u")
	h.typeText("renamed")
	h.keys("enter")
	if !slices.Contains(be.titles(1), "renamed") {
		t.Fatalf("titles = %v", be.titles(1))
	}
}

func TestCards_DeleteItemAsksForConfirmation(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.keys("d", "d")
	h.requireText("Delete")
	h.keys("enter")
	if slices.Contains(be.titles(1), "w1") {
		t.Fatalf("w1 still present: %v", be.titles(1))
	}
}

func TestCards_ReorderItemsWithShiftJK(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.keys("J")
	if got := be.titles(1); !slices.Equal(got, []string{"w2", "w1"}) {
		t.Fatalf("titles = %v", got)
	}
}

func TestCards_RenameListActsOnTheFocusedCard(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.keys("l", "r")
	h.keys("ctrl+u")
	h.typeText("Household")
	h.keys("enter")
	if be.lists[1].Name != "Household" {
		t.Fatalf("lists = %+v", be.lists)
	}
	h.requireText("2 Household")
}

func TestCards_DeleteListActsOnTheFocusedCardAfterConfirmation(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.keys("l", "X")
	h.requireText("Delete list")
	h.keys("enter")
	for _, l := range be.lists {
		if l.Name == "Home" {
			t.Fatalf("Home was not deleted: %+v", be.lists)
		}
	}
}

func TestCards_AssignListWithAt(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.keys("@")
	h.typeText("sam")
	h.keys("enter")
	if be.lists[0].Assignee != "sam" {
		t.Fatalf("assignee = %q", be.lists[0].Assignee)
	}
	h.requireText("@sam")
}

func TestCards_AssignItemWithShiftA(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.keys("A")
	h.typeText("alex")
	h.keys("enter")
	if be.items[0].Assignee != "alex" {
		t.Fatalf("assignee = %q", be.items[0].Assignee)
	}
	h.requireText("@alex")
}

// The view shows a hidden list of its own again when it changes, so these
// cases hide a list the view does not name.
func TestCards_ReshownCardShowsTheItemsChangedWhileHidden(t *testing.T) {
	cases := []struct {
		name string
		show func(h *harness)
	}{
		{"undo", func(h *harness) { h.keys("u") }},
		{"chip", func(h *harness) { h.clickRegion(hitChip, forList(2)) }},
		{"show all", func(h *harness) { h.clickRegion(hitShowAll, nil) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			be := threeLists()
			h := newHarnessWith(t, be, harnessOpts{view: ViewSpec{Lists: []string{"Work", "Reading"}}})
			h.clickRegion(hitChip, forList(2))
			h.keys("c")
			if h.m.ws.isShown(2) {
				t.Fatal("Home is still shown")
			}
			if _, err := (itemAdapter{be}).Add(context.Background(), 2, domain.PlaceBottom(), []domain.ItemDraft{{Title: "h2"}}); err != nil {
				t.Fatal(err)
			}
			h.deliver()
			tc.show(h)
			if !h.m.ws.isShown(2) {
				t.Fatal("Home is not shown again")
			}
			if got, want := rowTitlesOf(h.m.ws.cards[2]), []string{"h1", "h2"}; !slices.Equal(got, want) {
				t.Fatalf("Home rows = %v, want %v", got, want)
			}
		})
	}
}

func rowTitlesOf(cd *card) []string {
	if cd == nil {
		return nil
	}
	out := make([]string, 0, len(cd.rows))
	for _, it := range cd.rows {
		out = append(out, it.Title)
	}
	return out
}

func TestCards_LongFilterStaysInsideTheCard(t *testing.T) {
	query := strings.Repeat("abcdefghij", 5) + "XY"
	open := func(t *testing.T) *harness {
		t.Helper()
		be := newFakeBackend()
		be.seedList("Work", "alpha")
		be.seedList("Home", "one")
		h := newHarnessWith(t, be, harnessOpts{width: 100, height: 14})
		h.keys("/")
		h.typeText(query)
		return h
	}
	requireInside := func(t *testing.T, h *harness) int {
		t.Helper()
		for y, line := range splitLines(h.screen()) {
			if w := textWidth(line); w != 100 {
				t.Fatalf("row %d is %d cells wide, want 100:\n%s", y, w, h.screen())
			}
		}
		add := h.regionOf(hitAdd, forList(2))
		if got := lastCellOf(h.line(add.y), "＋ Add item"); got != add.x {
			t.Fatalf("Home's add button is drawn at column %d, its target starts at %d:\n%s", got, add.x, h.screen())
		}
		return add.y
	}

	t.Run("typing", func(t *testing.T) {
		h := open(t)
		y := requireInside(t, h)
		if line := h.line(y); !strings.Contains(line, "/…") || !strings.Contains(line, query[len(query)-12:]+"▏") {
			t.Fatalf("the field does not end with the query's last characters: %q", line)
		}
	})

	t.Run("committed", func(t *testing.T) {
		h := open(t)
		h.keys("enter")
		y := requireInside(t, h)
		if line := h.line(y); !strings.Contains(line, "/…") || !strings.Contains(line, query[len(query)-12:]+" · 0 ✕") {
			t.Fatalf("the footer does not end with the query's last characters: %q", line)
		}
		clear := h.regionOf(hitFilterClear, forList(1))
		if col := cellOf(h.line(clear.y), "✕"); col < clear.x || col >= clear.x+clear.w {
			t.Fatalf("✕ drawn at column %d, its target is %+v", col, clear)
		}
		h.click(clear.x+clear.w/2, clear.y)
		if q := h.m.ws.cards[1].query; q != "" {
			t.Fatalf("query after clicking ✕ = %q", q)
		}
	})
}

func cellOf(line, sub string) int {
	i := strings.Index(line, sub)
	if i < 0 {
		return -1
	}
	return textWidth(line[:i])
}

func lastCellOf(line, sub string) int {
	i := strings.LastIndex(line, sub)
	if i < 0 {
		return -1
	}
	return textWidth(line[:i])
}

func TestRow_HoveringAnUnassignedItemOffersToAssignIt(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	if h.contains(unassignedLabel) {
		t.Fatalf("no row is hovered, so none offers to assign:\n%s", h.screen())
	}
	id := be.items[0].ID
	row := h.rowOf("w1")
	h.hoverAt(4, row)
	if !strings.Contains(h.line(row), unassignedLabel) {
		t.Fatalf("the hovered unassigned row must say %q:\n%s", unassignedLabel, h.screen())
	}
	h.hoverAt(4, h.rowOf("w2"))
	if strings.Contains(h.line(h.rowOf("w1")), unassignedLabel) {
		t.Fatalf("a row that is no longer hovered must stop offering:\n%s", h.screen())
	}
	h.hoverAt(4, h.rowOf("w1"))
	if !h.hasRegion(hitRowAssignee, forItem(id)) {
		t.Fatal("the label must be clickable")
	}
	h.clickRegion(hitRowAssignee, forItem(id))
	if !h.m.ov.modals.open() {
		t.Fatalf("clicking the label must open the assignee dialog:\n%s", h.screen())
	}
}

func TestRow_AnAssignedItemKeepsItsAssigneeWhenHoveredAndOpensTheDialogOnClick(t *testing.T) {
	be := threeLists()
	be.items[0].Assignee = "sam"
	h := newHarness(t, be, nil)
	row := h.rowOf("w1")
	if !strings.Contains(h.line(row), "@sam") {
		t.Fatalf("the assignee must show:\n%s", h.screen())
	}
	h.hoverAt(4, row)
	line := h.line(row)
	if !strings.Contains(line, "@sam") || strings.Contains(line, unassignedLabel) {
		t.Fatalf("hovering must not replace an assignee: %q", line)
	}
	h.clickRegion(hitRowAssignee, forItem(be.items[0].ID))
	if !h.m.ov.modals.open() {
		t.Fatalf("clicking an assignee must open the assignee dialog too:\n%s", h.screen())
	}
}

func TestHeader_HoveringAnUnassignedListOffersToAssignIt(t *testing.T) {
	h := newHarnessWith(t, threeLists(), harnessOpts{width: 150, height: 30})
	id := h.m.ws.focus
	if h.contains(unassignedLabel) {
		t.Fatalf("no header is hovered, so none offers to assign:\n%s", h.screen())
	}
	header := h.regionOf(hitCardHeader, forList(id))
	h.hoverAt(header.x+header.w-3, header.y)
	if !strings.Contains(h.line(header.y), unassignedLabel) {
		t.Fatalf("the hovered unassigned list must say %q:\n%s", unassignedLabel, h.screen())
	}
	h.clickRegion(hitCardAssignee, forList(id))
	if !h.m.ov.modals.open() {
		t.Fatalf("clicking the label must open the assignee dialog:\n%s", h.screen())
	}
}

func TestHeader_AnAssignedListOpensTheDialogWhenItsAssigneeIsClicked(t *testing.T) {
	be := threeLists()
	be.lists[0].Assignee = "sam"
	h := newHarnessWith(t, be, harnessOpts{width: 150, height: 30})
	id := be.lists[0].ID
	if !h.contains("@sam") {
		t.Fatalf("the list assignee must show:\n%s", h.screen())
	}
	h.clickRegion(hitCardAssignee, forList(id))
	if !h.m.ov.modals.open() {
		t.Fatalf("clicking the assignee must open the dialog:\n%s", h.screen())
	}
}

func TestAssigneeTag_KeepsTheFirstTenColumnsAndAddsAnEllipsis(t *testing.T) {
	for name, want := range map[string]string{
		"sam":        "@sam",
		"0123456789": "@0123456789",
		"claude:ea9e625f-c713-4048-9ef3-09452373c0e3": "@claude:ea9…",
		"0123456789a": "@0123456789…",
		strings.Repeat("👨‍👩‍👧", 5) + "x": "@" + strings.Repeat("👨‍👩‍👧", 5) + "…",
		strings.Repeat("🇯🇵", 5) + "x":    "@" + strings.Repeat("🇯🇵", 5) + "…",
	} {
		if got := assigneeTag(name); got != want {
			t.Errorf("assigneeTag(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestRow_ALongAssigneeIsCutInTheRowAndTheHeader(t *testing.T) {
	be := threeLists()
	long := "claude:ea9e625f-c713-4048-9ef3-09452373c0e3"
	be.items[0].Assignee = long
	be.lists[0].Assignee = long
	h := newHarnessWith(t, be, harnessOpts{width: 150, height: 30})
	if h.contains(long) || h.contains("claude:ea9e625f") {
		t.Fatalf("the full assignee is on screen:\n%s", h.screen())
	}
	if got := strings.Count(h.screen(), "@claude:ea9…"); got < 2 {
		t.Fatalf("the cut assignee shows %d times, want it in the row and the header:\n%s", got, h.screen())
	}
}
