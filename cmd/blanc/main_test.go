package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/zion-off/blanc/internal/cli"
	"github.com/zion-off/blanc/internal/xdg"
)

func launcherOf(t *testing.T, dirs xdg.Dirs, stderr *bytes.Buffer) tuiLauncher {
	t.Helper()
	launcher, ok := newDeps(cli.Env{}, dirs, stderr).TUI.(tuiLauncher)
	if !ok {
		t.Fatalf("TUI = %T, want a tuiLauncher", newDeps(cli.Env{}, dirs, stderr).TUI)
	}
	return launcher
}

func TestDeps_TheInteractiveViewWritesToStandardError(t *testing.T) {
	var stderr bytes.Buffer
	if got := launcherOf(t, xdg.System(), &stderr).stderr; got != &stderr {
		t.Errorf("stderr = %#v, want the launcher to write to standard error, where quitting says what it waits for", got)
	}
}

func TestDeps_TheInteractiveViewKeepsItsSettingsInTheStateDirectory(t *testing.T) {
	state := t.TempDir()
	dirs := xdg.Dirs{
		Getenv: func(name string) string {
			if name == "XDG_STATE_HOME" {
				return state
			}
			return ""
		},
		Home: func() (string, error) { return t.TempDir(), nil },
	}
	var stderr bytes.Buffer
	if err := launcherOf(t, dirs, &stderr).prefs.SetInspectorWidth(61); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(state, "blanc", "tui.json")); err != nil {
		t.Fatalf("the saved width is not in the state directory: %v", err)
	}
}
