package config

import "github.com/zion-off/blanc/internal/domain"

const DefaultAutoScroll = domain.AutoScrollOpen

type AutoScroll struct {
	When domain.AutoScrollMode
	// Statuses is nil when unset, which means every closed status.
	Statuses []string
}

type fileAutoScroll struct {
	When     string   `toml:"when"`
	Statuses []string `toml:"statuses"`
}

func parseAutoScroll(raw fileAutoScroll) (AutoScroll, error) {
	var when domain.AutoScrollMode
	if raw.When != "" {
		var err error
		if when, err = domain.ParseAutoScrollMode(raw.When); err != nil {
			return AutoScroll{}, domain.Invalid("auto_scroll.when: %v", err)
		}
	}
	for _, key := range raw.Statuses {
		if _, err := domain.NewStatus(key, "", domain.CategoryClosed); err != nil {
			return AutoScroll{}, domain.Invalid("auto_scroll.statuses: %v", err)
		}
	}
	return AutoScroll{When: when, Statuses: raw.Statuses}, nil
}

func (base AutoScroll) overlay(top AutoScroll) AutoScroll {
	merged := base
	if top.When != "" {
		merged.When = top.When
	}
	if top.Statuses != nil {
		merged.Statuses = top.Statuses
	}
	return merged
}

func (a AutoScroll) resolve() AutoScroll {
	if a.When == "" {
		a.When = DefaultAutoScroll
	}
	return a
}
