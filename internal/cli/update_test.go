package cli_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/zion-off/blanc/internal/cli"
	"github.com/zion-off/blanc/internal/selfupdate"
)

type currentStdout struct{ h *harness }

func (c currentStdout) Write(p []byte) (int, error) { return c.h.Out.Write(p) }

type fakeUpdater struct {
	got    selfupdate.Request
	called bool
	err    error
	out    io.Writer
}

func (f *fakeUpdater) Update(_ context.Context, req selfupdate.Request) error {
	f.got, f.called = req, true
	_, _ = f.out.Write([]byte("installer output\n"))
	return f.err
}

func TestUpdate_RunsTheUpdaterAndShowsItsOutput(t *testing.T) {
	h := newHarness(t)
	h.updater = &fakeUpdater{out: currentStdout{h}}

	if out := h.must("update"); out != "installer output\n" {
		t.Errorf("stdout = %q, want the output of the installer", out)
	}
	if got := h.updater.(*fakeUpdater).got; got.Release != "" || got.Quiet {
		t.Errorf("request = %+v, want the latest release and no quiet flag", got)
	}
}

func TestUpdate_PassesTheReleaseAndQuietToTheUpdater(t *testing.T) {
	h := newHarness(t)
	h.updater = &fakeUpdater{out: currentStdout{h}}

	h.must("update", "--release", "v0.5.0", "--quiet")

	if got := h.updater.(*fakeUpdater).got; got.Release != "v0.5.0" || !got.Quiet {
		t.Errorf("request = %+v, want release v0.5.0 and quiet", got)
	}
}

func TestUpdate_FailsWithTheErrorOfTheUpdater(t *testing.T) {
	h := newHarness(t)
	h.updater = &fakeUpdater{out: currentStdout{h}, err: errors.New("the install script failed: exit status 1")}

	h.expectExit(cli.ExitFailure, "update")

	if !strings.Contains(h.Err.String(), "the install script failed: exit status 1") {
		t.Errorf("stderr = %q, want the error of the updater", h.Err.String())
	}
}

func TestUpdate_TakesNoOperands(t *testing.T) {
	h := newHarness(t)
	h.updater = &fakeUpdater{out: currentStdout{h}}

	h.expectExit(cli.ExitUsage, "update", "now")
}

func TestUpdate_RunsWhenTheConfigurationCannotBeRead(t *testing.T) {
	h := newHarness(t)
	h.updater = &fakeUpdater{out: currentStdout{h}}
	h.userConfig("this is = [not valid")

	h.must("update")

	if !h.updater.(*fakeUpdater).called {
		t.Error("a configuration that cannot be read must not stop the update")
	}
	if !strings.Contains(h.Err.String(), "warning") || !strings.Contains(h.Err.String(), "config.toml") {
		t.Errorf("stderr = %q, want a warning that names the configuration file", h.Err.String())
	}
}
