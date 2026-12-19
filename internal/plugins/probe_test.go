//go:build unix

package plugins

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func program(t *testing.T, script string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "blanc-plugin-x")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDescribe(t *testing.T) {
	cases := []struct {
		name      string
		script    string
		want      Described
		supported bool
		err       string
	}{
		{"answers", "#!/bin/sh\nprintf '{\"protocol_version\":1,\"version\":\"1.2.3\"}'\n", Described{ProtocolVersion: 1, Version: "1.2.3"}, true, ""},
		{"protocol defaults to 1", "#!/bin/sh\nprintf '{\"version\":\"0.1.0\"}'\n", Described{ProtocolVersion: 1, Version: "0.1.0"}, true, ""},
		{"answers nothing", "#!/bin/sh\n", Described{ProtocolVersion: 1}, true, ""},
		{"newer protocol hides the version", "#!/bin/sh\nprintf '{\"protocol_version\":2,\"version\":\"9.9.9\"}'\n", Described{ProtocolVersion: 2}, false, ""},
		{"exits with an error", "#!/bin/sh\necho 'no config' >&2\nexit 3\n", Described{}, false, "describe: no config"},
		{"prints garbage", "#!/bin/sh\necho hello\n", Described{}, false, "describe:"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := Describe(context.Background(), program(t, c.script), nil)
			if c.err != "" {
				if err == nil || !strings.HasPrefix(err.Error(), c.err) {
					t.Fatalf("err = %v, want prefix %q", err, c.err)
				}
				return
			}
			if err != nil || got != c.want || got.Supported() != c.supported {
				t.Errorf("got %+v, %v; want %+v supported %v", got, err, c.want, c.supported)
			}
		})
	}
}

func TestDescribe_TheEnvironmentArgumentOverridesInheritedValues(t *testing.T) {
	t.Setenv("BLANC_PROBE_SECRET", "secret")
	script := "#!/bin/sh\nprintf '{\"version\":\"[%s]\"}' \"$BLANC_PROBE_SECRET\"\n"
	got, err := Describe(context.Background(), program(t, script), []string{"BLANC_PROBE_SECRET="})
	if err != nil || got.Version != "[]" {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestDescribe_MissingProgram(t *testing.T) {
	if _, err := Describe(context.Background(), filepath.Join(t.TempDir(), "nope"), nil); err == nil {
		t.Fatal("expected an error")
	}
}
