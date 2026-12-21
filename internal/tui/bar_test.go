package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/zion-off/blanc/internal/domain"
)

func manyLists(n int) *fakeBackend {
	be := newFakeBackend()
	for i := range n {
		be.seedList("A rather long list name "+itoa(i+1), "item")
	}
	return be
}

func TestBar_ShowsOneChipPerListWithCounts(t *testing.T) {
	be := threeLists()
	be.items[0].Status = domain.StatusDone
	h := newHarness(t, be, nil)
	top := h.line(0)
	for _, want := range []string{"Work 1/2", "Home 0/1", "Reading 0/1", "New list", "3 of 3 shown", "Show all", "Hide all"} {
		if !strings.Contains(top, want) {
			t.Errorf("bar %q misses %q", top, want)
		}
	}
}

func TestBar_ClickingAChipTogglesTheCard(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.clickRegion(hitChip, forList(2))
	if h.m.ws.isShown(2) {
		t.Fatalf("shown = %v", h.m.ws.shown)
	}
	h.requireText("2 of 3 shown")
	h.clickRegion(hitChip, forList(2))
	if !h.m.ws.isShown(2) {
		t.Fatalf("shown = %v", h.m.ws.shown)
	}
	if !slices.Equal(h.m.ws.shown, []int64{1, 2, 3}) {
		t.Fatalf("a re-shown card returns to its list order, shown = %v", h.m.ws.shown)
	}
}

func TestBar_ShowAllAndHideAllButtons(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.clickRegion(hitHideAll, nil)
	h.requireText("0 of 3 shown")
	h.clickRegion(hitShowAll, nil)
	h.requireText("3 of 3 shown")
}

func TestBar_OverflowKeepsRightSideAndNewListChipFixed(t *testing.T) {
	h := newHarnessWith(t, manyLists(12), harnessOpts{width: 100, height: 30})
	top := h.line(0)
	for _, want := range []string{"New list", "12 of 12 shown", "Show all", "Hide all"} {
		if !strings.Contains(top, want) {
			t.Fatalf("bar lost %q while overflowing: %q", want, top)
		}
	}
	if !strings.Contains(top, "›") {
		t.Fatalf("overflowing chips need a right scroll mark: %q", top)
	}
	if strings.Contains(top, "‹") {
		t.Fatalf("no left scroll mark expected at offset 0: %q", top)
	}
	if got := ansi.StringWidth(top); got != 100 {
		t.Fatalf("bar width = %d, want 100", got)
	}
}

func TestBar_WheelScrollsChipsHorizontally(t *testing.T) {
	h := newHarnessWith(t, manyLists(12), harnessOpts{width: 100, height: 30})
	r := h.regionOf(hitChipScroll, func(t hitTarget) bool { return t.index > 0 })
	h.click(r.x, r.y)
	if h.m.ws.chipOff == 0 {
		t.Fatal("clicking the right scroll mark must scroll the chips")
	}
	if !strings.Contains(h.line(0), "‹") {
		t.Fatalf("a left mark must appear after scrolling: %q", h.line(0))
	}
	h.requireText("New list")
}

func TestBar_FocusingAHiddenOffscreenChipRevealsIt(t *testing.T) {
	h := newHarnessWith(t, manyLists(12), harnessOpts{width: 100, height: 30})
	if h.hasRegion(hitChip, forList(9)) {
		t.Fatal("precondition: chip 9 must start off screen")
	}
	h.keys("9")
	if h.m.ws.chipOff == 0 {
		t.Fatalf("chip bar did not scroll to reveal card 9, offset %d", h.m.ws.chipOff)
	}
	chip := h.regionOf(hitChip, forList(9))
	track := h.regionOf(hitChipScroll, func(t hitTarget) bool { return t.index > 0 })
	if chip.x < 0 || chip.x+chip.w > track.x+track.w {
		t.Fatalf("focused list chip %+v outside the visible track:\n%s", chip, h.line(0))
	}
}

