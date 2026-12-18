package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

const interruptGrace = 3 * time.Second

type suiteRun struct {
	Child   childConfig
	Pattern string
	Timeout time.Duration
	Stderr  io.Writer
}

type suiteOutcome struct {
	Cases    []caseResult
	ExitCode int
	Stderr   string
}

func (s suiteRun) execute(ctx context.Context, report func(caseResult)) (suiteOutcome, error) {
	self, err := os.Executable()
	if err != nil {
		return suiteOutcome{}, fmt.Errorf("find own executable: %w", err)
	}
	config, err := json.Marshal(s.Child)
	if err != nil {
		return suiteOutcome{}, err
	}
	cmd := exec.CommandContext(ctx, self,
		"-test.v=test2json", "-test.count=1",
		"-test.run="+s.Pattern, "-test.timeout="+s.Timeout.String())
	cmd.Env = append(os.Environ(), childEnv+"="+string(config))
	isolateProcessGroup(cmd)
	cmd.WaitDelay = interruptGrace

	var captured bytes.Buffer
	cmd.Stderr = io.MultiWriter(&captured, s.Stderr)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return suiteOutcome{}, err
	}
	if err := cmd.Start(); err != nil {
		return suiteOutcome{}, fmt.Errorf("start test runner: %w", err)
	}

	var cases []caseResult
	parser := newCollector(func(r caseResult) {
		cases = append(cases, r)
		report(r)
	})
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		parser.feed(scanner.Text())
	}
	waitErr := cmd.Wait()
	killProcessGroup(cmd)
	return suiteOutcome{Cases: cases, ExitCode: exitCodeOf(waitErr), Stderr: strings.TrimSpace(captured.String())}, nil
}

func exitCodeOf(err error) int {
	if err == nil {
		return 0
	}
	if exit, ok := err.(*exec.ExitError); ok {
		return exit.ExitCode()
	}
	return -1
}
