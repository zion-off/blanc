package tui

import (
	"context"
	"errors"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

// gatedHarness starts a view whose moves wait until the test lets each one
// save.
func gatedHarness(t *testing.T, be *fakeBackend) (*harness, *gatedMoves) {
	t.Helper()
	svc := be.services()
	gate := &gatedMoves{ItemService: svc.Items, release: make(chan struct{}, 8)}
	svc.Items = gate
	h := newHarnessOn(t, svc, harnessOpts{})
	h.be = be
	h.run(h.m.Init())
	return h, gate
}

// saveNext lets the move on its way save and takes its result.
func (h *harness) saveNext(gate *gatedMoves) {
	h.t.Helper()
	gate.release <- struct{}{}
	h.awaitResult()
}

func (h *harness) requireRows(listID int64, want ...string) {
	h.t.Helper()
	if got := rowTitlesOf(h.m.ws.cards[listID]); !slices.Equal(got, want) {
		h.t.Fatalf("rows = %v, want %v", got, want)
	}
}

func (h *harness) requireStored(listID int64, want ...string) {
	h.t.Helper()
	if got := h.be.titles(listID); !slices.Equal(got, want) {
		h.t.Fatalf("store order = %v, want %v", got, want)
	}
}

func TestMoves_AnotherItemMovedWhileAMoveSavesKeepsItsPlace(t *testing.T) {
	h, gate := gatedHarness(t, fiveItems())
	h.pressAsync("J")
	h.keys("G")
	h.pressAsync("4")
	h.pressAsync("K")
	h.requireRows(1, "five", "two", "one", "three", "four")
	h.saveNext(gate)
	h.requireRows(1, "five", "two", "one", "three", "four")
	h.saveNext(gate)
	h.requireStored(1, "five", "two", "one", "three", "four")
	h.requireRows(1, "five", "two", "one", "three", "four")
}

func TestMoves_AnEditElsewhereWhileAMoveWaitsKeepsTheMove(t *testing.T) {
	h, gate := gatedHarness(t, fiveItems())
	h.keys("G")
	h.pressAsync("K")
	h.pressAsync("K")
	h.requireRows(1, "one", "two", "five", "three", "four")
	three := h.be.items[2]
	if _, err := (itemAdapter{h.be}).Update(context.Background(), []domain.Item{three}, domain.ItemPatch{Title: new("three, edited elsewhere")}); err != nil {
		t.Fatal(err)
	}
	h.deliver()
	h.requireRows(1, "one", "two", "five", "three, edited elsewhere", "four")
	h.saveNext(gate)
	h.saveNext(gate)
	h.requireStored(1, "one", "two", "five", "three, edited elsewhere", "four")
	h.requireRows(1, "one", "two", "five", "three, edited elsewhere", "four")
}

func TestMoves_AnEditElsewhereToASiblingAWaitingMoveRespacedKeepsTheMove(t *testing.T) {
	be := newFakeBackend()
	be.seedList("Tie", "three", "one", "two", "y")
	be.items[2].Rank = be.items[1].Rank
	h, gate := gatedHarness(t, be)
	h.keys("G", "3")
	h.pressAsync("K")
	h.keys("j")
	h.pressAsync("J")
	h.requireRows(1, "y", "one", "three", "two")
	one := h.be.items[1]
	if _, err := (itemAdapter{h.be}).Update(context.Background(), []domain.Item{one}, domain.ItemPatch{Title: new("one, edited elsewhere")}); err != nil {
		t.Fatal(err)
	}
	h.deliver()
	h.requireRows(1, "y", "one, edited elsewhere", "three", "two")
	for range 2 {
		h.saveNext(gate)
	}
	h.requireStored(1, "y", "one, edited elsewhere", "three", "two")
	h.requireRows(1, "y", "one, edited elsewhere", "three", "two")
}

func TestMoves_TheViewsOwnEditOfASiblingAWaitingMoveRespacedKeepsTheMove(t *testing.T) {
	be := newFakeBackend()
	be.seedList("Tie", "three", "one", "two", "y")
	be.items[2].Rank = be.items[1].Rank
	h, gate := gatedHarness(t, be)
	h.keys("G", "3")
	h.pressAsync("K")
	h.keys("j")
	h.pressAsync("J")
	h.keys("k", "x", "j")
	h.requireRows(1, "y", "one", "three", "two")
	h.saveNext(gate)
	h.saveNext(gate)
	h.requireStored(1, "y", "one", "three", "two")
	h.requireRows(1, "y", "one", "three", "two")
}

func TestMoves_TheViewsOwnEditWhileAMoveWaitsKeepsTheMove(t *testing.T) {
	h, gate := gatedHarness(t, fiveItems())
	h.keys("G")
	h.pressAsync("K")
	h.pressAsync("K")
	h.keys("j", "x", "k")
	h.requireRows(1, "one", "two", "five", "three", "four")
	h.saveNext(gate)
	h.saveNext(gate)
	h.requireStored(1, "one", "two", "five", "three", "four")
	h.requireRows(1, "one", "two", "five", "three", "four")
}

func TestMoves_ATieTheStoreSpreadsReachesTheRows(t *testing.T) {
	be := newFakeBackend()
	be.seedList("Work", "one", "two", "three")
	be.items[1].Rank = be.items[2].Rank
	h := newHarness(t, be, nil)
	be.calls = nil
	h.keys("J")
	h.send(reloadTickMsg{})
	if !slices.Equal(be.calls, []string{"move 1 kind=3 anchor=2"}) {
		t.Fatalf("calls = %v, want only the move", be.calls)
	}
	h.requireStored(1, "two", "one", "three")
	h.requireRows(1, "two", "one", "three")
	if got, want := h.heldItem(3), be.items[2]; got.Rank != want.Rank || !got.UpdatedAt.Equal(want.UpdatedAt) {
		t.Fatalf("held %+v, stored %+v; the item the store respaced was not taken from the write", got, want)
	}
}

func TestMoves_OnlyTheNewestReadWaitingForMovesIsTaken(t *testing.T) {
	h, gate := gatedHarness(t, fiveItems())
	h.pressAsync("J")
	older, newer := h.m.ctl.reload(plan(false, 1)), h.m.ctl.reload(plan(false, 1))
	h.send(newer())
	h.send(older())
	h.saveNext(gate)
	if cd := h.m.ws.cards[1]; cd.reads.pending() {
		t.Fatal("the newest read was dropped for an older one, so the card waits for good")
	}
	h.requireRows(1, "two", "one", "three", "four", "five")
}

type refusedMoves struct{ ItemService }

func (refusedMoves) Move(context.Context, domain.Item, domain.Placement) (domain.ItemsWritten, error) {
	return domain.ItemsWritten{}, &app.RefusedError{Refusals: []app.Refusal{{Source: "review", Reason: "not now"}}}
}

func TestMoves_ARefusedMoveGoesBackWithoutReading(t *testing.T) {
	be := fiveItems()
	svc := be.services()
	svc.Items = refusedMoves{svc.Items}
	h := newHarnessOn(t, svc, harnessOpts{})
	h.be = be
	h.run(h.m.Init())
	be.calls = nil
	h.keys("J")
	h.send(reloadTickMsg{})
	h.requireRows(1, "one", "two", "three", "four", "five")
	if len(be.calls) != 0 {
		t.Fatalf("calls = %v; nothing changed in the store, so nothing is read", be.calls)
	}
}

func TestMoves_ARefusedMoveIntoATieGoesBackToTheStoredOrder(t *testing.T) {
	be := newFakeBackend()
	be.seedList("Work", "one", "two", "three")
	be.items[2].Rank = be.items[0].Rank
	be.items[0].Rank = be.items[1].Rank
	svc := be.services()
	svc.Items = refusedMoves{svc.Items}
	h := newHarnessOn(t, svc, harnessOpts{})
	h.be = be
	h.run(h.m.Init())
	h.requireRows(1, "three", "one", "two")
	h.keys("J")
	h.requireStored(1, "three", "one", "two")
	h.requireRows(1, "three", "one", "two")
}

type downMoves struct{ ItemService }

var errStoreDown = errors.New("store unreachable")

func (downMoves) Move(context.Context, domain.Item, domain.Placement) (domain.ItemsWritten, error) {
	return domain.ItemsWritten{}, errStoreDown
}

func (downMoves) ByLists(context.Context, domain.ListScope, domain.ItemFilter) ([]domain.ListItems, error) {
	return nil, errStoreDown
}

func TestMoves_AFailedMoveGoesBackEvenWhenTheReadFails(t *testing.T) {
	be := fiveItems()
	h := newHarness(t, be, nil)
	h.m.ctl.ops.items = downMoves{h.m.ctl.ops.items}
	h.m.loads.items = downMoves{h.m.loads.items}
	h.keys("J")
	h.requireRows(1, "one", "two", "three", "four", "five")
}

func TestMoves_TheMarkStaysUntilEveryMoveOfTheItemHasSaved(t *testing.T) {
	h, gate := gatedHarness(t, fiveItems())
	h.pressAsync("J")
	h.pressAsync("J")
	h.await(func(msg tea.Msg) bool { return is[jobGraceMsg](msg) && h.m.ws.marks.shown(rowMark(1)) })
	gate.release <- struct{}{}
	h.awaitResult()
	if !h.m.ws.marks.shown(rowMark(1)) {
		t.Fatal("the mark went away while the merged move still saves")
	}
	h.saveNext(gate)
	if h.m.ws.marks.shown(rowMark(1)) {
		t.Fatal("the mark stayed after the last move saved")
	}
}

func TestMoves_AnItemWaitingBehindAnotherMoveIsMarked(t *testing.T) {
	h, gate := gatedHarness(t, fiveItems())
	h.pressAsync("J")
	h.keys("G")
	h.pressAsync("K")
	h.await(func(msg tea.Msg) bool { return is[jobGraceMsg](msg) && h.m.ws.marks.shown(rowMark(5)) })
	h.saveNext(gate)
	h.saveNext(gate)
	if h.m.ws.marks.shown(rowMark(5)) || h.m.ws.marks.shown(rowMark(1)) {
		t.Fatal("a mark stayed after the moves saved")
	}
}
