package tui

import (
	"log/slog"
	"slices"
)

// columnVisibility holds the statuses whose column of the board is hidden.
type columnVisibility interface {
	HiddenStatuses() ([]string, error)
	SetStatusesHidden(keys []string, hidden bool) error
}

type columnMemory struct {
	prefs columnVisibility
	log   *slog.Logger
}

func newColumnMemory(prefs columnVisibility, log *slog.Logger) *columnMemory {
	return &columnMemory{prefs: prefs, log: log}
}

func (m *columnMemory) restore() map[string]bool {
	keys, err := m.prefs.HiddenStatuses()
	if err != nil {
		m.log.Warn("hidden columns not restored", "error", err)
	}
	hidden := make(map[string]bool, len(keys))
	for _, key := range keys {
		hidden[key] = true
	}
	if len(keys) > 0 {
		m.log.Debug("hidden columns restored", "statuses", keys)
	}
	return hidden
}

func (m *columnMemory) remember(keys []string, hidden bool) {
	if err := m.prefs.SetStatusesHidden(keys, hidden); err != nil {
		m.log.Warn("column visibility not saved", "statuses", keys, "hidden", hidden, "error", err)
		return
	}
	m.log.Debug("column visibility saved", "statuses", keys, "hidden", hidden)
}

// setShown records whether the columns of the statuses are shown, and returns
// the statuses that changed.
func (s *boardSettings) setShown(keys []string, shown bool) (changed []string) {
	for _, key := range keys {
		if s.hidden[key] != shown {
			continue
		}
		if shown {
			delete(s.hidden, key)
		} else {
			s.hidden[key] = true
		}
		changed = append(changed, key)
	}
	return changed
}

func (b *boardView) keys() []string {
	keys := make([]string, len(b.tally))
	for i, t := range b.tally {
		keys[i] = t.key
	}
	return keys
}

func (b *boardView) shownStatuses() (shown, total int) {
	for _, key := range b.keys() {
		if !b.w.boardPrefs.hidden[key] {
			shown++
		}
	}
	return shown, len(b.tally)
}

func (b *boardView) has(key string) bool { return slices.Contains(b.keys(), key) }

func (b *boardView) focusStatus(key string) {
	if i := b.columnOf(key); i >= 0 {
		b.focusColumn(i)
		b.w.revealFocus = true
	}
}
