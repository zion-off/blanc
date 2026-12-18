package hooks

import (
	"bytes"
	"context"
	"os"
	"time"
)

const (
	EnvInHook     = "BLANC_IN_HOOK"
	outputLimit   = 16 << 10
	killWaitDelay = 2 * time.Second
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
	out := &limitedBuffer{limit: outputLimit}
	cmd.Stdout, cmd.Stderr = out, out
	cmd.WaitDelay = killWaitDelay
	killProcessGroup(cmd)
	err := cmd.Run()
	return Result{Output: out.String(), ExitCode: cmd.ProcessState.ExitCode()}, err
}

type limitedBuffer struct {
	buf   bytes.Buffer
	limit int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if room := b.limit - b.buf.Len(); room > 0 {
		b.buf.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

func (b *limitedBuffer) String() string { return b.buf.String() }
