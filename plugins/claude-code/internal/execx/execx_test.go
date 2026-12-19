package execx_test

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"

	"github.com/zion-off/blanc/plugins/claude-code/internal/execx"
)

func TestOSRunner_CapturesOutput(t *testing.T) {
	got, err := execx.OSRunner{}.Run(context.Background(), execx.Command{Name: "sh", Args: []string{"-c", "echo out; echo err >&2"}})
	if err != nil {
		t.Fatal(err)
	}
	if string(got.Stdout) != "out\n" || got.Stderr != "err" {
		t.Errorf("result = %q, %q", got.Stdout, got.Stderr)
	}
}

func TestOSRunner_AFailureCarriesTheFirstStderrLine(t *testing.T) {
	_, err := execx.OSRunner{}.Run(context.Background(), execx.Command{Name: "sh", Args: []string{"-c", "echo nope >&2; echo more >&2; exit 3"}})
	var failure *execx.Error
	if !errors.As(err, &failure) || !strings.Contains(err.Error(), "nope") || strings.Contains(err.Error(), "more") {
		t.Fatalf("error = %v", err)
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 3 {
		t.Errorf("exit error = %v", exit)
	}
}

func TestOSRunner_UsesTheGivenEnvironmentAndDirectory(t *testing.T) {
	dir := t.TempDir()
	got, err := execx.OSRunner{}.Run(context.Background(), execx.Command{
		Name: "sh", Args: []string{"-c", "echo $ONLY; pwd"}, Dir: dir, Env: []string{"ONLY=1", "PATH=/usr/bin:/bin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(got.Stdout), "1\n") || !strings.Contains(string(got.Stdout), dir) {
		t.Errorf("stdout = %q", got.Stdout)
	}
}
