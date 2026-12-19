package main

import (
	"bytes"
	"testing"

	"github.com/zion-off/blanc/internal/cli"
	"github.com/zion-off/blanc/internal/xdg"
)

func TestDeps_TheInteractiveViewWritesToStandardError(t *testing.T) {
	var stderr bytes.Buffer
	if got := newDeps(cli.Env{}, xdg.System(), &stderr).TUI; got != (tuiLauncher{stderr: &stderr}) {
		t.Errorf("TUI = %#v, want the launcher to write to standard error, where quitting says what it waits for", got)
	}
}
