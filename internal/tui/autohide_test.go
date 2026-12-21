package tui

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

var hideAfterADay = ActivitySettings{Show: true, LiveWithin: 10 * time.Minute, AutoHideAfterDays: 1}

func TestLatest_ReturnsTheLatestTimeAndZeroForNone(t *testing.T) {
	a, b := testTime, testTime.Add(time.Hour)
	if got := latest(a, time.Time{}, b); !got.Equal(b) {
		t.Errorf("latest = %v, want %v", got, b)
	}
	if got := latest(); !got.IsZero() {
		t.Errorf("latest of nothing = %v, want zero", got)
	}
}

func TestChangedLists_NamesTheListsAChangeIsActivityOf(t *testing.T) {
	item := domain.Item{ID: 9, ListID: 2}
	cases := []struct {
		name   string
		change domain.Change
		want   []int64
	}{
		{"list updated", domain.Change{Entity: domain.EntityList, Op: domain.OpUpdated, ListID: 3}, []int64{3}},
		{"list deleted", domain.Change{Entity: domain.EntityList, Op: domain.OpDeleted, ListID: 3}, nil},
		{"item created", domain.Change{Entity: domain.EntityItem, Op: domain.OpCreated, ListID: 2, Item: &item}, []int64{2}},
		{"item deleted", domain.Change{Entity: domain.EntityItem, Op: domain.OpDeleted, ListID: 2, Ref: "9"}, []int64{2}},
		{"item moved", domain.Change{Entity: domain.EntityItem, Op: domain.OpUpdated, ListID: 2, PreviousListID: 1, Item: &item}, []int64{2, 1}},
		{"status", domain.Change{Entity: domain.EntityStatus, Op: domain.OpCreated}, nil},
		{"resync", domain.Change{Op: domain.OpResync}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := changedLists(tc.change); !slices.Equal(got, tc.want) {
				t.Errorf("lists = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAutoHider_HidesAListOnceForEachQuietSpell(t *testing.T) {
	a := newAutoHider(1, &fakePrefs{}, discardLog())
	quiet := listActivity{id: 1, last: testTime}
	busy := listActivity{id: 2, last: testTime.Add(12 * time.Hour)}
	now := testTime.Add(25 * time.Hour)
	if got := a.due([]listActivity{quiet, busy}, now); !slices.Equal(got, []int64{1}) {
		t.Fatalf("due = %v, want only the list idle for a day", got)
	}
	if got := a.due([]listActivity{quiet, busy}, now.Add(time.Hour)); len(got) != 0 {
		t.Fatalf("due again = %v, want nothing for the same quiet spell", got)
	}
	quiet.last = now
	if got := a.due([]listActivity{quiet}, now.Add(23*time.Hour)); len(got) != 0 {
		t.Fatalf("due after new activity = %v, want nothing before a day passes", got)
	}
	if got := a.due([]listActivity{quiet}, now.Add(day)); !slices.Equal(got, []int64{1}) {
		t.Fatalf("due a day after new activity = %v, want [1]", got)
	}
}

func TestAutoHider_SkipsListsSwitchedOffAndEverythingAtZeroDays(t *testing.T) {
	idle := []listActivity{{id: 1, last: testTime}, {id: 2, last: testTime}}
	now := testTime.Add(30 * day)
	a := newAutoHider(1, &fakePrefs{off: []int64{2}}, discardLog())
	if got := a.due(idle, now); !slices.Equal(got, []int64{1}) {
		t.Fatalf("due = %v, want only the list with auto-hide on", got)
	}
	if got := newAutoHider(0, &fakePrefs{}, discardLog()).due(idle, now); len(got) != 0 {
		t.Fatalf("due with auto-hide off = %v, want nothing", got)
	}
}

func TestAutoHider_AHugeNumberOfDaysHidesNothingSoon(t *testing.T) {
	a := newAutoHider(1<<40, &fakePrefs{}, discardLog())
	if got := a.due([]listActivity{{id: 1, last: testTime}}, testTime.Add(50*365*day)); len(got) != 0 {
		t.Fatalf("due = %v, want nothing", got)
	}
}

func TestAutoHider_ToggleRemembersTheSwitchAndAListSwitchedOnStaysUntilItGoesQuietAgain(t *testing.T) {
	prefs := &fakePrefs{}
	a := newAutoHider(1, prefs, discardLog())
	if a.toggle(4, testTime) {
		t.Fatal("the first toggle switched auto-hide on")
	}
	if !slices.Equal(prefs.off, []int64{4}) {
		t.Fatalf("saved off = %v, want [4]", prefs.off)
	}
	now := testTime.Add(3 * day)
	if !a.toggle(4, testTime) || len(prefs.off) != 0 {
		t.Fatalf("the second toggle did not switch auto-hide on; saved off = %v", prefs.off)
	}
	if got := a.due([]listActivity{{id: 4, last: testTime}}, now); len(got) != 0 {
		t.Fatalf("due right after switching on = %v, want nothing", got)
	}
}

// aged makes a list and its items look last changed d before the test time.
func aged(be *fakeBackend, listID int64, d time.Duration) *fakeBackend {
	for i := range be.lists {
		if be.lists[i].ID == listID {
			be.lists[i].UpdatedAt = testTime.Add(-d)
			be.lists[i].ActivityAt = testTime.Add(-d)
		}
	}
	for i := range be.items {
		if be.items[i].ListID == listID {
			be.items[i].UpdatedAt = testTime.Add(-d)
		}
	}
	return be
}

// tickAutoHideAt runs the check for quiet lists as if it came after the
// test time.
func (h *harness) tickAutoHideAt(after time.Duration) {
	h.t.Helper()
	h.clock = testTime.Add(after)
	h.send(autoHideTickMsg{})
}

func autoHideHarness(t *testing.T, be *fakeBackend, o harnessOpts) *harness {
	t.Helper()
	if o.activity == (ActivitySettings{}) {
		o.activity = hideAfterADay
	}
	o.width, o.height = 150, 36
	return newHarnessWith(t, be, o)
}

func TestAutoHide_TheListsActivityTimeCountsEvenWhenItsRecordsAreOlder(t *testing.T) {
	be := aged(threeLists(), 2, 2*day)
	be.lists[1].ActivityAt = testTime.Add(-time.Hour)
	h := autoHideHarness(t, be, harnessOpts{})
	if !h.m.ws.isShown(2) {
		t.Fatal("Home was hidden although its activity time is an hour ago")
	}
}

func TestAutoHide_AListIdleForLongerThanTheDaysStartsHiddenWithItsChipDimmed(t *testing.T) {
	h := autoHideHarness(t, aged(threeLists(), 2, 2*day), harnessOpts{})
	if !slices.Equal(idsOf(h), []int64{1, 3}) {
		t.Fatalf("shown = %v, want Home hidden", idsOf(h))
	}
	if got, want := h.foregroundAt("Home"), foreground(h.m.th, h.m.th.faint); got != want {
		t.Fatalf("Home chip color = %s, want the dimmed %s", got, want)
	}
}

func TestAutoHide_HidesAListOnTheTickOnceItHasBeenIdleLongEnough(t *testing.T) {
	h := autoHideHarness(t, threeLists(), harnessOpts{})
	h.tickAutoHideAt(23 * time.Hour)
	if len(idsOf(h)) != 3 {
		t.Fatalf("shown = %v before a day passed", idsOf(h))
	}
	h.tickAutoHideAt(day)
	if len(idsOf(h)) != 0 {
		t.Fatalf("shown = %v a day later, want every card hidden", idsOf(h))
	}
}

func TestAutoHide_AnyChangeShowsAHiddenListAgainWithItsItems(t *testing.T) {
	cases := []struct {
		name   string
		hide   func(h *harness)
		change func(be *fakeBackend) error
	}{
		{"auto-hidden, item added", func(h *harness) { h.tickAutoHideAt(2 * day) }, func(be *fakeBackend) error {
			_, err := (itemAdapter{be}).Add(context.Background(), 2, domain.PlaceBottom(), []domain.ItemDraft{{Title: "h2"}})
			return err
		}},
		{"hidden by hand, item deleted", func(h *harness) { h.keys("2", "c") }, func(be *fakeBackend) error {
			return (itemAdapter{be}).Delete(context.Background(), []domain.Item{be.items[2]})
		}},
		{"hidden by hand, list renamed", func(h *harness) { h.keys("2", "c") }, func(be *fakeBackend) error {
			_, err := (listAdapter{be}).Update(context.Background(), be.lists[1], domain.ListPatch{Name: new("House")})
			return err
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			be := threeLists()
			h := autoHideHarness(t, be, harnessOpts{})
			tc.hide(h)
			if h.m.ws.isShown(2) {
				t.Fatal("Home is still shown")
			}
			if err := tc.change(be); err != nil {
				t.Fatal(err)
			}
			h.deliver()
			if !h.m.ws.isShown(2) {
				t.Fatal("Home stayed hidden after a change")
			}
			if got, want := rowTitlesOf(h.m.ws.cards[2]), be.titles(2); !slices.Equal(got, want) {
				t.Fatalf("Home rows = %v, want %v", got, want)
			}
		})
	}
}

func TestAutoHide_AChangeKeepsTheListShownForAnotherDay(t *testing.T) {
	be := threeLists()
	h := autoHideHarness(t, be, harnessOpts{})
	h.tickAutoHideAt(2 * day)
	if err := (itemAdapter{be}).Delete(context.Background(), []domain.Item{be.items[2]}); err != nil {
		t.Fatal(err)
	}
	h.deliver()
	h.tickAutoHideAt(2*day + 23*time.Hour)
	if !h.m.ws.isShown(2) {
		t.Fatal("Home was hidden again less than a day after an item of it was deleted")
	}
	h.tickAutoHideAt(3 * day)
	if h.m.ws.isShown(2) {
		t.Fatal("Home stayed shown a day after its last change")
	}
}

func TestAutoHide_ACardShownAgainByHandStaysUntilItsListGoesQuietAgain(t *testing.T) {
	h := autoHideHarness(t, aged(threeLists(), 2, 2*day), harnessOpts{})
	h.clickRegion(hitChip, forList(2))
	h.tickAutoHideAt(time.Hour)
	if !h.m.ws.isShown(2) {
		t.Fatal("Home was hidden again right after it was shown by hand")
	}
}

func TestAutoHide_TheSwitchKeepsAQuietListShownAndIsRememberedAcrossRuns(t *testing.T) {
	prefs := &fakePrefs{}
	h := autoHideHarness(t, threeLists(), harnessOpts{prefs: prefs})
	h.keys("2", "C")
	h.requireText("“Home” stays shown when it is quiet.")
	h.tickAutoHideAt(2 * day)
	if !slices.Equal(idsOf(h), []int64{2}) {
		t.Fatalf("shown = %v, want only Home, whose auto-hide is off", idsOf(h))
	}
	if !slices.Equal(prefs.off, []int64{2}) {
		t.Fatalf("saved off = %v, want [2]", prefs.off)
	}
	again := autoHideHarness(t, aged(threeLists(), 2, 2*day), harnessOpts{prefs: prefs})
	if !again.m.ws.isShown(2) {
		t.Fatal("Home was hidden after a restart although its auto-hide is off")
	}
}

func TestAutoHide_SwitchingItBackOnLeavesTheCardUntilItsListGoesQuietAgain(t *testing.T) {
	h := autoHideHarness(t, aged(threeLists(), 2, 2*day), harnessOpts{prefs: &fakePrefs{off: []int64{2}}})
	h.keys("2", "C")
	h.requireText("“Home” hides after a day without changes.")
	h.tickAutoHideAt(time.Minute)
	if !h.m.ws.isShown(2) {
		t.Fatal("Home vanished as soon as its auto-hide was switched on")
	}
}

func TestAutoHide_AtZeroDaysHidesNothingAndTheSwitchSaysSo(t *testing.T) {
	off := hideAfterADay
	off.AutoHideAfterDays = 0
	prefs := &fakePrefs{}
	h := autoHideHarness(t, aged(threeLists(), 2, 30*day), harnessOpts{activity: off, prefs: prefs})
	if !h.m.ws.isShown(2) {
		t.Fatal("a list was hidden with auto-hide off")
	}
	h.keys("C")
	h.requireText("Auto-hide is off in your configuration.")
	if len(prefs.off) != 0 {
		t.Fatalf("saved off = %v, want nothing", prefs.off)
	}
}

func TestAutoHide_TheMaximizedCardAndItsEditorStayUntilTheCardIsRestored(t *testing.T) {
	h := autoHideHarness(t, threeLists(), harnessOpts{})
	h.keys("z", "e")
	h.typeText(" typed")
	h.tickAutoHideAt(2 * day)
	if h.m.ws.maxed != 1 || !slices.Equal(idsOf(h), []int64{1}) {
		t.Fatalf("maximized = %d, shown = %v; want Work kept maximized and the other cards hidden", h.m.ws.maxed, idsOf(h))
	}
	if !h.m.ov.editor.active() || h.m.ov.editor.s.widget.value() != "w1 typed" {
		t.Fatal("the edit in progress on the maximized card was thrown away")
	}
	h.keys("esc", "z")
	h.tickAutoHideAt(2*day + time.Minute)
	if len(idsOf(h)) != 0 {
		t.Fatalf("shown = %v, want Work hidden once it is no longer maximized", idsOf(h))
	}
}

func TestAutoHide_AQuietListANamedViewMaximizesStartsMaximized(t *testing.T) {
	view := ViewSpec{Lists: []string{"Work", "Home"}, Maximized: "Home"}
	h := autoHideHarness(t, aged(threeLists(), 2, 2*day), harnessOpts{view: view})
	if h.m.ws.maxed != 2 || !h.m.ws.isShown(2) {
		t.Fatalf("maximized = %d, shown = %v; want Home shown maximized", h.m.ws.maxed, idsOf(h))
	}
}

func TestAutoHide_HidingWaitsWhileADialogIsOpen(t *testing.T) {
	h := autoHideHarness(t, threeLists(), harnessOpts{})
	h.keys("2", "r")
	h.tickAutoHideAt(2 * day)
	if !h.m.ov.modals.open() || len(idsOf(h)) != 3 {
		t.Fatalf("dialog open = %v, shown = %v; want every card kept while the dialog is open", h.m.ov.modals.open(), idsOf(h))
	}
	h.keys("esc")
	h.tickAutoHideAt(2*day + time.Minute)
	if len(idsOf(h)) != 0 {
		t.Fatalf("shown = %v, want every card hidden once the dialog closed", idsOf(h))
	}
}

func TestAutoHide_InANamedViewOnlyItsOwnListsComeBack(t *testing.T) {
	be := threeLists()
	h := autoHideHarness(t, be, harnessOpts{view: ViewSpec{Lists: []string{"Work", "Home"}}})
	h.tickAutoHideAt(2 * day)
	if _, err := (listAdapter{be}).Update(context.Background(), be.lists[1], domain.ListPatch{Name: new("House")}); err != nil {
		t.Fatal(err)
	}
	if _, err := (listAdapter{be}).Update(context.Background(), be.lists[2], domain.ListPatch{Name: new("Books")}); err != nil {
		t.Fatal(err)
	}
	h.deliver()
	if !slices.Equal(idsOf(h), []int64{2}) {
		t.Fatalf("shown = %v, want only the view's own list that changed", idsOf(h))
	}
	if got := h.sub.lastScope().ListIDs; !slices.Equal(got, []int64{1, 2}) {
		t.Fatalf("scope = %v, want the view's lists [1 2] while they are hidden", got)
	}
}

func TestAutoHide_HidesQuietListsWhenTheActivityIsNotShown(t *testing.T) {
	h := autoHideHarness(t, threeLists(), harnessOpts{activity: ActivitySettings{AutoHideAfterDays: 1}})
	h.tickAutoHideAt(2 * day)
	if len(idsOf(h)) != 0 {
		t.Fatalf("shown = %v, want every card hidden with the activity not shown", idsOf(h))
	}
}

func TestAutoHide_ForgetsTheActivityOfADeletedList(t *testing.T) {
	be := threeLists()
	h := autoHideHarness(t, be, harnessOpts{})
	h.tickAutoHideAt(2 * day)
	if _, err := (listAdapter{be}).Update(context.Background(), be.lists[1], domain.ListPatch{Name: new("House")}); err != nil {
		t.Fatal(err)
	}
	h.deliver()
	if err := (listAdapter{be}).Delete(context.Background(), be.lists[1]); err != nil {
		t.Fatal(err)
	}
	h.deliver()
	if _, heard := h.m.ws.heard[2]; heard {
		t.Error("the arrival time of the deleted list's last change was kept")
	}
	if _, settled := h.m.ctl.autoHide.settled[2]; settled {
		t.Error("the time the deleted list was found idle was kept")
	}
}

func TestActivity_TheFooterCountsTheArrivalOfAnItemDeletion(t *testing.T) {
	be := threeLists()
	h := activityHarness(t, liveActivity, 36, be)
	h.clock = testTime.Add(time.Hour)
	if err := (itemAdapter{be}).Delete(context.Background(), []domain.Item{be.items[0]}); err != nil {
		t.Fatal(err)
	}
	h.deliver()
	h.tickActivityAt(time.Hour + 2*time.Minute)
	h.requireText("Updated 2m ago")
}
