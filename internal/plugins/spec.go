package plugins

import (
	"regexp"
	"slices"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

const (
	DefaultTimeout = 30 * time.Second
	ProgramPrefix  = "blanc-plugin-"
)

var (
	namePattern   = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	reservedNames = []string{"user", "plugin"}
)

type Spec struct {
	Name    string
	Command string
	Timeout time.Duration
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
	if s.Timeout < 0 {
		return domain.Invalid("plugin.%s: timeout must not be negative", s.Name)
	}
	return nil
}

func (s Spec) Program() string {
	if s.Command != "" {
		return s.Command
	}
	return ProgramPrefix + s.Name
}

func (s Spec) CallTimeout() time.Duration {
	if s.Timeout == 0 {
		return DefaultTimeout
	}
	return s.Timeout
}
