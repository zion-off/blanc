package plugins_test

import (
	"errors"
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
