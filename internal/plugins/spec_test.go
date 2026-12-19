package plugins_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/plugins"
)

func TestValidateName(t *testing.T) {
	for _, name := range []string{"claude", "ci", "my-plugin2"} {
		if err := plugins.ValidateName(name); err != nil {
			t.Errorf("ValidateName(%q) = %v", name, err)
		}
	}
	for _, name := range []string{"", "Claude", "2ci", "-ci", "c i", "ci:x", "my_plugin", "user", "plugin"} {
		if err := plugins.ValidateName(name); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("ValidateName(%q) = %v, want invalid", name, err)
		}
	}
}

func TestSpec_ProgramAndTimeoutDefaults(t *testing.T) {
	bare := plugins.Spec{Name: "ci"}
	if bare.Program() != "blanc-plugin-ci" || bare.CallTimeout() != plugins.DefaultTimeout {
		t.Errorf("bare spec: program %q, timeout %v", bare.Program(), bare.CallTimeout())
	}
	set := plugins.Spec{Name: "ci", Command: "/opt/ci", Timeout: 5 * time.Second}
	if set.Program() != "/opt/ci" || set.CallTimeout() != 5*time.Second {
		t.Errorf("configured spec: program %q, timeout %v", set.Program(), set.CallTimeout())
	}
	if err := (plugins.Spec{Name: "ci", Timeout: -time.Second}).Validate(); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("negative timeout: %v", err)
	}
}

func TestSpec_EachLimitHasItsOwnDefaultAndStaysApartFromTheCallTimeout(t *testing.T) {
	cases := []struct {
		key      string
		get      func(plugins.Spec) time.Duration
		fallback time.Duration
	}{
		{"menu_timeout", plugins.Spec.MenuTimeout, plugins.DefaultMenuTimeout},
		{"check_timeout", plugins.Spec.CheckTimeout, plugins.DefaultCheckTimeout},
	}
	for _, tc := range cases {
		t.Run(tc.key, func(t *testing.T) {
			if got := tc.get(plugins.Spec{Name: "ci", Timeout: time.Minute}); got != tc.fallback {
				t.Errorf("default = %v, want %v", got, tc.fallback)
			}
			spec := plugins.Spec{Name: "ci"}
			spec.SetLimit(tc.key, 2*time.Second)
			if got := tc.get(spec); got != 2*time.Second || spec.CallTimeout() != plugins.DefaultTimeout {
				t.Errorf("configured spec: %s %v, call timeout %v", tc.key, got, spec.CallTimeout())
			}
			spec.SetLimit(tc.key, -time.Second)
			if err := spec.Validate(); !errors.Is(err, domain.ErrInvalid) || !strings.Contains(err.Error(), tc.key) {
				t.Errorf("negative %s: %v", tc.key, err)
			}
		})
	}
}
