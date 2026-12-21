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
	if patch.Status != nil {
		if err := requireStatus(ctx, svc, *patch.Status); err != nil {
			return err
		}
	}
	item, err := svc.Items.Get(ctx, id)
	if err != nil {
		return withHint(err, itemHint)
	}
	written, err := svc.Items.Update(ctx, []domain.Item{item}, patch)
	if err != nil {
		return err
	}
	updated := written.Items[0]
	return call.Result(c.JSON, newItemView(updated), nil, fmt.Sprintf("updated item %d", updated.ID))
}

type transition struct {
	decide func(ctx context.Context, svc *app.Services, item domain.Item) (target, skip string, err error)
	done   func(item domain.Item) string
}

func applyTransition(ctx context.Context, call *Call, ids []int64, t transition) error {
	svc, err := call.Services(ctx)
	if err != nil {
		return err
	}
	for _, id := range ids {
		item, err := svc.Items.Get(ctx, id)
		if err != nil {
			return withHint(err, itemHint)
		}
		target, skip, err := t.decide(ctx, svc, item)
		if err != nil {
			return err
		}
		if skip != "" {
			call.Confirm("%s", skip)
			continue
		}
		written, err := svc.Items.Update(ctx, []domain.Item{item}, domain.ItemPatch{Status: &target})
		if err != nil {
			return err
		}
		call.Confirm("%s", t.done(written.Items[0]))
	}
	return nil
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
		decide: func(_ context.Context, _ *app.Services, item domain.Item) (string, string, error) {
			if item.Status == domain.StatusDone {
				return "", fmt.Sprintf("item %d is already done", item.ID), nil
			}
			return domain.StatusDone, "", nil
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
		decide: func(ctx context.Context, svc *app.Services, item domain.Item) (string, string, error) {
			current, err := svc.Statuses.Get(ctx, item.Status)
			if err != nil {
				return "", "", err
			}
			if !current.Closed() {
				return "", fmt.Sprintf("item %d is already open", item.ID), nil
			}
			return domain.StatusTodo, "", nil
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
		decide: func(ctx context.Context, svc *app.Services, item domain.Item) (string, string, error) {
			if err := requireStatus(ctx, svc, status); err != nil {
				return "", "", err
			}
			if item.Status == status {
				return "", fmt.Sprintf("item %d already has status %s", item.ID, status), nil
			}
			return status, "", nil
		},
		done: func(item domain.Item) string { return fmt.Sprintf("item %d is now %s", item.ID, item.Status) },
	})
}
