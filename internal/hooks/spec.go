package hooks

import (
	"path"
	"strings"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

const DefaultTimeout = 10 * time.Second

type Spec struct {
	Event   string
	Status  string
	Run     string
	Timeout time.Duration
}

func (s Spec) Validate() error {
	if strings.TrimSpace(s.Run) == "" {
		return domain.Invalid("hook for %q has no run command", s.Event)
	}
	if !s.matchesAnyKnownEvent() {
		return domain.Invalid("hook event %q matches no known event; known events: %s", s.Event, strings.Join(domain.EventNames(), ", "))
	}
	if s.Timeout < 0 {
		return domain.Invalid("hook for %q has a negative timeout", s.Event)
	}
	return nil
}

func (s Spec) matchesAnyKnownEvent() bool {
	for _, name := range domain.EventNames() {
		if s.matchesName(name) {
			return true
		}
	}
	return false
}

func (s Spec) matchesName(name string) bool {
	ok, err := path.Match(s.Event, name)
	return err == nil && ok
}

func (s Spec) Matches(e domain.Event) bool {
	if !s.matchesName(e.Name) {
		return false
	}
	return s.matchesStatus(e)
}

func (s Spec) matchesStatus(e domain.Event) bool {
	if s.Status == "" {
		return true
	}
	switch {
	case e.Item != nil:
		return e.Item.Status == s.Status
	case e.Status != nil:
		return e.Status.Key == s.Status
	}
	return false
}

func (s Spec) timeout() time.Duration {
	if s.Timeout == 0 {
		return DefaultTimeout
	}
	return s.Timeout
}
