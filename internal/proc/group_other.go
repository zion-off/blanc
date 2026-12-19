//go:build !unix && !windows

package proc

import "os/exec"

func killGroupOnCancel(*exec.Cmd) {}