func TestBar_HiddenChipsAreDimmedNotRemoved(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("c")
	if !strings.Contains(h.line(0), "Work 0/2") {
		t.Fatalf("hidden list chip must stay with counts in all views: %q", h.line(0))
	}
	if !strings.Contains(h.line(0), "2 of 3 shown") {
		t.Fatalf("summary not updated: %q", h.line(0))
	}
}

func TestBar_ExplicitViewHiddenChipsHaveNoCounts(t *testing.T) {
	h := newHarnessWith(t, threeLists(), harnessOpts{view: ViewSpec{Lists: []string{"Work"}}})
	top := h.line(0)
	if !strings.Contains(top, "Work 0/2") {
		t.Fatalf("shown chip keeps counts: %q", top)
	}
	if strings.Contains(top, "Home 0/1") || !strings.Contains(top, "Home") {
		t.Fatalf("hidden chip in an explicit view shows name only: %q", top)
	}
}

func TestBar_AnExplicitViewsOwnHiddenListKeepsItsCounts(t *testing.T) {
	h := newHarnessWith(t, threeLists(), harnessOpts{view: ViewSpec{Lists: []string{"Work", "Home"}}})
	h.keys("2", "c")
	top := h.line(0)
	if !strings.Contains(top, "Home 0/1") {
		t.Fatalf("the hidden chip of a list the view names lost its counts: %q", top)
	}
	if strings.Contains(top, "Reading 0/1") || !strings.Contains(top, "Reading") {
		t.Fatalf("the chip of a list outside the view shows its name only: %q", top)
	}
}

func TestBar_NewChipsAppearWhenListsAreCreatedElsewhere(t *testing.T) {
	be := threeLists()
	h := newHarnessWith(t, be, harnessOpts{view: ViewSpec{Lists: []string{"Work"}}})
	if _, err := be.Create(context.Background(), "Garden", ""); err != nil {
		t.Fatal(err)
	}
	h.deliver()
	h.requireText("Garden")
	if !slices.Equal(h.m.ws.shown, []int64{1}) {
		t.Fatalf("shown = %v", h.m.ws.shown)
	}
}

func TestBar_MaximizedShowsBackAndTabs(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.keys("z")
	top := h.line(0)
	if !strings.Contains(top, "‹ All lists") || !strings.Contains(top, "Work 0/2") || !strings.Contains(top, "Home 0/1") {
		t.Fatalf("maximized bar = %q", top)
	}
	if strings.Contains(top, "New list") || strings.Contains(top, "Show all") {
		t.Fatalf("maximized bar keeps chip-mode controls: %q", top)
	}
	h.clickRegion(hitTab, forList(2))
	if h.m.ws.maxed != 2 {
		t.Fatalf("clicking a tab must switch the maximized list, maxed = %d", h.m.ws.maxed)
	}
	h.clickRegion(hitBack, nil)
	if h.m.ws.maxed != 0 {
		t.Fatalf("‹ All lists must restore the grid, maxed = %d", h.m.ws.maxed)
	}
}

func TestBar_CompactModeOnNarrowTerminals(t *testing.T) {
	h := newHarnessWith(t, threeLists(), harnessOpts{width: 50, height: 20})
	top := h.line(0)
	if strings.Contains(top, "New list") {
		t.Fatalf("compact bar keeps long labels: %q", top)
	}
	for _, want := range []string{"＋", "Show all", "Hide all"} {
		if !strings.Contains(top, want) {
			t.Fatalf("compact bar misses %q: %q", want, top)
		}
	}
	h.clickRegion(hitNewList, nil)
	if !h.m.ov.field.active {
		t.Fatal("the compact new list chip must still open the field")
	}
}

