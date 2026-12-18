package cli

import (
	"context"
	"fmt"

	"github.com/spf13/pflag"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

type watch struct{ jsonFlag }

func (c *watch) Spec() Spec {
	return Spec{
		Name:    "watch",
		Args:    "[LIST]",
		Summary: "print changes as they happen, one per line, until interrupted",
		Notes:   "Columns: entity, operation, list id, reference. Without LIST every list is watched.",
		MaxArgs: 1,
	}
}

func (c *watch) Bind(fs *pflag.FlagSet) { c.bindJSON(fs) }

func (c *watch) Run(ctx context.Context, call *Call) error {
	svc, err := call.Services(ctx)
	if err != nil {
		return err
	}
	scope, err := c.scope(ctx, svc, call.Args)
	if err != nil {
		return err
	}
	sub, err := svc.Changes.Subscribe(ctx)
	if err != nil {
		return fmt.Errorf("watch for changes: %w", err)
	}
	defer sub.Close()
	sub.Watch(scope)
	return c.stream(ctx, call, sub)
}

func (c *watch) scope(ctx context.Context, svc *app.Services, args []string) (domain.ChangeScope, error) {
	if len(args) == 0 {
		return domain.ChangeScope{AllLists: true}, nil
	}
	list, err := resolveList(ctx, svc, args[0])
	if err != nil {
		return domain.ChangeScope{}, err
	}
	return domain.ChangeScope{ListIDs: []int64{list.ID}}, nil
}

func (c *watch) stream(ctx context.Context, call *Call, sub app.Subscription) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case change, open := <-sub.Changes():
			if !open {
				return nil
			}
			if err := c.print(call, change); err != nil {
				return err
			}
		}
	}
}

func (c *watch) print(call *Call, change domain.Change) error {
	if c.JSON {
		return call.WriteJSON(newChangeView(change))
	}
	_, err := fmt.Fprintf(call.Env.Stdout, "%s\t%s\t%d\t%s\n", change.Entity, change.Op, change.ListID, change.Ref)
	return err
}
