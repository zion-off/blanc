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

// loader reads from the store. Every read of several lists is one ByLists
// call.
type loader struct {
	ctx      context.Context
	lists    ListService
	items    ItemService
	statuses StatusService
	live     subscriber
	log      *slog.Logger
}

// boot subscribes to the store's changes and then reads the lists, the
// statuses and the items of every list at once, so the reads take one round
// trip and every change after them reaches the view.
func (l *loader) boot() tea.Cmd {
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
			func(ctx context.Context) (err error) {
				msg.items, err = l.items.ByLists(ctx, domain.ListScope{AllLists: true}, domain.ItemFilter{})
				return err
			},
		)
		if msg.err != nil {
			l.log.Error("initial load failed", "error", msg.err)
			return msg
		}
		l.log.Debug("initial load finished", "lists", len(msg.summaries), "took", time.Since(started))
		return msg
	}
}

func (l *loader) load(req loadRequest, settles ...*job) tea.Cmd {
	return func() tea.Msg {
		started := time.Now()
		msg := loadedMsg{req: req, settles: settles}
		var reads []func(ctx context.Context) error
		if req.summaries != 0 {
			reads = append(reads, func(ctx context.Context) (err error) {
				msg.summaries, err = l.lists.Summaries(ctx)
				return err
			})
		}
		if req.statuses != 0 {
			reads = append(reads, func(ctx context.Context) (err error) {
				msg.statuses, err = l.statuses.All(ctx)
				return err
			})
		}
		if len(req.lists) > 0 {
			reads = append(reads, func(ctx context.Context) (err error) {
				msg.items, err = l.readLists(ctx, req.lists)
				return err
			})
		}
		msg.err = l.together(reads...)
		attrs := []any{"summaries", req.summaries != 0, "statuses", req.statuses != 0, "lists", len(req.lists)}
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

func (l *loader) readLists(ctx context.Context, reads []listRead) (map[int64][]domain.Item, error) {
	ids := make([]int64, len(reads))
	for i, r := range reads {
		ids[i] = r.listID
	}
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
