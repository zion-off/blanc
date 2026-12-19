package hooks

import (
	"bytes"
	"context"
	"os"
	"time"

	"github.com/zion-off/blanc/internal/proc"
)

const (
	EnvInHook   = "BLANC_IN_HOOK"
	outputLimit = 16 << 10
	waitDelay   = 2 * time.Second
)

type Result struct {
	Output   string
	ExitCode int
}

type Executor interface {
	Execute(ctx context.Context, command string, stdin []byte, env []string) (Result, error)
}

type ShellExecutor struct{}

func (ShellExecutor) Execute(ctx context.Context, command string, stdin []byte, env []string) (Result, error) {
	cmd := shellCommand(ctx, command)
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdin = bytes.NewReader(stdin)
	out := proc.NewBuffer(outputLimit)
	cmd.Stdout, cmd.Stderr = out, out
	proc.Contain(cmd, waitDelay)
	err := cmd.Run()
	return Result{Output: out.String(), ExitCode: cmd.ProcessState.ExitCode()}, err
}
