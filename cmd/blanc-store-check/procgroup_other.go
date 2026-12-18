//go:build !unix

package main

import "os/exec"

func isolateProcessGroup(cmd *exec.Cmd) {
	cmd.Cancel = func() error { return cmd.Process.Kill() }
}

func killProcessGroup(cmd *exec.Cmd) {
	cmd.Process.Kill()
}
