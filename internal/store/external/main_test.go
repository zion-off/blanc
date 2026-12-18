package external_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

var backendBinary string

func TestMain(m *testing.M) {
	if mode := os.Getenv(fakeModeEnv); mode != "" {
		runFakeBackend(mode)
		os.Exit(0)
	}
	dir, err := os.MkdirTemp("", "blanc-external-test-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	backendBinary = filepath.Join(dir, "blanc-store-sqlite")
	build := exec.Command("go", "build", "-o", backendBinary, "github.com/zion-off/blanc/cmd/blanc-store-sqlite")
	build.Env = append(os.Environ(), "GOFLAGS=-p=4")
	if out, err := build.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build blanc-store-sqlite: %v\n%s", err, out)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
