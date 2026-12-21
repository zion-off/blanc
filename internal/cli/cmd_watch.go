package cli

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/spf13/pflag"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

var errFeedClosed = errors.New("watch: the change feed closed unexpectedly; the store can no longer report changes")

type watch struct{ jsonFlag }

func (c *watch) Spec() Spec {
	return Spec{
		Name:    "watch",
		Args:    "[LIST]",
		Summary: "print changes as they happen, one per line",
		Notes:   "Runs until interrupted, or until the store can no longer report changes. Columns: entity, operation, list id, reference. Without LIST every list is watched. While it runs it also applies the retention settings once an hour.",
		MaxArgs: 1,
	}
}

func (c *watch) Bind(fs *pflag.FlagSet) { c.bindJSON(fs) }

func (c *watch) Run(ctx context.Context, call *Call) error {
	rt, err := call.Runtime(ctx)
	if err != nil {
		return err
	}
	scope, err := c.scope(ctx, rt.Services, call.Args)
	if err != nil {
		return err
	}
	sub, err := rt.Services.Changes.Subscribe(ctx)
	if err != nil {
		return fmt.Errorf("watch for changes: %w", err)
	}
	defer sub.Close()
	sub.Watch(scope)
	defer keepSweeping(ctx, rt.Services.Retention)()
	log := rt.Log.With("all_lists", scope.AllLists, "list_ids", scope.ListIDs)
	return c.stream(ctx, call, sub, log)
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

func (c *watch) stream(ctx context.Context, call *Call, sub app.Subscription, log *slog.Logger) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case change, open := <-sub.Changes():
			if !open {
				return feedEnded(ctx, log)
			}
			if err := c.print(call, change); err != nil {
				return err
			}
		}
	}
}

func feedEnded(ctx context.Context, log *slog.Logger) error {
	if ctx.Err() != nil {
		return nil
	}
	log.ErrorContext(ctx, "watch stopped: change feed closed while subscribed")
	return errFeedClosed
}

func (c *watch) print(call *Call, change domain.Change) error {
	if c.JSON {
		return call.WriteJSONLine(newChangeView(change))
	}
	_, err := fmt.Fprintf(call.Env.Stdout, "%s\t%s\t%d\t%s\n", change.Entity, change.Op, change.ListID, change.Ref)
	return err
}

// keepSweeping applies the retention settings once an hour while the
// command runs. The returned function stops it and waits for it to end.
func keepSweeping(ctx context.Context, retention *app.Retention) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		retention.Keep(ctx)
	}()
	return func() {
		cancel()
		<-done
	}
}
