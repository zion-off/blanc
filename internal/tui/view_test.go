package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/zion-off/blanc/internal/domain"
)

func threeLists() *fakeBackend {
	be := newFakeBackend()
	be.seedList("Work", "w1", "w2")
	be.seedList("Home", "h1")
	be.seedList("Reading", "r1")
	return be
}

func idsOf(h *harness) []int64 { return slices.Clone(h.m.ws.shown) }

func TestResolveView_AllFollowsTheStore(t *testing.T) {
	be := threeLists()
	got := resolveView(ViewSpec{All: true}, summariesOf(be), discardLog())
	if !got.follow || !slices.Equal(got.ids, []int64{1, 2, 3}) || got.maxID != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestResolveView_EmptySpecMeansAll(t *testing.T) {
	be := threeLists()
	got := resolveView(ViewSpec{}, summariesOf(be), discardLog())
	if !got.follow || len(got.ids) != 3 {
		t.Fatalf("got %+v", got)
	}
}

func TestResolveView_ExplicitListsByNameAndID(t *testing.T) {
	be := threeLists()
	spec := ViewSpec{Name: "mix", Lists: []string{"reading", "1"}}
	got := resolveView(spec, summariesOf(be), discardLog())
	if got.follow {
		t.Fatalf("explicit views must not follow the store: %+v", got)
	}
	if !slices.Equal(got.ids, []int64{3, 1}) {
		t.Fatalf("ids = %v, want the configured order [3 1]", got.ids)
	}
}

func TestResolveView_UnknownRefsAreSkippedWithWarnings(t *testing.T) {
	be := threeLists()
	spec := ViewSpec{Lists: []string{"Work", "Nope", "99"}}
	got := resolveView(spec, summariesOf(be), discardLog())
	if !slices.Equal(got.ids, []int64{1}) {
		t.Fatalf("ids = %v, want [1]", got.ids)
	}
	if len(got.warnings) != 2 || !strings.Contains(got.warnings[0], "Nope") {
		t.Fatalf("warnings = %v", got.warnings)
	}
}

func TestResolveView_DuplicatesCollapse(t *testing.T) {
	be := threeLists()
	spec := ViewSpec{Lists: []string{"Work", "work", "1"}}
	got := resolveView(spec, summariesOf(be), discardLog())
	if !slices.Equal(got.ids, []int64{1}) {
		t.Fatalf("ids = %v", got.ids)
	}
}

func TestResolveView_MaximizedOutsideListsIsAdded(t *testing.T) {
	be := threeLists()
	spec := ViewSpec{Lists: []string{"Work"}, Maximized: "Home"}
	got := resolveView(spec, summariesOf(be), discardLog())
	if got.maxID != 2 || !slices.Equal(got.ids, []int64{1, 2}) {
		t.Fatalf("got %+v", got)
	}
}

func TestResolveView_MaximizedAloneIsAnExplicitView(t *testing.T) {
	be := threeLists()
	got := resolveView(ViewSpec{Maximized: "Reading"}, summariesOf(be), discardLog())
	if got.follow || got.maxID != 3 || !slices.Equal(got.ids, []int64{3}) {
		t.Fatalf("got %+v", got)
	}
}

func TestResolveView_UnknownMaximizedIsSkipped(t *testing.T) {
	be := threeLists()
	spec := ViewSpec{Lists: []string{"Work"}, Maximized: "Ghost"}
	got := resolveView(spec, summariesOf(be), discardLog())
	if got.maxID != 0 || len(got.warnings) != 1 {
		t.Fatalf("got %+v", got)
	}
}

func TestResolveView_ArchivedListsAreSkippedWithWarnings(t *testing.T) {
	be := threeLists()
	be.lists[1].Archived = true
	got := resolveView(ViewSpec{Lists: []string{"Work", "home"}}, summariesOf(be), discardLog())
	if !slices.Equal(got.ids, []int64{1}) || len(got.warnings) != 1 || !strings.Contains(got.warnings[0], "archived") {
		t.Fatalf("got %+v", got)
	}
	all := resolveView(ViewSpec{All: true}, summariesOf(be), discardLog())
	if !slices.Equal(all.ids, []int64{1, 3}) {
		t.Fatalf("an all view shows %v, want the lists that are not archived", all.ids)
	}
}

func TestView_ANamedViewOfTwelveListsStartsWithThreeReadsAndNoLookups(t *testing.T) {
	be := newFakeBackend()
	var names []string
	for i := range 12 {
		name := fmt.Sprintf("List %d", i+1)
		be.seedList(name, "a", "b", "c", "d", "e")
		names = append(names, name)
	}
	h := newHarnessWith(t, be, harnessOpts{view: ViewSpec{Name: "twelve", Lists: names}})
	if len(idsOf(h)) != 12 {
		t.Fatalf("shown = %v", idsOf(h))
	}
	got := slices.Clone(be.calls)
	slices.Sort(got)
	if want := []string{"items all", "statuses", "summaries"}; !slices.Equal(got, want) {
		t.Fatalf("calls = %v, want %v", got, want)
	}
}

func summariesOf(be *fakeBackend) []domain.ListSummary {
	out, _ := be.Summaries(context.Background())
	return out
}

func TestView_AllShowsEveryListAndSubscribesToAll(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	if !slices.Equal(idsOf(h), []int64{1, 2, 3}) {
		t.Fatalf("shown = %v", idsOf(h))
	}
	if !h.sub.lastScope().AllLists {
		t.Fatalf("an all view must subscribe with AllLists, got %+v", h.sub.lastScope())
	}
}

func TestView_ExplicitShowsOnlyItsListsAndScopesTheFeed(t *testing.T) {
	h := newHarnessWith(t, threeLists(), harnessOpts{view: ViewSpec{Name: "work", Lists: []string{"Work", "Reading"}}})
	if !slices.Equal(idsOf(h), []int64{1, 3}) {
		t.Fatalf("shown = %v", idsOf(h))
	}
	scope := h.sub.lastScope()
	if scope.AllLists {
		t.Fatalf("an explicit view must not subscribe to every list: %+v", scope)
	}
	got := slices.Clone(scope.ListIDs)
	slices.Sort(got)
	if !slices.Equal(got, []int64{1, 3}) {
		t.Fatalf("scope ids = %v, want [1 3]", got)
	}
}

func TestView_ScopeKeepsTheListsOfTheViewAndFollowsOthersShownAndHidden(t *testing.T) {
	h := newHarnessWith(t, threeLists(), harnessOpts{view: ViewSpec{Lists: []string{"Work", "Home"}}})
	h.keys("c")
	if got := h.sub.lastScope().ListIDs; !slices.Equal(got, []int64{1, 2}) {
		t.Fatalf("scope after hiding Work = %v, want the lists of the view [1 2]", got)
	}
	h.clickRegion(hitChip, forList(3))
	if got := h.sub.lastScope().ListIDs; !slices.Equal(got, []int64{1, 2, 3}) {
		t.Fatalf("scope after showing Reading = %v, want [1 2 3]", got)
	}
	h.keys("c")
	if got := h.sub.lastScope().ListIDs; !slices.Equal(got, []int64{1, 2}) {
		t.Fatalf("scope after hiding Reading = %v, want [1 2]", got)
	}
}

func TestView_ExplicitViewIgnoresNewListsButChipsShowThemDimmed(t *testing.T) {
	be := threeLists()
	h := newHarnessWith(t, be, harnessOpts{width: 140, height: 36, view: ViewSpec{Lists: []string{"Work"}}})
	if _, err := be.Create(context.Background(), "Elsewhere", ""); err != nil {
		t.Fatal(err)
	}
	h.deliver()
	h.requireText("Elsewhere")
	if h.m.ws.isShown(4) || h.contains("4 Elsewhere") {
		t.Fatalf("a list created elsewhere must stay hidden in an explicit view:\n%s", h.screen())
	}
}

func TestView_AllFollowsListsCreatedElsewhere(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	if _, err := be.Create(context.Background(), "Elsewhere", ""); err != nil {
		t.Fatal(err)
	}
	h.deliver()
	if !h.m.ws.isShown(4) {
		t.Fatalf("an all view must show new lists, shown = %v", h.m.ws.shown)
	}
	if !h.sub.lastScope().AllLists {
		t.Fatalf("scope = %+v", h.sub.lastScope())
	}
}

func TestView_MaximizedFromSpec(t *testing.T) {
	h := newHarnessWith(t, threeLists(), harnessOpts{view: ViewSpec{Lists: []string{"Work", "Home"}, Maximized: "Home"}})
	if h.m.ws.maxed != 2 || h.m.ws.focus != 2 {
		t.Fatalf("maxed=%d focus=%d", h.m.ws.maxed, h.m.ws.focus)
	}
	h.requireText("‹ All lists")
}

func TestView_UnknownRefShowsAToast(t *testing.T) {
	h := newHarnessWith(t, threeLists(), harnessOpts{view: ViewSpec{Name: "broken", Lists: []string{"Work", "Missing"}}})
	h.requireText(`"Missing" not found`)
	if !slices.Equal(idsOf(h), []int64{1}) {
		t.Fatalf("shown = %v", idsOf(h))
	}
}

func TestWindowTitle(t *testing.T) {
	cases := []struct {
		name string
		opts harnessOpts
		keys []string
		want string
	}{
		{"all lists", harnessOpts{}, nil, "blanc — all lists"},
		{"named view", harnessOpts{view: ViewSpec{Name: "work", Lists: []string{"Work"}}}, nil, "blanc — work"},
		{"maximized list", harnessOpts{}, []string{"z"}, "blanc — Work"},
		{"explicit list", harnessOpts{view: ViewSpec{Lists: []string{"Work"}}}, nil, "blanc — Work"},
		{"explicit lists by name or id", harnessOpts{view: ViewSpec{Lists: []string{"Work", "3"}}}, nil, "blanc — Work, Reading"},
		{"view name wins over maximized", harnessOpts{view: ViewSpec{Name: "focus", Lists: []string{"Work"}, Maximized: "Work"}}, nil, "blanc — focus"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarnessWith(t, threeLists(), tc.opts)
			h.keys(tc.keys...)
			if got := h.m.View().WindowTitle; got != tc.want {
				t.Fatalf("title = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestPerTerminalStateIsIndependent(t *testing.T) {
	be := threeLists()
	a := newHarness(t, be, nil)
	b := newHarness(t, be, nil)
	a.keys("l", "z")
	if b.m.ws.maxed != 0 || b.m.ws.focus != 1 {
		t.Fatalf("second terminal was affected: maxed=%d focus=%d", b.m.ws.maxed, b.m.ws.focus)
	}
	a.keys("esc", "c")
	if !b.m.ws.isShown(2) {
		t.Fatal("hiding a card in one terminal must not hide it in another")
	}
}
