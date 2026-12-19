package plugins

import (
	"regexp"
	"slices"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

const (
	DefaultTimeout     = 30 * time.Second
	DefaultMenuTimeout = 5 * time.Second
	ProgramPrefix      = "blanc-plugin-"
)

var (
	namePattern   = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	reservedNames = []string{"user", "plugin"}
)

type Spec struct {
	Name      string
	Command   string
	Timeout   time.Duration
	MenuLimit time.Duration
}

func ValidateName(name string) error {
	if !namePattern.MatchString(name) {
		return domain.Invalid("plugin name %q must be lowercase letters, digits and -, starting with a letter", name)
	}
	if slices.Contains(reservedNames, name) {
		return domain.Invalid("plugin name %q is reserved", name)
	}
	return nil
}

func (s Spec) Validate() error {
	if err := ValidateName(s.Name); err != nil {
		return err
	}
	if err := s.nonNegative("timeout", s.Timeout); err != nil {
		return err
	}
	return s.nonNegative("menu_timeout", s.MenuLimit)
}

func (s Spec) nonNegative(key string, d time.Duration) error {
	if d < 0 {
		return domain.Invalid("plugin.%s: %s must not be negative", s.Name, key)
	}
	return nil
}

func (s Spec) Program() string {
	if s.Command != "" {
		return s.Command
	}
	return ProgramPrefix + s.Name
}

func (s Spec) CallTimeout() time.Duration { return orDefault(s.Timeout, DefaultTimeout) }

func (s Spec) MenuTimeout() time.Duration { return orDefault(s.MenuLimit, DefaultMenuTimeout) }

func orDefault(d, fallback time.Duration) time.Duration {
	if d == 0 {
		return fallback
	}
	return d
}
