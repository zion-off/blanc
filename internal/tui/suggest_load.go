package tui

import (
	"context"
	"log/slog"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/app"
)

type suggestionsMsg struct {
	to   *suggestionMenu
	live func() bool
	all  []app.Suggestion
}

type suggester struct {
	ctx       context.Context
	assignees AssigneeService
	log       *slog.Logger
}

func (s *suggester) load(subject app.Subject, to *suggestionMenu, live func() bool) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(s.ctx, serviceTimeout)
		defer cancel()
		started := time.Now()
		all, err := s.assignees.Suggest(ctx, subject, "")
		if err != nil {
			s.log.Warn("assignee suggestions unavailable", "error", err, "took", time.Since(started))
			return nil
		}
		s.log.Debug("assignee suggestions loaded", "count", len(all), "took", time.Since(started))
		return suggestionsMsg{to: to, live: live, all: all}
	}
}

func (s *suggester) deliver(msg suggestionsMsg) {
	if !msg.live() {
		s.log.Debug("assignee suggestions dropped; the field is closed", "count", len(msg.all))
		return
	}
	msg.to.offer(msg.all)
}
