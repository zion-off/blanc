package proc_test

import (
	"context"
	"errors"
	"os/exec"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/proc"
	"github.com/zion-off/blanc/internal/testsupport"
)

const waitDelay = 2 * time.Second

func TestContain_CancelKillsTheChildrenOfTheProcessToo(t *testing.T) {
	testsupport.RequirePOSIX(t)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-c", "sleep 30 & wait")
	cmd.Stdout = proc.NewBuffer(64)
	proc.Contain(cmd, waitDelay)
	started := time.Now()
	err := cmd.Run()
	if err == nil {
		t.Fatal("a cancelled command returned no error")
	}
	if elapsed := time.Since(started); elapsed >= waitDelay {
		t.Errorf("Run took %v: the sleep outlived its shell and held the output open until the %v wait delay", elapsed, waitDelay)
	}
}

func TestContain_StopsWaitingForHeldStreamsAfterTheWaitDelay(t *testing.T) {
	testsupport.RequirePOSIX(t)
	cmd := exec.CommandContext(context.Background(), "sh", "-c", "sleep 5 &")
	cmd.Stdout = proc.NewBuffer(64)
	proc.Contain(cmd, 100*time.Millisecond)
	started := time.Now()
	err := cmd.Run()
	if !errors.Is(err, exec.ErrWaitDelay) {
		t.Errorf("Run = %v, want exec.ErrWaitDelay while the background sleep holds the output", err)
	}
	if elapsed := time.Since(started); elapsed >= 2*time.Second {
		t.Errorf("Run took %v with a 100ms wait delay", elapsed)
	}
}
