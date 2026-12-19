package tui

import (
	"context"
	"log/slog"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/app"
)

type suggestionFeed struct {
	ctx     context.Context
	to      *suggestionMenu
	updates <-chan app.SuggestionUpdate
	stop    context.CancelFunc
	started time.Time
}

func (f *suggestionFeed) next() tea.Msg {
	update, ok := <-f.updates
	return suggestionsMsg{feed: f, update: update, closed: !ok}
}

type suggestionsMsg struct {
	feed   *suggestionFeed
	update app.SuggestionUpdate
	closed bool
}

type suggester struct {
	menus     context.Context
	assignees AssigneeService
	log       *slog.Logger
}

func (s *suggester) load(subject app.Subject, to *suggestionMenu) (tea.Cmd, func()) {
	ctx, stop := context.WithCancel(s.menus)
	feed := &suggestionFeed{ctx: ctx, to: to, updates: s.assignees.Suggest(ctx, subject, ""), stop: stop, started: time.Now()}
	return feed.next, stop
}

func (s *suggester) deliver(msg suggestionsMsg) tea.Cmd {
	feed := msg.feed
	switch {
	case msg.closed:
		feed.stop()
		return nil
	case feed.ctx.Err() != nil:
		s.log.Debug("assignee suggestions dropped; the menu is closed", "count", len(msg.update.All), "loading", msg.update.Loading, "took", time.Since(feed.started))
		return nil
	}
	feed.to.update(msg.update.All, msg.update.Loading)
	return feed.next
}
