package cli

import (
	"context"
	"fmt"

	"github.com/spf13/pflag"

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
	if !c.toList {
		if _, err := svc.Items.Move(ctx, item, at); err != nil {
			return withHint(err, itemHint)
		}
		call.Confirm("moved item %d", id)
		return nil
	}
	target, err := resolveList(ctx, svc, c.list)
	if err != nil {
		return err
	}
	if _, err := svc.Items.MoveToList(ctx, item, target.ID, at); err != nil {
		return withHint(err, itemHint)
	}
	call.Confirm("moved item %d to %s", id, target.Name)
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
