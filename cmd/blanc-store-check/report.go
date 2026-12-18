package main

import (
	"fmt"
	"io"
	"strings"
	"time"
)

type reporter struct {
	out     io.Writer
	verbose bool
}

func (r reporter) caseDone(c caseResult) {
	fmt.Fprintf(r.out, "%s %s (%s)\n", c.Status, c.Name, formatElapsed(c.Elapsed))
	if c.Status == statusFail || r.verbose {
		for _, line := range c.Output {
			fmt.Fprintf(r.out, "    %s\n", line)
		}
	}
}

func formatElapsed(d time.Duration) string {
	return fmt.Sprintf("%dms", d.Milliseconds())
}

type tally struct {
	passed, failed, skipped int
}

func tallyOf(cases []caseResult) tally {
	var t tally
	for _, c := range cases {
		switch c.Status {
		case statusPass:
			t.passed++
		case statusFail:
			t.failed++
		default:
			t.skipped++
		}
	}
	return t
}

func (t tally) String() string {
	s := fmt.Sprintf("%d passed, %d failed", t.passed, t.failed)
	if t.skipped > 0 {
		s += fmt.Sprintf(", %d skipped", t.skipped)
	}
	return s
}

func (r reporter) suiteFailure(o suiteOutcome) {
	fmt.Fprintf(r.out, "FAIL suite (runner exited with status %d)\n", o.ExitCode)
	for _, line := range tail(o.Stderr, 15) {
		fmt.Fprintf(r.out, "    %s\n", line)
	}
}

func tail(text string, n int) []string {
	if text == "" {
		return nil
	}
	lines := strings.Split(text, "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}

func (r reporter) summary(t tally, took time.Duration) {
	fmt.Fprintf(r.out, "%s (%s)\n", t, took.Round(10*time.Millisecond))
}
