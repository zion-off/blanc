//go:build windows

package hooks

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"syscall"
)

func shellCommand(ctx context.Context, command string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "cmd")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: "cmd /C " + command}
	return cmd
}

func killProcessGroup(cmd *exec.Cmd) {
	cmd.Cancel = func() error {
		tree := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
		out, err := tree.CombinedOutput()
		if err == nil {
			return nil
		}
		return errors.Join(fmt.Errorf("taskkill /T failed: %w: %s", err, out), cmd.Process.Kill())
	}
}
