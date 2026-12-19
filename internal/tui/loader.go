package tui

import (
	"context"
	"log/slog"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/domain"
)

const serviceTimeout = 10 * time.Second

type loader struct {
	ctx      context.Context
	lists    ListService
	items    ItemService
	statuses StatusService
	log      *slog.Logger
}

func (l *loader) boot(spec ViewSpec) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(l.ctx, serviceTimeout)
		defer cancel()
		msg := bootMsg{}
		if msg.summaries, msg.err = l.lists.Summaries(ctx); msg.err != nil {
			l.log.Error("initial load failed", "error", msg.err)
			return msg
		}
		if msg.statuses, msg.err = l.statuses.All(ctx); msg.err != nil {
			l.log.Error("initial load failed", "error", msg.err)
			return msg
		}
		active, _ := domain.PartitionArchived(msg.summaries)
		view := resolveView(ctx, l.lists, spec, active, l.log)
		msg.ids, msg.maxID, msg.follow, msg.warnings = view.ids, view.maxID, view.follow, view.warnings
		return msg
	}
}

func (l *loader) load(p reloadPlan, queries []itemQuery, settles ...*job) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(l.ctx, serviceTimeout)
		defer cancel()
		started := time.Now()
		msg := loadedMsg{plan: p, settles: settles}
		var err error
		if p.summaries {
			msg.summaries, err = l.lists.Summaries(ctx)
		}
		if p.statuses && err == nil {
			msg.statuses, err = l.statuses.All(ctx)
		}
		if len(queries) > 0 && err == nil {
			msg.items = make(map[int64]itemsResult, len(queries))
			for _, q := range queries {
				var items []domain.Item
				if items, err = l.items.ByList(ctx, q.listID, domain.ItemFilter{Text: q.text}); err != nil {
					break
				}
				msg.items[q.listID] = itemsResult{text: q.text, items: items}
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
