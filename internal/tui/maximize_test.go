package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

func author(t *testing.T, raw string) domain.Author {
	t.Helper()
	a, err := domain.ParseAuthor(raw)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestMaximize_ZTogglesAndEscRestores(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("l", "z")
	if h.m.ws.maxed != 2 {
		t.Fatalf("maxed = %d, want the focused card 2", h.m.ws.maxed)
	}
	h.keys("z")
	if h.m.ws.maxed != 0 {
		t.Fatal("z must restore")
	}
	h.keys("z", "esc")
	if h.m.ws.maxed != 0 {
		t.Fatal("esc must restore")
	}
}

func TestMaximize_OnlyTheMaximizedCardIsDrawn(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("l", "z")
	h.requireText("2 Home")
	if h.contains("1 Work") || h.contains("3 Reading") {
		t.Fatalf("other cards visible while maximized:\n%s", h.screen())
	}
}

func TestMaximize_InspectorShowsTheSelectedItem(t *testing.T) {
	be := threeLists()
	be.items[0].Assignee = "alex"
	be.items[0].Notes = "Remember the milk"
	h := newHarness(t, be, nil)
	h.keys("z")
	for _, want := range []string{"STATUS", "ASSIGNEE", "UPDATED", "LIST", "@alex", "Remember the milk", "To do"} {
		h.requireText(want)
	}
	h.keys("j")
	h.requireText("No notes")
}

func TestMaximize_InspectorStatusHasNoDropdownArrow(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("z")
	row := h.line(h.rowOf("STATUS"))
	if strings.Contains(row, "▾") {
		t.Fatalf("status row has a dropdown arrow: %q", row)
	}
}

func TestMaximize_InspectorHiddenOnNarrowTerminals(t *testing.T) {
	h := newHarnessWith(t, threeLists(), harnessOpts{width: 70, height: 24})
	h.keys("z")
	if h.contains("ASSIGNEE") {
		t.Fatalf("inspector must be hidden below %d columns:\n%s", inspectorMin, h.screen())
	}
	h.requireText("w1")
}

func TestMaximize_InspectorShowsAuthorshipAndSortedMetadata(t *testing.T) {
	be := threeLists()
	be.items[0].CreatedBy = author(t, "alex")
	be.items[0].UpdatedBy = author(t, "ci-bot")
	be.items[0].Meta = domain.Meta{"ticket": "ENG-1", "branch": "main"}
	h := newHarness(t, be, nil)
	h.keys("z")
	for _, want := range []string{"CREATED BY", "alex", "UPDATED BY", "ci-bot", "META", "branch", "main", "ticket", "ENG-1"} {
		h.requireText(want)
	}
	screen := h.screen()
	if strings.Index(screen, "branch") > strings.Index(screen, "ticket") {
		t.Fatalf("metadata must be sorted by key:\n%s", screen)
	}
}

func TestMaximize_InspectorShowsOnlyTheMetadataOfTheSelectedItem(t *testing.T) {
	be := threeLists()
	be.items[0].CreatedBy = author(t, "alex")
	be.items[0].UpdatedBy = author(t, "alex")
	be.items[1].Meta = domain.Meta{"ticket": "ENG-1"}
	h := newHarness(t, be, nil)
	h.keys("z")
	h.requireText("CREATED BY")
	if h.contains("ticket") {
		t.Fatalf("metadata of another item is shown:\n%s", h.screen())
	}
	h.keys("j")
	h.requireText("ticket")
}

func TestMaximize_InspectorTruncatesAuthorshipAndMetadataAtTheMinimumWidth(t *testing.T) {
	be := threeLists()
	be.items[0].CreatedBy = author(t, "a-very-long-author-name-indeed")
	be.items[0].UpdatedBy = author(t, "ci-bot")
	be.items[0].Meta = domain.Meta{"pipeline.run.identifier.with.a.long.suffix": "build-number-123456789-and-more-and-more"}
	width := inspectorMin + 2*gridMarginX
	h := newHarnessWith(t, be, harnessOpts{width: width, height: 30})
	h.keys("z")
	for _, want := range []string{"CREATED BY", "a-very-long-author-…", "…dentifier.with.a.long.suffix ×", "build-number-123456789-and-more"} {
		h.requireText(want)
	}
	for y, line := range splitLines(h.screen()) {
		if textWidth(line) > width {
			t.Fatalf("line %d is %d columns wide, over %d: %q", y, textWidth(line), width, line)
		}
	}
}

func TestMaximize_InspectorLabelsNeverTouchTheirValues(t *testing.T) {
	for _, label := range []string{"ci.pipeline.id", "claude.session", "created by", "x"} {
		cell := labelCell(label)
		if textWidth(cell) != inspectorLabelW || !strings.HasSuffix(cell, " ") {
			t.Errorf("label cell %q is %d columns and does not end in a space", cell, textWidth(cell))
		}
	}
	be := threeLists()
	be.items[0].CreatedBy = author(t, "alex")
	h := newHarnessWith(t, be, harnessOpts{width: inspectorMin + 2*gridMarginX, height: 24})
	h.keys("z")
	h.requireText("CREATED BY alex")
}

func TestMaximize_MetadataKeyLineKeepsAGapBeforeTheRemoveButton(t *testing.T) {
	be := threeLists()
	be.items[0].Meta = domain.Meta{"claude.session.identifier.with.a.very.long.name": "7f3a91c2"}
	for _, width := range []int{inspectorMin + 2*gridMarginX, 120} {
		h := newHarnessWith(t, be, harnessOpts{width: width, height: 24})
		h.keys("z")
		line := h.line(h.rowOf("…"))
		if !strings.Contains(line, "name ×") {
			t.Fatalf("width %d: the key text must not touch the remove button: %q", width, line)
		}
	}
}

func TestMaximize_AuthorshipHiddenWithTheInspectorBelowTheMinimumWidth(t *testing.T) {
	be := threeLists()
	be.items[0].CreatedBy = author(t, "alex")
	be.items[0].Meta = domain.Meta{"ticket": "ENG-1"}
	h := newHarnessWith(t, be, harnessOpts{width: inspectorMin + 2*gridMarginX - 1, height: 24})
	h.keys("z")
	if h.contains("CREATED BY") || h.contains("ticket") {
		t.Fatalf("authorship shown without the inspector:\n%s", h.screen())
	}
}

func TestMaximize_RowsGainAnUpdatedColumn(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	h.clock = testTime.Add(3 * time.Hour)
	h.keys("z")
	if row := h.rowTextOf(be.items[0].ID); !strings.Contains(row, "3h") {
		t.Fatalf("maximized row has no updated column: %q", row)
	}
	h.requireText("3h ago")
}

func TestMaximize_InspectorSaysJustNowForFreshItems(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("z")
	h.requireText("just now")
	if h.contains("now ago") {
		t.Fatal("\"now ago\" is not a phrase")
	}
}

func TestMaximize_HeaderSpansTheInspectorColumn(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("z")
	lines := splitLines(h.screen())
	first := 1 + gridMarginY + cardPadY
	want := runeIndex(lines[first], "│")
	if want < 0 {
		t.Fatalf("header row has no inspector separator: %q", lines[first])
	}
	for i := first + 1; i < first+5; i++ {
		if got := runeIndex(lines[i], "│"); got != want {
			t.Fatalf("row %d separator at column %d, header at %d: %q", i, got, want, lines[i])
		}
	}
}

func TestMaximize_ButtonOnHeaderHoverAndDoubleClick(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	r := h.regionOf(hitCardHeader, forList(1))
	h.hoverAt(r.x+5, r.y)
	if !h.hasRegion(hitCardMaximize, forList(1)) || !h.hasRegion(hitCardHide, forList(1)) {
		t.Fatalf("maximize and hide buttons must exist on header hover")
	}
	h.clickRegion(hitCardMaximize, forList(1))
	if h.m.ws.maxed != 1 {
		t.Fatalf("maxed = %d", h.m.ws.maxed)
	}
	h.keys("esc")
	r = h.regionOf(hitCardHeader, forList(2))
	h.click(r.x+8, r.y)
	h.click(r.x+8, r.y)
	if h.m.ws.maxed != 2 {
		t.Fatalf("double click on a header must maximize, maxed = %d", h.m.ws.maxed)
	}
}

func TestMaximize_HideButtonHidesTheCard(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	r := h.regionOf(hitCardHeader, forList(2))
	h.hoverAt(r.x+5, r.y)
	h.clickRegion(hitCardHide, forList(2))
	if h.m.ws.isShown(2) {
		t.Fatal("card still shown")
	}
}

func TestMaximize_EscapeClearsFilterBeforeRestoring(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("z", "/")
	h.typeText("w2")
	h.keys("enter")
	h.keys("esc")
	if h.m.ws.maxed == 0 {
		t.Fatal("first esc must clear the filter only")
	}
	if h.m.ws.focused().filterActive() {
		t.Fatal("filter still active")
	}
	h.keys("esc")
	if h.m.ws.maxed != 0 {
		t.Fatal("second esc must restore")
	}
}

func TestMaximize_ChangesTheWindowTitleToTheList(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("l", "z")
	if got := h.m.View().WindowTitle; got != "blanc — Home" {
		t.Fatalf("title = %q", got)
	}
}

func TestMaximize_HidingTheMaximizedCardRestores(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("z", "c")
	if h.m.ws.maxed != 0 && !h.m.ws.isShown(h.m.ws.maxed.list()) {
		t.Fatalf("maxed = %d refers to a hidden card", h.m.ws.maxed)
	}
}

func TestChooser_VOpensAListWithCheckStates(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("v")
	if !h.m.ov.modals.open() {
		t.Fatal("chooser not open")
	}
	for _, want := range []string{"Work", "Home", "Reading"} {
		h.requireText(want)
	}
}

func TestChooser_SpaceTogglesAndAAndNShowHideAll(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("v", "j", "space")
	if h.m.ws.isShown(2) {
		t.Fatal("space must hide the list under the cursor")
	}
	h.keys("n")
	if len(h.m.ws.shown) != 0 {
		t.Fatalf("shown = %v", h.m.ws.shown)
	}
	h.keys("a")
	if len(h.m.ws.shown) != 3 {
		t.Fatalf("shown = %v", h.m.ws.shown)
	}
	h.keys("esc")
	if h.m.ov.modals.open() {
		t.Fatal("esc must close the chooser")
	}
}

func runeIndex(s, sub string) int {
	i := strings.Index(s, sub)
	if i < 0 {
		return -1
	}
	return len([]rune(s[:i]))
}

func TestMaximize_YellowLightRestoresTheGridInsteadOfHiding(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("z")
	if h.m.ws.maxed != 1 {
		t.Fatalf("maxed = %d", h.m.ws.maxed)
	}
	h.hoverHeader(1)
	h.clickRegion(hitCardHide, forList(1))
	if h.m.ws.maxed != 0 {
		t.Fatalf("the yellow light must restore the grid, maxed = %d", h.m.ws.maxed)
	}
	if !h.m.ws.isShown(1) {
		t.Fatal("restoring must not hide the card")
	}
}

func TestMaximize_DoubleClickOnTheYellowLightRestoresWithoutHiding(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("z")
	h.hoverHeader(1)
	r := h.regionOf(hitCardHide, forList(1))
	h.hoverAt(r.x, r.y)
	h.click(r.x, r.y)
	h.click(r.x, r.y)
	if h.m.ws.maxed != 0 || !h.m.ws.isShown(1) {
		t.Fatalf("two clicks on the yellow light of a maximized card: maxed = %d, shown = %v", h.m.ws.maxed, h.m.ws.shown)
	}
}

func TestMaximize_DoubleClickOnTheGreenLightMaximizesOnce(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.hoverHeader(1)
	r := h.regionOf(hitCardMaximize, forList(1))
	h.hoverAt(r.x, r.y)
	h.click(r.x, r.y)
	h.click(r.x, r.y)
	if h.m.ws.maxed != 1 {
		t.Fatalf("two clicks on the green light of Work: maxed = %d", h.m.ws.maxed)
	}
}
