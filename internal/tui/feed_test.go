package tui

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

func feedTitles(h *harness) []string {
	var out []string
	for _, it := range h.m.ws.feed.card.rows {
		out = append(out, it.Title)
	}
	return out
}

func openFeedHarness(t *testing.T) (*harness, *fakeBackend) {
	t.Helper()
	be := threeLists()
	h := newHarnessWith(t, be, harnessOpts{width: 140, height: 50})
	h.keys("f")
	return h, be
}

func TestFeed_ShowsEveryListNewestFirstWithTheInspectorBesideIt(t *testing.T) {
	h, _ := openFeedHarness(t)
	if got, want := feedTitles(h), []string{"r1", "h1", "w2", "w1"}; !slices.Equal(got, want) {
		t.Fatalf("feed = %v, want %v", got, want)
	}
	for _, text := range []string{"Reading", "Home", "Work", "No notes."} {
		h.requireText(text)
	}
	if !h.m.ws.inspectorShown(feedID) {
		t.Fatalf("the inspector is not beside the feed:\n%s", h.screen())
	}
	if h.hasRegion(hitAdd, nil) || h.hasRegion(hitCardHide, nil) {
		t.Fatalf("the feed offers adding or card controls:\n%s", h.screen())
	}
}

func TestFeed_ActsOnTheItemsOwnList(t *testing.T) {
	h, be := openFeedHarness(t)
	h.keys("j", "x")
	if got := be.statusOf("h1"); got != "done" {
		t.Fatalf("status of h1 = %q, want done:\n%s", got, h.screen())
	}
	if got, want := feedTitles(h), []string{"h1", "r1", "w2", "w1"}; !slices.Equal(got, want) {
		t.Fatalf("feed after the change = %v, want %v", got, want)
	}
	if it, ok := h.m.ws.feed.card.selected(); !ok || it.Title != "h1" {
		t.Fatalf("selected = %q, want the cursor to stay on h1", it.Title)
	}
}

func TestFeed_InspectorEditSavesToTheItemsOwnList(t *testing.T) {
	h, be := openFeedHarness(t)
	h.keys("j", "e")
	if !h.m.ov.editor.active() {
		t.Fatalf("the title is not edited in the inspector:\n%s", h.screen())
	}
	h.keys("!", "enter")
	if got, want := be.titles(2), []string{"h1!"}; !slices.Equal(got, want) {
		t.Fatalf("Home = %v, want %v:\n%s", got, want, h.screen())
	}
}

func TestFeed_NeitherAddsNorReorders(t *testing.T) {
	h, be := openFeedHarness(t)
	for _, key := range []string{"a", "o", "O", "J", "K", "c", "z", "n", "l", "2"} {
		h.keys(key)
		if h.m.ov.modals.open() || h.m.ov.field.active || !h.m.ws.feedOpen() || h.m.ws.focus != feedID {
			t.Fatalf("%q changed the view:\n%s", key, h.screen())
		}
	}
	if got, want := be.titles(1), []string{"w1", "w2"}; !slices.Equal(got, want) {
		t.Fatalf("Work = %v, want %v", got, want)
	}
}

func TestFeed_ReadsHiddenListsAndCloseRestoresTheView(t *testing.T) {
	be := threeLists()
	h := newHarnessWith(t, be, harnessOpts{width: 140, height: 50, view: ViewSpec{Lists: []string{"Work"}}})
	h.clickRegion(hitFeed, nil)
	if got, want := feedTitles(h), []string{"r1", "h1", "w2", "w1"}; !slices.Equal(got, want) {
		t.Fatalf("feed = %v, want %v:\n%s", got, want, h.screen())
	}
	h.keys("esc")
	if h.m.ws.feedOpen() || h.m.ws.maxed != 0 || h.m.ws.focus != 1 || !slices.Equal(h.m.ws.shown, []int64{1}) {
		t.Fatalf("closing the feed left focus %d, maximized %d, shown %v", h.m.ws.focus, h.m.ws.maxed, h.m.ws.shown)
	}
}

