package cli

import (
	"context"
	"time"

	"github.com/spf13/pflag"

	"github.com/zion-off/blanc/internal/cli/render"
	"github.com/zion-off/blanc/internal/domain"
)

type itemLs struct {
	jsonFlag
	statuses []string
	assignee string
	search   string
}

func (c *itemLs) Spec() Spec {
	return Spec{Name: "item ls", Args: "LIST", Summary: "show the items of a list in order", MinArgs: 1, MaxArgs: 1}
}

func (c *itemLs) Bind(fs *pflag.FlagSet) {
	fs.StringSliceVarP(&c.statuses, "status", "s", nil, "only items with status `KEY` (repeatable)")
	fs.StringVarP(&c.assignee, "assignee", "a", "", "only items assigned to `USER`")
	fs.StringVarP(&c.search, "search", "S", "", "only items whose title or notes contain `TEXT` (case-insensitive)")
	c.bindJSON(fs)
}

func (c *itemLs) Run(ctx context.Context, call *Call) error {
	svc, err := call.Services(ctx)
	if err != nil {
		return err
	}
	list, err := resolveList(ctx, svc, call.Args[0])
	if err != nil {
		return err
	}
	for _, key := range c.statuses {
		if err := requireStatus(ctx, svc, key); err != nil {
			return err
		}
	}
	items, err := svc.Items.ByList(ctx, list.ID, domain.ItemFilter{Statuses: c.statuses, Assignee: c.assignee, Text: c.search})
	if err != nil {
		return err
	}
	if c.JSON {
		return call.WriteJSON(itemViews(items))
	}
	if len(items) == 0 {
		call.Notice("no items in %q", list.Name)
		return nil
	}
	table := render.Table{Headers: []string{"id", "status", "assignee", "title"}}
	for _, it := range items {
		table.Rows = append(table.Rows, []string{formatID(it.ID), it.Status, it.Assignee, it.Title})
	}
	return call.WriteTable(table)
}

type itemShow struct{ jsonFlag }

func (c *itemShow) Spec() Spec {
	return Spec{Name: "item show", Args: "ID", Summary: "show one item with its notes", MinArgs: 1, MaxArgs: 1}
}

func (c *itemShow) Bind(fs *pflag.FlagSet) { c.bindJSON(fs) }

func (c *itemShow) Run(ctx context.Context, call *Call) error {
	id, err := parseID("item", call.Args[0])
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
	if c.JSON {
		return call.WriteJSON(newItemView(item))
	}
	list, err := svc.Lists.Get(ctx, item.ListID)
	if err != nil {
		return err
	}
	return call.WriteFields(itemFields(item, list))
}

func itemFields(item domain.Item, list domain.List) []render.Field {
	fields := []render.Field{
		{Name: "ID", Value: formatID(item.ID)},
		{Name: "List", Value: list.Name},
		{Name: "Title", Value: item.Title},
		{Name: "Status", Value: item.Status},
		{Name: "Assignee", Value: item.Assignee},
		{Name: "Created", Value: item.CreatedAt.Format(time.RFC3339)},
		{Name: "Created by", Value: item.CreatedBy.String()},
		{Name: "Updated", Value: item.UpdatedAt.Format(time.RFC3339)},
		{Name: "Updated by", Value: item.UpdatedBy.String()},
	}
	for _, key := range item.Meta.Keys() {
		fields = append(fields, render.Field{Name: "Meta " + key, Value: item.Meta[key]})
	}
	return append(fields, render.Field{Name: "Notes", Value: item.Notes})
}
