package cli

import (
	"context"
	"fmt"

	"github.com/spf13/pflag"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

type itemEdit struct {
	jsonFlag
	title, notes, status, assignee string
	createdBy                      string
	meta                           metaEditFlags
}

func (c *itemEdit) Spec() Spec {
	return Spec{Name: "item edit", Args: "ID", Summary: "change the title, notes, status, assignee, creator or metadata of an item", MinArgs: 1, MaxArgs: 1}
}

func (c *itemEdit) Bind(fs *pflag.FlagSet) {
	fs.StringVar(&c.title, "title", "", "new `TITLE`")
	fs.StringVarP(&c.notes, "notes", "n", "", "new notes `TEXT` (empty clears)")
	fs.StringVarP(&c.status, "status", "s", "", "new status `KEY`")
	fs.StringVarP(&c.assignee, "assignee", "a", "", "assign to `USER` (empty clears)")
	fs.StringVar(&c.createdBy, "created-by", "", "record `NAME` as the creator of the item")
	c.meta.bind(fs)
	c.bindJSON(fs)
}

func (c *itemEdit) patch(call *Call) (domain.ItemPatch, error) {
	var patch domain.ItemPatch
	set := func(flag string, target **string, value *string) {
		if call.Changed(flag) {
			*target = value
		}
	}
	set("title", &patch.Title, &c.title)
	set("notes", &patch.Notes, &c.notes)
	set("status", &patch.Status, &c.status)
	set("assignee", &patch.Assignee, &c.assignee)
	if call.Changed("created-by") {
		creator, err := domain.ParseAuthor(c.createdBy)
		if err != nil {
			return patch, fmt.Errorf("--created-by: %w", err)
		}
		patch.Creator = &creator
	}
	meta, err := c.meta.patch()
	if err != nil {
		return patch, err
	}
	patch.Meta = meta
	if patch.Empty() {
		return patch, usagef("item edit: nothing to change; pass --title, --notes, --status, --assignee, --created-by, --meta or --unset-meta")
	}
	return patch, nil
}

func (c *itemEdit) Run(ctx context.Context, call *Call) error {
	id, err := parseID("item", call.Args[0])
	if err != nil {
		return err
	}
	patch, err := c.patch(call)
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
	written, err := svc.Items.Update(ctx, []domain.Item{item}, patch)
	if err != nil {
		return withHint(err, writeHint(err))
	}
	updated := written.Items[0]
	return call.Result(c.JSON, newItemView(updated), nil, fmt.Sprintf("updated item %d", updated.ID))
}

// transition gives items one status. skip says why an item keeps the one
// it has, or "" to change it.
type transition struct {
	target string
	skip   func(ctx context.Context, svc *app.Services, item domain.Item) (string, error)
	done   func(item domain.Item) string
}

// applyTransition reads the items with one request and changes those that
// need it with another, all or nothing.
func applyTransition(ctx context.Context, call *Call, ids []int64, t transition) error {
	svc, err := call.Services(ctx)
	if err != nil {
		return err
	}
	items, err := svc.Items.GetMany(ctx, distinct(ids))
	if err != nil {
		return withHint(err, itemHint)
	}
	plan, err := t.plan(ctx, svc, items)
	if err != nil {
		return err
	}
	written, err := svc.Items.Update(ctx, plan.changing, domain.ItemPatch{Status: &t.target})
	if err != nil {
		plan.report(call, t.done, nil)
		return plan.failure(err)
	}
	plan.report(call, t.done, written.Items)
	return nil
}

// transitionPlan is what a transition does to the items a command names:
// the items it changes, and why it skips each of the others.
type transitionPlan struct {
	items    []domain.Item
	changing []domain.Item
	skips    map[int64]string
}

func (t transition) plan(ctx context.Context, svc *app.Services, items []domain.Item) (transitionPlan, error) {
	plan := transitionPlan{items: items, skips: map[int64]string{}}
	for _, item := range items {
		skip, err := t.skip(ctx, svc, item)
		if err != nil {
			return transitionPlan{}, err
		}
		if skip != "" {
			plan.skips[item.ID] = skip
			continue
		}
		plan.changing = append(plan.changing, item)
	}
	return plan, nil
}

// report confirms, in the order the command names the items, why each
// skipped item keeps its status and, with done, each written item.
func (p transitionPlan) report(call *Call, done func(domain.Item) string, written []domain.Item) {
	changed := map[int64]domain.Item{}
	for _, it := range written {
		changed[it.ID] = it
	}
	for _, item := range p.items {
		if skip, ok := p.skips[item.ID]; ok {
			call.Confirm("%s", skip)
		} else if it, ok := changed[item.ID]; ok {
			call.Confirm("%s", done(it))
		}
	}
}

// failure words a failed write of the plan's changes, which changed
// nothing.
func (p transitionPlan) failure(err error) error {
	named := func(i int) string { return fmt.Sprintf("item %d", p.changing[i].ID) }
	return failedEntry(withHint(err, writeHint(err)), len(p.items), named, "no items were changed")
}

type itemDone struct{}

func (c *itemDone) Spec() Spec {
	return Spec{Name: "item done", Args: "ID...", Summary: "mark items done", MinArgs: 1, MaxArgs: -1}
}

func (c *itemDone) Bind(fs *pflag.FlagSet) {}

func (c *itemDone) Run(ctx context.Context, call *Call) error {
	ids, err := parseIDs("item", call.Args)
	if err != nil {
		return err
	}
	return applyTransition(ctx, call, ids, transition{
		target: domain.StatusDone,
		skip: func(_ context.Context, _ *app.Services, item domain.Item) (string, error) {
			if item.Status == domain.StatusDone {
				return fmt.Sprintf("item %d is already done", item.ID), nil
			}
			return "", nil
		},
		done: func(item domain.Item) string { return fmt.Sprintf("item %d marked done", item.ID) },
	})
}

type itemReopen struct{}

func (c *itemReopen) Spec() Spec {
	return Spec{Name: "item reopen", Args: "ID...", Summary: "move finished items back to todo", MinArgs: 1, MaxArgs: -1}
}

func (c *itemReopen) Bind(fs *pflag.FlagSet) {}

func (c *itemReopen) Run(ctx context.Context, call *Call) error {
	ids, err := parseIDs("item", call.Args)
	if err != nil {
		return err
	}
	return applyTransition(ctx, call, ids, transition{
		target: domain.StatusTodo,
		skip: func(ctx context.Context, svc *app.Services, item domain.Item) (string, error) {
			current, err := svc.Statuses.Get(ctx, item.Status)
			if err != nil {
				return "", err
			}
			if !current.Closed() {
				return fmt.Sprintf("item %d is already open", item.ID), nil
			}
			return "", nil
		},
		done: func(item domain.Item) string { return fmt.Sprintf("item %d reopened", item.ID) },
	})
}

type itemSetStatus struct{}

func (c *itemSetStatus) Spec() Spec {
	return Spec{Name: "item set-status", Args: "ID STATUS", Summary: "set the status of an item", MinArgs: 2, MaxArgs: 2}
}

func (c *itemSetStatus) Bind(fs *pflag.FlagSet) {}

func (c *itemSetStatus) Run(ctx context.Context, call *Call) error {
	id, err := parseID("item", call.Args[0])
	if err != nil {
		return err
	}
	status := call.Args[1]
	return applyTransition(ctx, call, []int64{id}, transition{
		target: status,
		skip: func(_ context.Context, _ *app.Services, item domain.Item) (string, error) {
			if item.Status == status {
				return fmt.Sprintf("item %d already has status %s", item.ID, status), nil
			}
			return "", nil
		},
		done: func(item domain.Item) string { return fmt.Sprintf("item %d is now %s", item.ID, item.Status) },
	})
}