func TestFeed_ShowsChangesMadeElsewhereAtTheTop(t *testing.T) {
	h, be := openFeedHarness(t)
	if _, err := (itemAdapter{be}).Add(context.Background(), 2, domain.PlaceBottom(), []domain.ItemDraft{{Title: "from elsewhere"}}); err != nil {
		t.Fatal(err)
	}
	h.deliver()
	if got, want := feedTitles(h), []string{"from elsewhere", "r1", "h1", "w2", "w1"}; !slices.Equal(got, want) {
		t.Fatalf("feed = %v, want %v:\n%s", got, want, h.screen())
	}
	h.requireText("from elsewhere")
}

func TestFeed_SetsStatusDeletesAndMovesItemsOfOtherLists(t *testing.T) {
	h, be := openFeedHarness(t)
	h.keys("j", "s", "3")
	if got := be.statusOf("h1"); got == "todo" {
		t.Fatalf("the status popover did not set a status:\n%s", h.screen())
	}
	h.keys("G", "D", "enter")
	if got, want := be.titles(1), []string{"w2"}; !slices.Equal(got, want) {
		t.Fatalf("Work after delete = %v, want %v:\n%s", got, want, h.screen())
	}
	h.keys("g", "g", "m", "enter")
	if got := be.titles(2); len(got) != 0 {
		t.Fatalf("Home after moving h1 = %v, want none:\n%s", got, h.screen())
	}
}

func TestFeed_BarButtonAtTheLeftTogglesIt(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	for _, open := range []bool{true, false, true} {
		button := h.regionOf(hitFeed, nil)
		if button.x > barLead {
			t.Fatalf("feed button at column %d, want the left end:\n%s", button.x, h.screen())
		}
		h.clickRegion(hitFeed, nil)
		if h.m.ws.feedOpen() != open {
			t.Fatalf("feed open = %v, want %v:\n%s", h.m.ws.feedOpen(), open, h.screen())
		}
	}
}

func TestFeed_AutoHideWaitsUntilItCloses(t *testing.T) {
	h := newHarnessWith(t, threeLists(), harnessOpts{width: 140, height: 50, activity: ActivitySettings{AutoHideAfterDays: 1}})
	h.keys("z", "f")
	h.clock = h.clock.Add(48 * time.Hour)
	h.send(autoHideTickMsg{})
	h.keys("f")
	if h.m.ws.maxed != 1 || !h.m.ws.isShown(1) {
		t.Fatalf("closing the feed left maximized %d, shown %v", h.m.ws.maxed, h.m.ws.shown)
	}
}

func TestFeed_AFailedReadDoesNotMakeTheSelectionFollowNewItems(t *testing.T) {
	be := threeLists()
	h := newHarnessWith(t, be, harnessOpts{width: 140, height: 50, view: ViewSpec{Lists: []string{"Work"}}})
	be.failWith = errors.New("offline")
	h.keys("f")
	be.failWith = nil
	if _, err := (itemAdapter{be}).Add(context.Background(), 1, domain.PlaceBottom(), []domain.ItemDraft{{Title: "from elsewhere"}}); err != nil {
		t.Fatal(err)
	}
	h.deliver()
	if it, ok := h.m.ws.feed.card.selected(); !ok || it.Title != "w2" {
		t.Fatalf("selected = %q, want w2 to stay selected:\n%s", it.Title, h.screen())
	}
}

func TestFeed_MovingAnItemLeavesTheSelectionOfOtherCards(t *testing.T) {
	h, _ := openFeedHarness(t)
	before := h.m.ws.cards[1].cursorID
	h.keys("j", "m", "enter")
	h.keys("f")
	if got := h.m.ws.cards[1].cursorID; got != before {
		t.Fatalf("Work's selection moved from %d to %d", before, got)
	}
}
