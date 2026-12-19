//go:build windows

package proc

import (
	"errors"
	"fmt"
	"os/exec"
	"strconv"
)

func killGroupOnCancel(cmd *exec.Cmd) {
	cmd.Cancel = func() error {
		tree := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
		out, err := tree.CombinedOutput()
		if err == nil {
			return nil
		}
		return errors.Join(fmt.Errorf("taskkill /T failed: %w: %s", err, out), cmd.Process.Kill())
	}
}
