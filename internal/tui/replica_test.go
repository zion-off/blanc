package tui

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

// heldBackToggles saves a toggle at once and holds its result back until
// the test releases it.
type heldBackToggles struct {
	ItemService
	saved   chan struct{}
	release chan struct{}
}

func (g heldBackToggles) Toggle(ctx context.Context, held domain.Item) (domain.ItemsWritten, error) {
	written, err := g.ItemService.Toggle(ctx, held)
	g.saved <- struct{}{}
	<-g.release
	return written, err
}

// listsHolding returns the lists whose card holds an item.
func listsHolding(h *harness, id int64) []int64 {
	var out []int64
	for listID, cd := range h.m.ws.cards {
		if _, ok := cd.holds(id); ok {
			out = append(out, listID)
		}
	}
	slices.Sort(out)
	return out
}

func TestReplica_AWriteResultOlderThanAMoveElsewhereLeavesNoGhost(t *testing.T) {
	be := threeLists()
	svc := be.services()
	gate := heldBackToggles{ItemService: svc.Items, saved: make(chan struct{}, 1), release: make(chan struct{}, 1)}
	svc.Items = gate
	h := newHarnessOn(t, svc, harnessOpts{})
	h.be = be
	h.run(h.m.Init())
	h.pressAsync("x")
	<-gate.saved
	be.mu.Lock()
	stored := be.items[0]
	be.mu.Unlock()
	if _, err := (itemAdapter{be}).MoveToList(context.Background(), stored, 2, domain.PlaceBottom()); err != nil {
		t.Fatal(err)
	}
	h.deliver()
	gate.release <- struct{}{}
	h.awaitResult()
	if got := listsHolding(h, 1); !slices.Equal(got, []int64{2}) {
		t.Fatalf("item 1 held in lists %v; the store has it in list 2", got)
	}
}

func itemEvent(it domain.Item, from int64) domain.Change {
	c := domain.Change{Entity: domain.EntityItem, Op: domain.OpUpdated, ListID: it.ListID, Ref: "1", Item: &it}
	if from != it.ListID {
		c.PreviousListID = from
	}
	return c
}

func TestReplica_AnOlderRecordIsIgnoredWhateverListItNames(t *testing.T) {
	cases := []struct {
		name string
		view ViewSpec
		want []int64
	}{
		{"newer copy shown", ViewSpec{}, []int64{3}},
		{"newer copy in a list the view does not show", ViewSpec{Lists: []string{"Work", "Home"}}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			be := threeLists()
			h := newHarnessWith(t, be, harnessOpts{view: tc.view})
			held := h.heldItem(1)
			toReading, toHome := held, held
			toReading.ListID, toReading.UpdatedAt = 3, held.UpdatedAt.Add(2*time.Second)
			toHome.ListID, toHome.UpdatedAt = 2, held.UpdatedAt.Add(time.Second)
			h.send(changeMsg{change: itemEvent(toReading, 1)})
			h.send(changeMsg{change: itemEvent(toHome, 1)})
			if got := listsHolding(h, 1); !slices.Equal(got, tc.want) {
				t.Fatalf("item 1 held in lists %v, want %v", got, tc.want)
			}
		})
	}
}

func TestReplica_AHiddenCardDoesNotCountItsList(t *testing.T) {
	be := threeLists()
	h := newHarnessWith(t, be, harnessOpts{view: ViewSpec{Lists: []string{"Work", "Home"}}})
	h.keys("tab", "c")
	be.appendItem(2, "h2")
	be.appendItem(2, "h3")
	h.keys("ctrl+r")
	if home, _ := h.m.ws.list(2); home.Total() != 3 {
		t.Fatalf("Home counts %d items after a reload; the store has 3", home.Total())
	}
}

func TestReplica_ACardWhoseReadFailedIsReadOnItsNextChange(t *testing.T) {
	be := threeLists()
	h := newHarnessWith(t, be, harnessOpts{view: ViewSpec{Lists: []string{"Work"}}})
	be.failWith = context.DeadlineExceeded
	h.run(h.m.ctl.toggleChip(2))
	be.failWith = nil
	if _, err := (itemAdapter{be}).Add(context.Background(), 2, domain.PlaceBottom(), []domain.ItemDraft{{Title: "h-new"}}); err != nil {
		t.Fatal(err)
	}
	h.deliver()
	h.requireRows(2, "h1", "h-new")
}

