package tui

import "log/slog"

type layoutChoices interface {
	InspectorHidden() (bool, error)
	SetInspectorHidden(hidden bool) error
	BoardOpen() (bool, error)
	SetBoardOpen(open bool) error
}

type layoutMemory struct {
	prefs layoutChoices
	log   *slog.Logger
}

func newLayoutMemory(prefs layoutChoices, log *slog.Logger) *layoutMemory {
	return &layoutMemory{prefs: prefs, log: log}
}

func (m *layoutMemory) inspectorHidden() bool {
	hidden, err := m.prefs.InspectorHidden()
	if err != nil {
		m.log.Warn("inspector visibility not restored", "error", err)
		return false
	}
	m.log.Debug("inspector visibility restored", "open", !hidden)
	return hidden
}

func (m *layoutMemory) rememberInspector(hidden bool) {
	if err := m.prefs.SetInspectorHidden(hidden); err != nil {
		m.log.Warn("inspector visibility not saved", "open", !hidden, "error", err)
		return
	}
	m.log.Debug("inspector visibility saved", "open", !hidden)
}

func (m *layoutMemory) boardOpen() bool {
	open, err := m.prefs.BoardOpen()
	if err != nil {
		m.log.Warn("layout not restored", "error", err)
		return false
	}
	m.log.Debug("layout restored", "board", open)
	return open
}

func (m *layoutMemory) rememberBoard(open bool) {
	if err := m.prefs.SetBoardOpen(open); err != nil {
		m.log.Warn("layout not saved", "board", open, "error", err)
		return
	}
	m.log.Debug("layout saved", "board", open)
}
