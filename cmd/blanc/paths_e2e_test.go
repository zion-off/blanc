//go:build unix

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func (s *sandbox) mustWithoutStorePathEnv(args ...string) string {
	s.t.Helper()
	cmd := s.command(args...)
	cmd.Env = slices.DeleteFunc(cmd.Env, func(entry string) bool { return strings.HasPrefix(entry, "BLANC_STORE_PATH=") })
	out, err := cmd.CombinedOutput()
	if err != nil {
		s.t.Fatalf("blanc %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func (s *sandbox) writeUserConfig(content string) {
	s.t.Helper()
	path := filepath.Join(s.home, "config", "blanc", "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		s.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		s.t.Fatal(err)
	}
}

func requireNoEntries(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		t.Errorf("%s gained %q", dir, e.Name())
	}
}

func TestReadmeExampleConfigWithHomePaths(t *testing.T) {
	s := newSandbox(t)
	s.writeUserConfig("log_file = \"~/logs/blanc.log\"\n\n[store.sqlite]\npath = \"~/notes/blanc.db\"\n")

	s.mustWithoutStorePathEnv("list", "add", "Work")

	if out := s.mustWithoutStorePathEnv("list", "ls"); !strings.Contains(out, "Work") {
		t.Errorf("list ls = %q, want the list created through the ~ path", out)
	}
	if _, err := os.Stat(filepath.Join(s.home, "notes", "blanc.db")); err != nil {
		t.Errorf("database not under the home directory: %v", err)
	}
	log, err := os.ReadFile(filepath.Join(s.home, "logs", "blanc.log"))
	if err != nil || !strings.Contains(string(log), "list created") {
		t.Errorf("log under the home directory = %q, %v", log, err)
	}
	requireNoEntries(t, s.work)
}

func TestRelativeStorePathResolvesAgainstTheWorkingDirectory(t *testing.T) {
	for _, rel := range []string{"rel.db", "sub/rel.db", "./dot.db"} {
		t.Run(rel, func(t *testing.T) {
			s := newSandbox(t)
			s.mustWithoutStorePathEnv("--store-opt", "path="+rel, "list", "add", "Work")
			if _, err := os.Stat(filepath.Join(s.work, rel)); err != nil {
				t.Errorf("database not in the working directory: %v", err)
			}
		})
	}
}
