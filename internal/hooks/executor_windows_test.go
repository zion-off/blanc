//go:build windows

package hooks

import (
	"context"
	"testing"
	"time"
)

func TestShellExecutor_TimeoutKillsTheWholeProcessTreeOnWindows(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	started := time.Now()
	_, err := ShellExecutor{}.Execute(ctx, "ping -n 30 127.0.0.1", nil, nil)
	elapsed := time.Since(started)
	if err == nil {
		t.Fatal("a hook killed at its timeout returned no error")
	}
	if elapsed >= killWaitDelay {
		t.Errorf("Execute took %v: the ping started by cmd.exe outlived it and held the output open until the %v wait delay", elapsed, killWaitDelay)
	}
}