func TestBar_ScrollMarksAreWideAndReactToHover(t *testing.T) {
	h := newHarnessWith(t, manyLists(12), harnessOpts{width: 100, height: 30})
	right := h.regionOf(hitChipScroll, func(t hitTarget) bool { return t.index > 0 })
	if right.w < barScrollMark {
		t.Fatalf("the scroll mark target is %d wide, want at least %d", right.w, barScrollMark)
	}
	before := splitLines(h.m.frame)[0]
	h.hoverAt(right.x, right.y)
	if after := splitLines(h.m.frame)[0]; after == before {
		t.Fatal("hovering a scroll mark must change how it is drawn")
	}
	h.hoverAt(right.x+right.w-1, right.y)
	h.click(right.x+right.w-1, right.y)
	if h.m.ws.chipOff == 0 {
		t.Fatal("clicking the far edge of the mark must scroll")
	}
	left := h.regionOf(hitChipScroll, func(t hitTarget) bool { return t.index < 0 })
	if left.w < barScrollMark {
		t.Fatalf("the left scroll mark target is %d wide", left.w)
	}
	h.click(left.x+left.w-1, left.y)
	if h.m.ws.chipOff != 0 {
		t.Fatalf("clicking the left mark must scroll back, chipOff = %d", h.m.ws.chipOff)
	}
}

func withArchived(be *fakeBackend, n int) *fakeBackend {
	for i := range n {
		l := be.seedList("Old " + itoa(i+1))
		be.lists[len(be.lists)-1].SetArchived(true, domain.UserAuthor, l.UpdatedAt)
	}
	return be
}

func requireBarFits(t *testing.T, h *harness, width int) {
	t.Helper()
	top := h.line(0)
	if got := ansi.StringWidth(top); got != width {
		t.Fatalf("bar draws %d cells in a %d-column terminal: %q", got, width, top)
	}
	for _, r := range h.m.hits.regions {
		if r.area.y != 0 {
			continue
		}
		if r.area.x < 0 || r.area.x+r.area.w > width {
			t.Fatalf("hit target %+v of kind %d sits outside the %d-column bar", r.area, r.target.kind, width)
		}
		drawn := ansi.Cut(top, r.area.x, r.area.x+r.area.w)
		switch r.target.kind {
		case hitChipScroll:
			if !strings.ContainsAny(drawn, "‹›") {
				t.Fatalf("scroll mark target %+v covers %q, not a mark, in %q", r.area, drawn, top)
			}
		case hitHideAll:
			if drawn != "Hide all" {
				t.Fatalf("Hide all target covers %q in %q", drawn, top)
			}
		}
	}
	if !strings.HasSuffix(top, "Hide all ") {
		t.Fatalf("Hide all is cut off: %q", top)
	}
}

func TestBar_ArchivedChipLeavesRoomForListChips(t *testing.T) {
	cases := []struct {
		width, lists, archived int
	}{
		{56, 3, 0}, {57, 3, 0}, {58, 3, 0},
		{72, 12, 0}, {73, 12, 0}, {74, 12, 0},
		{56, 3, 10}, {56, 3, 100},
	}
	for _, c := range cases {
		t.Run(fmt.Sprintf("%dcols_%dlists_%darchived", c.width, c.lists, c.archived), func(t *testing.T) {
			be := threeLists()
			if c.lists != 3 {
				be = manyLists(c.lists)
			}
			h := newHarnessWith(t, withArchived(be, c.archived), harnessOpts{width: c.width, height: 20})
			requireBarFits(t, h, c.width)
			if !h.hasRegion(hitChip, forList(1)) || h.regionOf(hitChip, forList(1)).w < 8 {
				t.Fatalf("the list chips have no room: %q", h.line(0))
			}
		})
	}
}

func TestBar_ScrollMarkTargetsSitOnTheDrawnMarksAtEveryWidth(t *testing.T) {
	for _, archived := range []int{0, 10, 100} {
		h := newHarnessWith(t, withArchived(manyLists(12), archived), harnessOpts{width: 130, height: 20})
		for _, editing := range []bool{false, true} {
			if editing {
				h.keys("n")
			}
			for width := minScreenWidth; width <= 130; width++ {
				h.send(tea.WindowSizeMsg{Width: width, Height: 20})
				requireBarFits(t, h, width)
			}
		}
	}
}

func TestBar_ArchivedChipStaysWhenTheListChipsFit(t *testing.T) {
	h := newHarnessWith(t, withArchived(newFakeBackend(), 2), harnessOpts{width: minScreenWidth, height: 12})
	requireBarFits(t, h, minScreenWidth)
	if !h.hasRegion(hitArchived, nil) {
		t.Fatalf("with no list chips to make room for, the Archived chip stays: %q", h.line(0))
	}
}
