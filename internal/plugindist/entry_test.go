package plugindist

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestStatus(t *testing.T) {
	cases := []struct {
		name      string
		installed bool
		have      string
		latest    string
		want      Status
		upToDate  bool
	}{
		{"missing", false, "", "0.2.0", StatusNotInstalled, false},
		{"same", true, "0.2.0", "0.2.0", StatusCurrent, true},
		{"older", true, "0.1.0", "0.2.0", StatusOutdated, false},
		{"numerically older", true, "0.9.0", "0.10.0", StatusOutdated, false},
		{"ahead", true, "0.10.0", "0.2.0", StatusAhead, true},
		{"version unreadable", true, "", "0.2.0", StatusUnknown, false},
		{"development build", true, "dev", "0.2.0", StatusUnknown, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := Entry{Plugin: Plugin{Version: c.latest}, Installed: c.installed, InstalledVersion: c.have}
			if e.Status() != c.want || e.UpToDate() != c.upToDate {
				t.Errorf("status = %q upToDate = %v, want %q %v", e.Status(), e.UpToDate(), c.want, c.upToDate)
			}
		})
	}
}

func TestProber_VersionsThatCannotBeReadAreUnknown(t *testing.T) {
	releases := []Plugin{{Name: "claude", Version: "0.2.0"}}
	cases := map[string]string{
		"fails":           "#!/bin/sh\nexit 3\n",
		"prints no json":  "#!/bin/sh\necho hello\n",
		"newer protocol":  "#!/bin/sh\nprintf '{\"protocol_version\":2,\"version\":\"9.9.9\"}'\n",
		"holds the token": "#!/bin/sh\n[ -z \"$GITHUB_TOKEN\" ] || exit 4\nprintf '{\"version\":\"0.2.0\"}'\n",
	}
	t.Setenv("GITHUB_TOKEN", "secret")
	for name, script := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "blanc-plugin-claude"), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			e := NewProber(quietLog()).Probe(context.Background(), dir, releases)
			if name == "holds the token" {
				if e.InstalledVersion != "0.2.0" {
					t.Errorf("the plugin saw the token: version = %q", e.InstalledVersion)
				}
				return
			}
			if !e.Installed || e.InstalledVersion != "" || e.Status() != StatusUnknown {
				t.Errorf("entry = %+v status %q", e, e.Status())
			}
		})
	}
}