func TestReplica_ItemDeletesAfterTheirListsDeleteReadNothing(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	be.calls = nil
	h.send(changeMsg{change: domain.Change{Entity: domain.EntityList, Op: domain.OpDeleted, ListID: 2, Ref: "2"}})
	h.send(changeMsg{change: domain.Change{Entity: domain.EntityItem, Op: domain.OpDeleted, ListID: 2, Ref: "3"}})
	h.send(reloadTickMsg{})
	if len(be.calls) != 0 {
		t.Fatalf("calls = %v; the list is gone with its items, so there is nothing to count", be.calls)
	}
}

func TestReplica_AChangeWithoutItsRecordReadsEverythingAgain(t *testing.T) {
	cases := []struct {
		name   string
		change domain.Change
	}{
		{"item", domain.Change{Entity: domain.EntityItem, Op: domain.OpUpdated, ListID: 1, Ref: "1"}},
		{"list", domain.Change{Entity: domain.EntityList, Op: domain.OpUpdated, ListID: 1, Ref: "1"}},
		{"status", domain.Change{Entity: domain.EntityStatus, Op: domain.OpCreated, Ref: "review"}},
		{"item delete without an id", domain.Change{Entity: domain.EntityItem, Op: domain.OpDeleted, ListID: 1, Ref: "one"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			be := threeLists()
			h := newHarness(t, be, nil)
			be.calls = nil
			h.send(changeMsg{change: tc.change})
			h.send(reloadTickMsg{})
			slices.Sort(be.calls)
			if want := []string{"items 1,2,3", "statuses", "summaries"}; !slices.Equal(be.calls, want) {
				t.Fatalf("calls = %v, want %v, as for a resync", be.calls, want)
			}
		})
	}
}

func TestStatuses_AStatusChangeShowsTheCatalogWithoutARead(t *testing.T) {
	be := threeLists()
	h := newHarness(t, be, nil)
	review := domain.Status{Key: "review", Name: "Review", Category: domain.CategoryActive, Position: len(be.statuses)}
	be.statuses = append(be.statuses, review)
	be.calls = nil
	h.send(changeMsg{change: domain.Change{Entity: domain.EntityStatus, Op: domain.OpCreated, Ref: review.Key, Status: &review}})
	h.send(reloadTickMsg{})
	if len(be.calls) != 0 {
		t.Fatalf("calls = %v; the catalog already holds the status", be.calls)
	}
	h.keys("s")
	h.requireText("Review")
}

// forgetfulStatuses is a status service whose catalog holds no statuses,
// as after a resync.
type forgetfulStatuses struct{ statusAdapter }

func (forgetfulStatuses) Cached() ([]domain.Status, bool) { return nil, false }

func TestStatuses_AStatusChangeReadsTheStatusesWhenTheCatalogHoldsNone(t *testing.T) {
	be := threeLists()
	svc := be.services()
	svc.Statuses = forgetfulStatuses{statusAdapter{be}}
	h := newHarnessOn(t, svc, harnessOpts{})
	h.be = be
	h.run(h.m.Init())
	review := domain.Status{Key: "review", Name: "Review", Category: domain.CategoryActive, Position: len(be.statuses)}
	be.statuses = append(be.statuses, review)
	be.calls = nil
	h.send(changeMsg{change: domain.Change{Entity: domain.EntityStatus, Op: domain.OpCreated, Ref: review.Key, Status: &review}})
	h.send(reloadTickMsg{})
	if want := []string{"statuses"}; !slices.Equal(be.calls, want) {
		t.Fatalf("calls = %v, want %v", be.calls, want)
	}
	h.keys("s")
	h.requireText("Review")
}

func TestStatuses_TheViewShowsTheStatusesOfTheAppCatalog(t *testing.T) {
	h := newCheckedHarness(t, harnessOpts{})
	review := domain.Status{Key: "review", Name: "Review", Category: domain.CategoryActive, Position: len(domain.BuiltinStatuses())}
	h.send(changeMsg{change: domain.Change{Entity: domain.EntityStatus, Op: domain.OpCreated, Ref: review.Key, Status: &review}})
	h.keys("s")
	h.requireText("Review")
	h.keys("esc")
	h.send(changeMsg{change: domain.Change{Entity: domain.EntityStatus, Op: domain.OpDeleted, Ref: review.Key}})
	h.keys("s")
	if h.contains("Review") {
		t.Fatalf("a deleted status still shows:\n%s", h.screen())
	}
}
