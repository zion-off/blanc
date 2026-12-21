package cli

import (
	"context"
	"fmt"

	"github.com/spf13/pflag"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

type itemMv struct {
	placement placementFlags
	list      string
	toList    bool
}

func (c *itemMv) Spec() Spec {
	return Spec{
		Name:    "item mv",
		Args:    "ID",
		Summary: "move an item within its list, or to another list with --list",
		Notes:   "With --list the item goes to the bottom of that list unless a placement is given.",
		MinArgs: 1,
		MaxArgs: 1,
	}
}

func (c *itemMv) Bind(fs *pflag.FlagSet) {
	fs.StringVar(&c.list, "list", "", "move to list `LIST`")
	c.placement.bind(fs, true)
}

func (c *itemMv) Run(ctx context.Context, call *Call) error {
	id, at, err := c.request(call)
	if err != nil {
		return err
	}
	svc, err := call.Services(ctx)
	if err != nil {
		return err
	}
	item, err := svc.Items.Get(ctx, id)
	if err != nil {
		return withHint(err, itemHint)
	}
	target, err := c.target(ctx, svc, item)
	if err != nil {
		return err
	}
	placed, err := isPlaced(ctx, svc, item, target, at)
	if err != nil {
		return err
	}
	if placed {
		call.Confirm("item %d is already %s in %s", id, describePlacement(at), target.Name)
		return nil
	}
	if c.toList {
		_, err = svc.Items.MoveToList(ctx, item, target.ID, at)
	} else {
		_, err = svc.Items.Move(ctx, item, at)
	}
	if err != nil {
		return withHint(err, itemHint)
	}
	c.confirmMoved(call, id, target)
	return nil
}

func (c *itemMv) request(call *Call) (int64, domain.Placement, error) {
	id, err := parseID("item", call.Args[0])
	if err != nil {
		return 0, domain.Placement{}, err
	}
	at, explicit, err := c.placement.resolve()
	if err != nil {
		return 0, domain.Placement{}, err
	}
	c.toList = call.Changed("list")
	if !explicit && !c.toList {
		return 0, domain.Placement{}, usagef("item mv: say where to move it; pass --top, --bottom, --before ID, --after ID or --list LIST")
	}
	return id, at, nil
}

func (c *itemMv) target(ctx context.Context, svc *app.Services, item domain.Item) (domain.List, error) {
	if c.toList {
		return resolveList(ctx, svc, c.list)
	}
	return svc.Lists.Get(ctx, item.ListID)
}

func (c *itemMv) confirmMoved(call *Call, id int64, target domain.List) {
	if c.toList {
		call.Confirm("moved item %d to %s", id, target.Name)
		return
	}
	call.Confirm("moved item %d", id)
}

func isPlaced(ctx context.Context, svc *app.Services, item domain.Item, target domain.List, at domain.Placement) (bool, error) {
	if item.ListID != target.ID {
		return false, nil
	}
	siblings, err := svc.Items.ByList(ctx, target.ID, domain.ItemFilter{})
	if err != nil {
		return false, err
	}
	return alreadyPlaced(siblings, item.ID, at), nil
}

func alreadyPlaced(ordered []domain.Item, id int64, at domain.Placement) bool {
	pos := positionOf(ordered, id)
	if pos < 0 {
		return false
	}
	switch at.Kind {
	case domain.PlacedBottom:
		return pos == len(ordered)-1
	case domain.PlacedTop:
		return pos == 0
	case domain.PlacedBefore:
		return pos == positionOf(ordered, at.AnchorID)-1 && at.AnchorID != id
	case domain.PlacedAfter:
		anchor := positionOf(ordered, at.AnchorID)
		return anchor >= 0 && pos == anchor+1 && at.AnchorID != id
	}
	return false
}

func positionOf(items []domain.Item, id int64) int {
	for i, it := range items {
		if it.ID == id {
			return i
		}
	}
	return -1
}

func describePlacement(at domain.Placement) string {
	switch at.Kind {
	case domain.PlacedTop:
		return "first"
	case domain.PlacedBefore:
		return fmt.Sprintf("before item %d", at.AnchorID)
	case domain.PlacedAfter:
		return fmt.Sprintf("after item %d", at.AnchorID)
	}
	return "last"
}

type itemRm struct{ yesFlag }

func (c *itemRm) Spec() Spec {
	return Spec{Name: "item rm", Args: "ID...", Summary: "delete items", MinArgs: 1, MaxArgs: -1}
}

func (c *itemRm) Bind(fs *pflag.FlagSet) { c.bindYes(fs) }

func (c *itemRm) Run(ctx context.Context, call *Call) error {
	ids, err := parseIDs("item", call.Args)
	if err != nil {
		return err
	}
	svc, err := call.Services(ctx)
	if err != nil {
		return err
	}
	items, err := svc.Items.GetMany(ctx, distinct(ids))
	if err != nil {
		return withHint(err, itemHint)
	}
	action := fmt.Sprintf("delete %s", plural(len(items), "item"))
	if err := call.confirmDestructive(ctx, c.Yes, action, action+"?"); err != nil {
		return err
	}
	if err := svc.Items.Delete(ctx, items); err != nil {
		named := func(i int) string { return fmt.Sprintf("item %d", items[i].ID) }
		return failedEntry(withHint(err, itemHint), len(items), named, "no items were deleted")
	}
	for _, item := range items {
		call.Confirm("deleted item %d %q", item.ID, item.Title)
	}
	return nil
}
