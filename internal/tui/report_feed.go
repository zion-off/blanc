package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/app"
)

type reportFeed struct {
	progress *app.Progress
	done     chan struct{}
}

func newReportFeed() reportFeed {
	return reportFeed{progress: app.NewProgress(), done: make(chan struct{})}
}

func (f reportFeed) next(deliver func(app.Report) tea.Msg) tea.Cmd {
	return f.until(deliver, func() tea.Msg { return nil })
}

func (f reportFeed) until(deliver func(app.Report) tea.Msg, ended func() tea.Msg) tea.Cmd {
	return func() tea.Msg {
		select {
		case <-f.progress.Fresh():
			return deliver(f.progress.Newest())
		case <-f.done:
			return ended()
		}
	}
}
