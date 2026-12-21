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

const (
	serviceTimeout     = 10 * time.Second
	maxConcurrentLoads = 8
)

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
		ctx, cancel := context.WithTimeout(l.ctx, serviceTimeout)
		defer cancel()
		started := time.Now()
		group, groupCtx := errgroup.WithContext(ctx)
		group.Go(func() (err error) {
			msg.summaries, err = l.lists.Summaries(groupCtx)
			return err
		})
		group.Go(func() (err error) {
			msg.statuses, err = l.statuses.All(groupCtx)
			return err
		})
		if msg.err = group.Wait(); msg.err != nil {
			l.log.Error("initial load failed", "error", msg.err)
			return msg
		}
		view := resolveView(spec, msg.summaries, l.log)
		msg.ids, msg.maxID, msg.follow, msg.warnings = view.ids, view.maxID, view.follow, view.warnings
		l.log.Debug("initial load finished", "lists", len(msg.summaries), "took", time.Since(started))
		return msg
	}
}

func (l *loader) load(p reloadPlan, queries []itemQuery, settles ...*job) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(l.ctx, serviceTimeout)
		defer cancel()
		started := time.Now()
		msg := loadedMsg{plan: p, settles: settles}
		group, groupCtx := errgroup.WithContext(ctx)
		group.SetLimit(maxConcurrentLoads)
		if p.summaries {
			group.Go(func() (err error) {
				msg.summaries, err = l.lists.Summaries(groupCtx)
				return err
			})
		}
		if p.statuses {
			group.Go(func() (err error) {
				msg.statuses, err = l.statuses.All(groupCtx)
				return err
			})
		}
		results := make([]itemsResult, len(queries))
		for i, q := range queries {
			group.Go(func() (err error) {
				results[i].text = q.text
				results[i].items, err = l.items.ByList(groupCtx, q.listID, domain.ItemFilter{Text: q.text})
				return err
			})
		}
		err := group.Wait()
		if len(queries) > 0 && err == nil {
			msg.items = make(map[int64]itemsResult, len(queries))
			for i, q := range queries {
				msg.items[q.listID] = results[i]
			}
		}
		msg.err = err
		if err != nil {
			l.log.Error("reload failed", "summaries", p.summaries, "statuses", p.statuses, "lists", len(queries), "error", err)
		} else {
			l.log.Debug("reloaded", "summaries", p.summaries, "statuses", p.statuses, "lists", len(queries), "took", time.Since(started))
		}
		return msg
	}
}
