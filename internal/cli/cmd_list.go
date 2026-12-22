package cli

import (
	"context"
	"fmt"

	"github.com/spf13/pflag"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/cli/render"
	"github.com/zion-off/blanc/internal/domain"
)

type listLs struct {
	jsonFlag
	archived bool
	all      bool
}

func (c *listLs) Spec() Spec {
	return Spec{Name: "list ls", Summary: "show the lists with their item counts", MaxArgs: 0}
}

func (c *listLs) Bind(fs *pflag.FlagSet) {
	fs.BoolVar(&c.archived, "archived", false, "show the archived lists instead of the active ones")
	fs.BoolVar(&c.all, "all", false, "show the active and the archived lists")
	c.bindJSON(fs)
}

func (c *listLs) Run(ctx context.Context, call *Call) error {
	if c.archived && c.all {
		return usagef("list ls: pass --archived or --all, not both")
	}
	svc, err := call.Services(ctx)
	if err != nil {
		return err
	}
	all, err := svc.Lists.Summaries(ctx)
	if err != nil {
		return err
	}
	summaries := c.shown(all)
	if c.JSON {
		views := make([]listSummaryView, 0, len(summaries))
		for _, s := range summaries {
			views = append(views, newListSummaryView(s))
		}
		return call.WriteJSON(views)
	}
	if len(summaries) == 0 {
		call.Notice(c.emptyNotice())
		return nil
	}
	return call.WriteTable(c.table(summaries))
}

// table shows the lists with their item counts and, when it holds both
// kinds, whether each list is archived.
func (c *listLs) table(summaries []domain.ListSummary) render.Table {
	table := render.Table{Headers: []string{"id", "name", "assignee", "open", "active", "closed"}}
	if c.all {
		table.Headers = append(table.Headers, "archived")
	}
	for _, s := range summaries {
		row := []string{formatID(s.ID), s.Name, s.Assignee, fmt.Sprint(s.Open), fmt.Sprint(s.Active), fmt.Sprint(s.Closed)}
		if c.all {
			row = append(row, fmt.Sprint(s.Archived))
		}
		table.Rows = append(table.Rows, row)
	}
	return table
}

func (c *listLs) shown(all []domain.ListSummary) []domain.ListSummary {
	if c.all {
		return all
	}
	active, archived := domain.PartitionArchived(all)
	if c.archived {
		return archived
	}
	return active
}

func (c *listLs) emptyNotice() string {
	if c.archived {
		return "no archived lists; archive one with 'blanc list archive LIST'"
	}
	return "no lists yet; create one with 'blanc list add NAME'"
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
	retentionChange
	name, assignee          string
	autoArchive, autoDelete switchFlag
	meta                    metaEditFlags
}

func (c *listEdit) Spec() Spec {
	return Spec{
		Name: "list edit", Args: "LIST", Summary: "rename a list or change its assignee, retention switches or metadata",
		Notes:   "A new list has both retention switches on. --auto-archive off keeps the list out of the archive, and --auto-delete off keeps it once it is archived. See 'blanc retention --help'.",
		MinArgs: 1, MaxArgs: 1,
	}
}

func (c *listEdit) Bind(fs *pflag.FlagSet) {
	fs.StringVar(&c.name, "name", "", "new list `NAME`")
	fs.StringVarP(&c.assignee, "assignee", "a", "", "assign the list to `USER` (empty clears)")
	fs.Var(&c.autoArchive, "auto-archive", "let retention archive the list when it is idle")
	fs.Var(&c.autoDelete, "auto-delete", "let retention delete the list once it has been archived long enough")
	c.meta.bind(fs)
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
	patch.AutoArchive = c.autoArchive.value()
	patch.AutoDelete = c.autoDelete.value()
	meta, err := c.meta.patch()
	if err != nil {
		return patch, err
	}
	patch.Meta = meta
	if patch.Empty() {
		return patch, usagef("list edit: nothing to change; pass --name, --assignee, --auto-archive, --auto-delete, --meta or --unset-meta")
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
	updated, err := svc.Lists.Update(ctx, list, patch)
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
	if err := svc.Lists.Delete(ctx, list); err != nil {
		return err
	}
	call.Confirm("deleted list %d %q", list.ID, list.Name)
	return nil
}

type listArchive struct{ jsonFlag }

func (c *listArchive) Spec() Spec {
	return Spec{
		Name: "list archive", Args: "LIST", Summary: "hide a list; retention deletes it later unless auto-delete is off",
		Notes:   fmt.Sprintf("The items stay and the list can still be addressed by name or id. Retention deletes a list that has stayed archived long enough, %d days by default. To keep it, run 'blanc list edit LIST --auto-delete off'. See 'blanc retention --help'.", app.DefaultDeleteAfterDays),
		MinArgs: 1, MaxArgs: 1,
	}
}

func (c *listArchive) Bind(fs *pflag.FlagSet) { c.bindJSON(fs) }

func (c *listArchive) Run(ctx context.Context, call *Call) error {
	return setArchived(ctx, call, c.JSON, true)
}

type listUnarchive struct {
	jsonFlag
	retentionChange
}

func (c *listUnarchive) Spec() Spec {
	return Spec{
		Name: "list unarchive", Args: "LIST", Summary: "bring an archived list back",
		Notes:   "Unarchiving counts as activity, so retention waits the whole idle period again before it can archive the list.",
		MinArgs: 1, MaxArgs: 1,
	}
}

func (c *listUnarchive) Bind(fs *pflag.FlagSet) { c.bindJSON(fs) }

func (c *listUnarchive) Run(ctx context.Context, call *Call) error {
	return setArchived(ctx, call, c.JSON, false)
}

func setArchived(ctx context.Context, call *Call, asJSON, archived bool) error {
	svc, err := call.Services(ctx)
	if err != nil {
		return err
	}
	list, err := resolveList(ctx, svc, call.Args[0])
	if err != nil {
		return err
	}
	updated, err := svc.Lists.SetArchived(ctx, list, archived)
	if err != nil {
		return err
	}
	verb := "archived"
	if !archived {
		verb = "unarchived"
	}
	return call.Result(asJSON, newListView(updated), nil, fmt.Sprintf("%s list %d %q", verb, updated.ID, updated.Name))
}
