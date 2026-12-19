package execx

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
)

type Command struct {
	Name string
	Args []string
	Dir  string
	Env  []string
}

type Result struct {
	Stdout []byte
	Stderr string
}

type Runner interface {
	Run(ctx context.Context, cmd Command) (Result, error)
}

type OSRunner struct{}

func (OSRunner) Run(ctx context.Context, cmd Command) (Result, error) {
	proc := exec.CommandContext(ctx, cmd.Name, cmd.Args...)
	proc.Dir = cmd.Dir
	if cmd.Env != nil {
		proc.Env = cmd.Env
	}
	var stdout, stderr bytes.Buffer
	proc.Stdout, proc.Stderr = &stdout, &stderr
	err := proc.Run()
	result := Result{Stdout: stdout.Bytes(), Stderr: strings.TrimSpace(stderr.String())}
	if err != nil {
		return result, &Error{Name: cmd.Name, Args: cmd.Args, Stderr: result.Stderr, Err: err}
	}
	return result, nil
}

type Error struct {
	Name   string
	Args   []string
	Stderr string
	Err    error
}

func (e *Error) Error() string {
	reason := e.Err.Error()
	if line, _, _ := strings.Cut(e.Stderr, "\n"); line != "" {
		reason = line
	}
	return fmt.Sprintf("%s: %s", e.Name, reason)
}

func (e *Error) Unwrap() error { return e.Err }
