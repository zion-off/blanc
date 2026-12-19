package plugins

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"time"

	"github.com/zion-off/blanc/internal/proc"
)

const (
	stdoutLimit = 1 << 20
	stderrLimit = 16 << 10
	streamGrace = 100 * time.Millisecond
)

type result struct {
	stdout      []byte
	truncated   bool
	stderr      string
	exitCode    int
	streamsHeld bool
}

type invocation struct {
	path  string
	args  []string
	stdin []byte
	env   []string
}

type executor interface {
	execute(ctx context.Context, inv invocation) (result, error)
}

type processExecutor struct{}

func (processExecutor) execute(ctx context.Context, inv invocation) (result, error) {
	cmd := exec.CommandContext(ctx, inv.path, inv.args...)
	cmd.Env = append(os.Environ(), inv.env...)
	if inv.stdin != nil {
		cmd.Stdin = bytes.NewReader(inv.stdin)
	}
	stdout, stderr := proc.NewBuffer(stdoutLimit), proc.NewBuffer(stderrLimit)
	cmd.Stdout, cmd.Stderr = stdout, stderr
	proc.Contain(cmd, streamGrace)
	if err := cmd.Start(); err != nil {
		return result{exitCode: -1}, err
	}
	stop := context.AfterFunc(ctx, func() { cmd.Cancel() })
	err := cmd.Wait()
	stop()
	res := result{stdout: stdout.Bytes(), truncated: stdout.Truncated(), stderr: stderr.String(), exitCode: cmd.ProcessState.ExitCode()}
	if errors.Is(err, exec.ErrWaitDelay) && res.exitCode == 0 {
		res.streamsHeld, err = true, nil
	}
	return res, err
}
