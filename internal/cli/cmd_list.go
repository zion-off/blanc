package cli

import (
	"context"
	"fmt"

	"github.com/spf13/pflag"

	"github.com/zion-off/blanc/internal/cli/render"
	"github.com/zion-off/blanc/internal/domain"
)

type listLs struct{ jsonFlag }

func (c *listLs) Spec() Spec {
	return Spec{Name: "list ls", Summary: "show all lists with their item counts", MaxArgs: 0}
}

func (c *listLs) Bind(fs *pflag.FlagSet) { c.bindJSON(fs) }

func (c *listLs) Run(ctx context.Context, call *Call) error {
	svc, err := call.Services(ctx)
	if err != nil {
		return err
	}
	summaries, err := svc.Lists.Summaries(ctx)
	if err != nil {
		return err
	}
	if c.JSON {
		views := make([]listSummaryView, 0, len(summaries))
		for _, s := range summaries {
			views = append(views, newListSummaryView(s))
		}
		return call.WriteJSON(views)
	}
	if len(summaries) == 0 {
		call.Notice("no lists yet; create one with 'blanc list add NAME'")
		return nil
	}
	table := render.Table{Headers: []string{"id", "name", "assignee", "open", "active", "closed"}}
	for _, s := range summaries {
		table.Rows = append(table.Rows, []string{
			formatID(s.ID), s.Name, s.Assignee, fmt.Sprint(s.Open), fmt.Sprint(s.Active), fmt.Sprint(s.Closed),
		})
	}
	return call.WriteTable(table)
}

type listAdd struct {
	jsonFlag
	assignee string
}

func (c *listAdd) Spec() Spec {
	return Spec{Name: "list add", Args: "NAME", Summary: "create a list", MinArgs: 1, MaxArgs: 1}
}

func (c *listAdd) Bind(fs *pflag.FlagSet) {
	fs.StringVarP(&c.assignee, "assignee", "a", "", "assign the list to `USER`")
	c.bindJSON(fs)
}

func (c *listAdd) Run(ctx context.Context, call *Call) error {
	svc, err := call.Services(ctx)
	if err != nil {
		return err
	}
	list, err := svc.Lists.Create(ctx, call.Args[0], c.assignee)
	if err != nil {
		return err
	}
	return call.Result(c.JSON, newListView(list), []string{formatID(list.ID)}, fmt.Sprintf("added list %d %q", list.ID, list.Name))
}

type listEdit struct {
	jsonFlag
	name, assignee string
}

func (c *listEdit) Spec() Spec {
	return Spec{Name: "list edit", Args: "LIST", Summary: "rename a list or change its assignee", MinArgs: 1, MaxArgs: 1}
}

func (c *listEdit) Bind(fs *pflag.FlagSet) {
	fs.StringVar(&c.name, "name", "", "new list `NAME`")
	fs.StringVarP(&c.assignee, "assignee", "a", "", "assign the list to `USER` (empty clears)")
	c.bindJSON(fs)
}

func (c *listEdit) patch(call *Call) (domain.ListPatch, error) {
	var patch domain.ListPatch
	if call.Changed("name") {
		patch.Name = &c.name
	}
	if call.Changed("assignee") {
		patch.Assignee = &c.assignee
	}
	if patch.Name == nil && patch.Assignee == nil {
		return patch, usagef("list edit: nothing to change; pass --name or --assignee")
	}
	return patch, nil
}

func (c *listEdit) Run(ctx context.Context, call *Call) error {
	patch, err := c.patch(call)
	if err != nil {
		return err
	}
	svc, err := call.Services(ctx)
	if err != nil {
		return err
	}
	list, err := resolveList(ctx, svc, call.Args[0])
	if err != nil {
		return err
	}
	updated, err := svc.Lists.Update(ctx, list.ID, patch)
	if err != nil {
		return err
	}
	return call.Result(c.JSON, newListView(updated), nil, fmt.Sprintf("updated list %d %q", updated.ID, updated.Name))
}

type listRm struct{ yesFlag }

func (c *listRm) Spec() Spec {
	return Spec{Name: "list rm", Args: "LIST", Summary: "delete a list and all its items", MinArgs: 1, MaxArgs: 1}
}

func (c *listRm) Bind(fs *pflag.FlagSet) { c.bindYes(fs) }

func (c *listRm) Run(ctx context.Context, call *Call) error {
	svc, err := call.Services(ctx)
	if err != nil {
		return err
	}
	list, err := resolveList(ctx, svc, call.Args[0])
	if err != nil {
		return err
	}
	action := fmt.Sprintf("delete list %q", list.Name)
	if err := call.confirmDestructive(ctx, c.Yes, action, action+" and all its items?"); err != nil {
		return err
	}
	if err := svc.Lists.Delete(ctx, list.ID); err != nil {
		return err
	}
	call.Confirm("deleted list %d %q", list.ID, list.Name)
	return nil
}
