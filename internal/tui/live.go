package tui

import (
	"log/slog"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

const reloadDebounce = 12 * time.Millisecond

type liveSync struct {
	sub    app.Subscription
	log    *slog.Logger
	scope  domain.ChangeScope
	set    bool
	closed bool
}

func newLiveSync(sub app.Subscription, log *slog.Logger) *liveSync {
	return &liveSync{sub: sub, log: log.With("component", "live")}
}

func (l *liveSync) active() bool { return l.sub != nil && !l.closed }

func (l *liveSync) wait() tea.Cmd {
	if !l.active() {
		return nil
	}
	ch := l.sub.Changes()
	return func() tea.Msg {
		change, ok := <-ch
		if !ok {
			return feedClosedMsg{}
		}
		return changeMsg{change: change}
	}
}

func (l *liveSync) markClosed() {
	l.closed = true
	l.log.Warn("change feed closed; live updates are off")
}

func (l *liveSync) watch(scope domain.ChangeScope) {
	if !l.active() {
		return
	}
	scope.ListIDs = slices.Clone(scope.ListIDs)
	slices.Sort(scope.ListIDs)
	scope.ListIDs = slices.Compact(scope.ListIDs)
	if l.set && l.scope.AllLists == scope.AllLists && slices.Equal(l.scope.ListIDs, scope.ListIDs) {
		return
	}
	l.scope, l.set = scope, true
	l.sub.Watch(scope)
	l.log.Debug("watching lists", "all_lists", scope.AllLists, "list_ids", scope.ListIDs)
}

func (l *liveSync) close() {
	if l.sub != nil {
		_ = l.sub.Close()
	}
}

type reloadScheduler struct {
	pending reloadPlan
	armed   bool
}

func (s *reloadScheduler) request(p reloadPlan) tea.Cmd {
	s.pending.merge(p)
	if s.armed {
		return nil
	}
	s.armed = true
	return tea.Tick(reloadDebounce, func(time.Time) tea.Msg { return reloadTickMsg{} })
}

func (s *reloadScheduler) take() reloadPlan {
	p := s.pending
	s.pending, s.armed = reloadPlan{}, false
	return p
}
