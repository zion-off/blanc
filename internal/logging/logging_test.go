package logging_test

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zion-off/blanc/internal/logging"
)

func TestNew_WritesToFileAtConfiguredLevel(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "blanc.log")
	log, closer := logging.New(logging.Options{File: path, Level: slog.LevelInfo, Warn: &bytes.Buffer{}})
	log.Debug("hidden")
	log.Info("shown", "k", "v")
	closer.Close()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "hidden") || !strings.Contains(string(data), "shown") || !strings.Contains(string(data), "pid=") {
		t.Errorf("log file = %q", data)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("log file mode = %v, want 0600", info.Mode().Perm())
	}
}

func TestNew_MirrorsToWriter(t *testing.T) {
	var mirror bytes.Buffer
	log, closer := logging.New(logging.Options{File: filepath.Join(t.TempDir(), "l.log"), Level: slog.LevelDebug, Mirror: &mirror, Warn: &bytes.Buffer{}})
	defer closer.Close()
	log.Debug("traced")
	if !strings.Contains(mirror.String(), "traced") {
		t.Errorf("mirror = %q", mirror.String())
	}
}

func TestNew_UnwritableFileWarnsAndKeepsRunning(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "file")
	os.WriteFile(blocker, nil, 0o600)
	var warn bytes.Buffer

	log, closer := logging.New(logging.Options{File: filepath.Join(blocker, "sub", "blanc.log"), Warn: &warn})
	defer closer.Close()
	log.Info("must not panic")

	if !strings.Contains(warn.String(), "blanc: warning: logging to file disabled") {
		t.Errorf("warning = %q", warn.String())
	}
}
