package tui

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

const reloadDebounce = 12 * time.Millisecond

// everyList is the scope the view watches until it knows its lists.
var everyList = domain.ChangeScope{AllLists: true}

// liveSync follows the store's changes. The view subscribes and watches
// every list before its first reads go out, so no change made while it
// starts is lost.
type liveSync struct {
	feed     app.ChangeFeed
	log      *slog.Logger
	scope    domain.ChangeScope
	attached bool
	closed   bool

	// mu guards sub and shut: the start sets sub on its own goroutine.
	mu   sync.Mutex
	sub  app.Subscription
	shut bool
}

func newLiveSync(feed app.ChangeFeed, log *slog.Logger) *liveSync {
	return &liveSync{feed: feed, log: log.With("component", "live")}
}

// open subscribes and watches every list. It returns nil when the store
// has no changes to follow, and the same subscription when called again.
// A store applies a watch before the requests sent after it, so every
// change committed after the reads that follow open is delivered.
func (l *liveSync) open(ctx context.Context) app.Subscription {
	if l.feed == nil {
		return nil
	}
	if sub := l.current(); sub != nil {
		return sub
	}
	sub, err := l.feed.Subscribe(ctx)
	if err != nil {
		l.log.Warn("live updates unavailable", "error", err)
		return nil
	}
	sub.Watch(everyList)
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.shut {
		_ = sub.Close()
		return nil
	}
	l.sub = sub
	return sub
}

func (l *liveSync) current() app.Subscription {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.sub
}

// attach starts taking the changes of the subscription open made, once the
// first reads are in.
func (l *liveSync) attach(sub app.Subscription) tea.Cmd {
	if sub == nil || l.attached {
		return nil
	}
	l.attached, l.scope = true, everyList
	l.log.Info("live updates on")
	return l.wait()
}

func (l *liveSync) active() bool { return l.attached && !l.closed }

func (l *liveSync) wait() tea.Cmd {
	if !l.active() {
		return nil
	}
	ch := l.current().Changes()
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
	if l.scope.AllLists == scope.AllLists && slices.Equal(l.scope.ListIDs, scope.ListIDs) {
		return
	}
	l.scope = scope
	l.current().Watch(scope)
	l.log.Debug("watching lists", "all_lists", scope.AllLists, "list_ids", scope.ListIDs)
}

// close ends the subscription, including one the start is still making.
func (l *liveSync) close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.shut = true
	if l.sub != nil {
		_ = l.sub.Close()
	}
}

type reloadScheduler struct {
	pending reloadPlan
	armed   bool
}

func (s *reloadScheduler) request(p reloadPlan) tea.Cmd {
	if p.empty() {
		return nil
	}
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
