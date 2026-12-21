package tui

import (
	"context"
	"log/slog"
	"time"

	tea "charm.land/bubbletea/v2"
	"golang.org/x/sync/errgroup"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

const serviceTimeout = 10 * time.Second

// subscriber opens the subscription to the store's changes.
type subscriber interface {
	open(ctx context.Context) app.Subscription
}

type loader struct {
	ctx      context.Context
	lists    ListService
	items    ItemService
	statuses StatusService
	live     subscriber
	log      *slog.Logger
}

func (l *loader) boot(spec ViewSpec) tea.Cmd {
	return func() tea.Msg {
		msg := bootMsg{sub: l.live.open(l.ctx)}
		started := time.Now()
		msg.err = l.together(
			func(ctx context.Context) (err error) {
				msg.summaries, err = l.lists.Summaries(ctx)
				return err
			},
			func(ctx context.Context) (err error) {
				msg.statuses, err = l.statuses.All(ctx)
				return err
			},
		)
		if msg.err != nil {
			l.log.Error("initial load failed", "error", msg.err)
			return msg
		}
		view := resolveView(spec, msg.summaries, l.log)
		msg.ids, msg.maxID, msg.follow, msg.warnings = view.ids, view.maxID, view.follow, view.warnings
		l.log.Debug("initial load finished", "lists", len(msg.summaries), "took", time.Since(started))
		return msg
	}
}

func (l *loader) load(p reloadPlan, lists []int64, settles ...*job) tea.Cmd {
	return func() tea.Msg {
		started := time.Now()
		msg := loadedMsg{plan: p, settles: settles}
		var reads []func(ctx context.Context) error
		if p.summaries {
			reads = append(reads, func(ctx context.Context) (err error) {
				msg.summaries, err = l.lists.Summaries(ctx)
				return err
			})
		}
		if p.statuses {
			reads = append(reads, func(ctx context.Context) (err error) {
				msg.statuses, err = l.statuses.All(ctx)
				return err
			})
		}
		if len(lists) > 0 {
			reads = append(reads, func(ctx context.Context) (err error) {
				msg.items, err = l.readLists(ctx, lists)
				return err
			})
		}
		msg.err = l.together(reads...)
		attrs := []any{"summaries", p.summaries, "statuses", p.statuses, "lists", len(lists)}
		if msg.err != nil {
			l.log.Error("reload failed", append(attrs, "error", msg.err)...)
		} else {
			l.log.Debug("reloaded", append(attrs, "took", time.Since(started))...)
		}
		return msg
	}
}

// together runs reads at the same time under one deadline and returns the
// first error.
func (l *loader) together(reads ...func(ctx context.Context) error) error {
	ctx, cancel := context.WithTimeout(l.ctx, serviceTimeout)
	defer cancel()
	group, groupCtx := errgroup.WithContext(ctx)
	for _, read := range reads {
		group.Go(func() error { return read(groupCtx) })
	}
	return group.Wait()
}

func (l *loader) readLists(ctx context.Context, ids []int64) (map[int64][]domain.Item, error) {
	lists, err := l.items.ByLists(ctx, domain.ListsOf(ids...), domain.ItemFilter{})
	if err != nil {
		return nil, err
	}
	out := make(map[int64][]domain.Item, len(lists))
	for _, list := range lists {
		out[list.ListID] = list.Items
	}
	return out, nil
}
