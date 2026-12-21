package tui

import (
	"context"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/domain"
)

type deadlineItems struct {
	ItemService
	left chan time.Duration
}

func (d deadlineItems) observe(ctx context.Context) {
	deadline, _ := ctx.Deadline()
	d.left <- time.Until(deadline)
}

func (d deadlineItems) Toggle(ctx context.Context, held domain.Item) (domain.ItemsWritten, error) {
	d.observe(ctx)
	return d.ItemService.Toggle(ctx, held)
}

func (d deadlineItems) Update(ctx context.Context, held []domain.Item, patch domain.ItemPatch) (domain.ItemsWritten, error) {
	d.observe(ctx)
	return d.ItemService.Update(ctx, held, patch)
}

func (d deadlineItems) ByLists(ctx context.Context, scope domain.ListScope, filter domain.ItemFilter) ([]domain.ListItems, error) {
	d.observe(ctx)
	return d.ItemService.ByLists(ctx, scope, filter)
}

func TestDeadlines_ASaveGetsTheLongestCheckTimeoutOnTopOfItsOwn(t *testing.T) {
	cases := []struct {
		name  string
		limit time.Duration
		start func(ops *operations, loads *loader, listID, itemID int64) tea.Cmd
		want  time.Duration
	}{
		{"a save that plugins check", 5 * time.Second, func(ops *operations, _ *loader, listID, itemID int64) tea.Cmd {
			return ops.toggle(listID, itemID)
		}, serviceTimeout + 5*time.Second},
		{"adding a status and giving it to the item, two saves that plugins check", 5 * time.Second, func(ops *operations, _ *loader, listID, itemID int64) tea.Cmd {
			return ops.addStatusAndApply(listID, itemID, "Review", domain.CategoryActive)
		}, serviceTimeout + 10*time.Second},
		{"a save that no plugin checks", 0, func(ops *operations, _ *loader, listID, itemID int64) tea.Cmd {
			return ops.toggle(listID, itemID)
		}, serviceTimeout},
		{"a reload", 5 * time.Second, func(_ *operations, loads *loader, listID, _ int64) tea.Cmd {
			return loads.load(loadRequest{lists: []listRead{{listID: listID, seq: 1}}})
		}, serviceTimeout},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			be := threeLists()
			items := deadlineItems{ItemService: itemAdapter{be}, left: make(chan time.Duration, 1)}
			ws := heldWorkspace(be)
			ops := &operations{ctx: context.Background(), items: items, statuses: statusAdapter{be}, held: workspaceItems{ws}, checkLimit: checkLimit(tc.limit), log: discardLog(), inflight: &inflight{}, owner: unmarked{}}
			loads := &loader{ctx: context.Background(), items: items, log: discardLog()}
			go tc.start(ops, loads, be.lists[0].ID, be.items[0].ID)()
			select {
			case left := <-items.left:
				if left > tc.want || left < tc.want-time.Second {
					t.Errorf("deadline in %v, want %v", left, tc.want)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("the service was never called")
			}
		})
	}
}
