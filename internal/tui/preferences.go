package tui

import "log/slog"

// Preferences is what the view remembers between runs on this machine.
type Preferences interface {
	inspectorWidths
	autoHideSwitches
	columnVisibility
	layoutChoices
}

type inspectorWidths interface {
	InspectorWidth() (int, error)
	SetInspectorWidth(width int) error
}

// autoHideSwitches holds the lists whose auto-hide switch is off.
type autoHideSwitches interface {
	AutoHideOff() ([]int64, error)
	SetAutoHide(listID int64, on bool) error
}

type noPreferences struct{}

func (noPreferences) InspectorWidth() (int, error) { return 0, nil }

func (noPreferences) SetInspectorWidth(int) error { return nil }

func (noPreferences) AutoHideOff() ([]int64, error) { return nil, nil }

func (noPreferences) SetAutoHide(int64, bool) error { return nil }

func (noPreferences) HiddenStatuses() ([]string, error) { return nil, nil }

func (noPreferences) SetStatusesHidden([]string, bool) error { return nil }

func (noPreferences) InspectorHidden() (bool, error) { return false, nil }

func (noPreferences) SetInspectorHidden(bool) error { return nil }

func (noPreferences) BoardOpen() (bool, error) { return false, nil }

func (noPreferences) SetBoardOpen(bool) error { return nil }

type inspectorMemory struct {
	prefs inspectorWidths
	saved int
	log   *slog.Logger
}

func newInspectorMemory(prefs inspectorWidths, log *slog.Logger) *inspectorMemory {
	return &inspectorMemory{prefs: prefs, log: log}
}

func (m *inspectorMemory) restore() int {
	width, err := m.prefs.InspectorWidth()
	if err != nil {
		m.log.Warn("inspector width not restored", "error", err)
		return 0
	}
	m.saved = width
	if width > 0 {
		m.log.Debug("inspector width restored", "width", width)
	}
	return width
}

func (m *inspectorMemory) remember(width int) {
	if width == m.saved {
		return
	}
	if err := m.prefs.SetInspectorWidth(width); err != nil {
		m.log.Warn("inspector width not saved", "width", width, "error", err)
		return
	}
	m.saved = width
	m.log.Debug("inspector width saved", "width", width)
}
