package external

import (
	"fmt"
	"io"
	"log/slog"
	"os/exec"
	"sync"
	"time"
)

const stderrDrainDelay = 2 * time.Second

type processTransport struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser
	stderr *stderrSink

	waitOnce sync.Once
	done     chan struct{}
	exitErr  error
}

func startProcess(command string, args []string, log *slog.Logger) (*processTransport, error) {
	cmd := exec.Command(command, args...)
	sink := newStderrSink(log)
	cmd.Stderr = sink
	cmd.WaitDelay = stderrDrainDelay
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("open backend stdin: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("open backend stdout: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	log.Info("backend started", "command", command, "backend_pid", cmd.Process.Pid)
	return &processTransport{cmd: cmd, stdin: stdin, stdout: stdout, stderr: sink, done: make(chan struct{})}, nil
}

func (p *processTransport) Read(b []byte) (int, error) { return p.stdout.Read(b) }

func (p *processTransport) Write(b []byte) (int, error) { return p.stdin.Write(b) }

func (p *processTransport) CloseInput() error { return p.stdin.Close() }

func (p *processTransport) Kill() error {
	if p.cmd.Process == nil {
		return nil
	}
	return p.cmd.Process.Kill()
}

func (p *processTransport) StderrTail() string { return p.stderr.Tail() }

func (p *processTransport) Wait(grace time.Duration) error {
	p.waitOnce.Do(func() {
		go func() {
			p.exitErr = p.cmd.Wait()
			p.stderr.Flush()
			close(p.done)
		}()
	})
	select {
	case <-p.done:
	case <-time.After(grace):
		p.Kill()
		<-p.done
	}
	return p.exitErr
}
