package plugins

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func (b *logBuffer) lines(msg string) []string {
	var found []string
	for _, line := range strings.Split(b.String(), "\n") {
		if strings.Contains(line, `msg="`+msg+`"`) {
			found = append(found, line)
		}
	}
	return found
}

func (b *logBuffer) calls(verb string) []string {
	var found []string
	for _, line := range strings.Split(b.String(), "\n") {
		if strings.Contains(line, `msg="plugin call`) && strings.Contains(line, " verb="+verb+" ") {
			found = append(found, line)
		}
	}
	return found
}

func newLog() (*slog.Logger, *logBuffer) {
	buf := &logBuffer{}
	return slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug})), buf
}

type fakeReply struct {
	stdout   string
	stderr   string
	exitCode int
}

type fakeExecutor struct {
	mu    sync.Mutex
	calls []invocation
	reply func(ctx context.Context, path string, args []string, stdin []byte) (fakeReply, error)
}

func (f *fakeExecutor) execute(ctx context.Context, inv invocation) (result, error) {
	f.mu.Lock()
	f.calls = append(f.calls, inv)
	f.mu.Unlock()
	if f.reply == nil {
		return result{}, nil
	}
	r, err := f.reply(ctx, inv.path, inv.args, inv.stdin)
	io.WriteString(inv.stdout, r.stdout)
	return result{stderr: r.stderr, exitCode: r.exitCode}, err
}

func (f *fakeExecutor) recorded() []invocation {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]invocation(nil), f.calls...)
}

func (f *fakeExecutor) verbs(path string) []string {
	var verbs []string
	for _, c := range f.recorded() {
		if c.path == path {
			verbs = append(verbs, strings.Join(c.args, " "))
		}
	}
	return verbs
}

func foundAt(dir string) func(string) (string, error) {
	return func(program string) (string, error) {
		if strings.Contains(program, "missing") {
			return "", errors.New("executable file not found in $PATH")
		}
		return filepath.Join(dir, program), nil
	}
}

func writeScript(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func envValue(env []string, key string) string {
	value := ""
	for _, entry := range env {
		if k, v, ok := strings.Cut(entry, "="); ok && k == key {
			value = v
		}
	}
	return value
}

func compact(t *testing.T, value []byte) string {
	t.Helper()
	if value == nil {
		return ""
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, value); err != nil {
		t.Fatalf("result %q is not JSON: %v", value, err)
	}
	return buf.String()
}
