package tui

import (
	"context"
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

// toggleList shows or hides a list from the menu of lists.
func (h *harness) toggleList(id int64) {
	h.t.Helper()
	h.keys("v")
	for _, l := range h.m.ws.lists {
		if l.ID == id {
			break
		}
		h.keys("j")
	}
	h.keys("space", "esc")
}

func TestBar_ShowsTheListsMenuWithHowManyAreShown(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	for _, want := range []string{"Lists 3/3", "New list", "Archived (0)"} {
		if top := h.line(0); !strings.Contains(top, want) {
			t.Errorf("bar %q misses %q", top, want)
		}
	}
	h.keys("c")
	if top := h.line(0); !strings.Contains(top, "Lists 2/3") {
		t.Errorf("count not updated: %q", top)
	}
}

func TestBar_TheListsMenuShowsAndHidesCards(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.clickRegion(hitListsMenu, nil)
	h.requireText("Lists shown")
	h.keys("j", "space")
	if h.m.ws.isShown(2) {
		t.Fatalf("shown = %v", h.m.ws.shown)
	}
	h.keys("space", "esc")
	if !slices.Equal(h.m.ws.shown, []int64{1, 2, 3}) {
		t.Fatalf("a re-shown card returns to its list order, shown = %v", h.m.ws.shown)
	}
	h.keys("v", "n", "esc")
	h.requireText("Lists 0/3")
	h.keys("v", "a", "esc")
	h.requireText("Lists 3/3")
}

func TestBar_OverflowingTabsScrollAndKeepTheirControls(t *testing.T) {
	h := newHarnessWith(t, manyLists(12), harnessOpts{width: 100, height: 30})
	h.keys("z")
	top := h.line(0)
	if !strings.Contains(top, "‹ All lists") || !strings.Contains(top, "›") {
		t.Fatalf("overflowing tabs need the way back and a right scroll mark: %q", top)
	}
	if got := ansi.StringWidth(top); got != 100 {
		t.Fatalf("bar width = %d, want 100", got)
	}
	r := h.regionOf(hitChipScroll, func(t hitTarget) bool { return t.index > 0 })
	h.click(r.x, r.y)
	if h.m.ws.chipOff == 0 {
		t.Fatal("clicking the right scroll mark must scroll the tabs")
	}
}

func TestBar_FocusingAnOffscreenTabRevealsIt(t *testing.T) {
	h := newHarnessWith(t, manyLists(12), harnessOpts{width: 100, height: 30})
	h.keys("z")
	if h.hasRegion(hitTab, forList(9)) {
		t.Fatal("precondition: tab 9 must start off screen")
	}
	h.keys("9")
	if h.m.ws.chipOff == 0 || !h.hasRegion(hitTab, forList(9)) {
		t.Fatalf("the bar did not scroll to tab 9, offset %d: %q", h.m.ws.chipOff, h.line(0))
	}
}

func TestBar_TheMenuCountsListsCreatedElsewhere(t *testing.T) {
	be := threeLists()
	h := newHarnessWith(t, be, harnessOpts{view: ViewSpec{Lists: []string{"Work"}}})
	if _, err := be.Create(context.Background(), "Garden", ""); err != nil {
		t.Fatal(err)
	}
	h.deliver()
	h.requireText("Lists 1/4")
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
	if strings.Contains(top, "New list") || strings.Contains(top, "Lists ") {
		t.Fatalf("maximized bar keeps the grid's controls: %q", top)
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
	for _, want := range []string{"＋", "L 3/3"} {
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
	h.keys("z")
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
		case hitListsMenu:
			if !strings.Contains(drawn, "/") {
				t.Fatalf("lists menu target %+v covers %q in %q", r.area, drawn, top)
			}
		}
	}
}

func TestBar_KeepsEveryButtonAtEveryWidth(t *testing.T) {
	for _, archived := range []int{0, 10, 100} {
		h := newHarnessWith(t, withArchived(manyLists(12), archived), harnessOpts{width: 130, height: 20})
		for _, editing := range []bool{false, true} {
			if editing {
				h.keys("n")
			}
			for width := minScreenWidth; width <= 130; width++ {
				h.send(tea.WindowSizeMsg{Width: width, Height: 20})
				requireBarFits(t, h, width)
				kinds := []hitKind{hitListsMenu, hitArchived}
				if width >= 89 && !editing {
					kinds = append(kinds, hitInspectorToggle)
				}
				if !editing {
					kinds = append(kinds, hitBoard)
				}
				for _, kind := range kinds {
					if !h.hasRegion(kind, nil) {
						t.Fatalf("button %d is missing on %d columns: %q", kind, width, h.line(0))
					}
				}
			}
		}
	}
}

func TestBar_ArchivedChipStaysWithNoLists(t *testing.T) {
	h := newHarnessWith(t, withArchived(newFakeBackend(), 2), harnessOpts{width: minScreenWidth, height: 12})
	requireBarFits(t, h, minScreenWidth)
	if !h.hasRegion(hitArchived, nil) {
		t.Fatalf("the Archived chip stays with no lists: %q", h.line(0))
	}
}
