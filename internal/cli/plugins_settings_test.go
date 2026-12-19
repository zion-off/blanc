package cli_test

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zion-off/blanc/internal/cli"
)

func TestPlugins_EnableAndDisableEditTheUserConfig(t *testing.T) {
	h := newHarness(t).withRepo(newFakeRepo())
	h.programsOnPath("a", "b")

	if out := h.must("plugins", "enable", "a", "b", "a"); out != "a\nb\n" {
		t.Errorf("enable stdout = %q", out)
	}
	if got := h.userConfigText(); got != "plugins = [\"a\", \"b\"]\n" {
		t.Errorf("config = %q", got)
	}
	if out := h.must("plugins", "enable", "a"); out != "" {
		t.Errorf("repeat enable stdout = %q, want nothing", out)
	}
	if out := h.must("plugins", "disable", "a", "zzz"); out != "a\n" {
		t.Errorf("disable stdout = %q", out)
	}
	if got := h.userConfigText(); got != "plugins = [\"b\"]\n" {
		t.Errorf("config = %q", got)
	}
	if h.Err.String() != "" {
		t.Errorf("stderr = %q", h.Err)
	}
}

func TestPlugins_EnableAndDisableConfirmOnATerminal(t *testing.T) {
	h := newHarness(t).withRepo(newFakeRepo()).terminal()
	h.programsOnPath("a")
	if out := h.must("plugins", "enable", "a"); out != "enabled a in ~/config/blanc/config.toml\n" {
		t.Errorf("enable = %q", out)
	}
	if out := h.must("plugins", "enable", "a"); out != "a is already enabled\n" {
		t.Errorf("repeat enable = %q", out)
	}
	if out := h.must("plugins", "disable", "a"); out != "disabled a in ~/config/blanc/config.toml\n" {
		t.Errorf("disable = %q", out)
	}
	if out := h.must("plugins", "disable", "a"); out != "a is not enabled\n" {
		t.Errorf("repeat disable = %q", out)
	}
	if out := h.must("plugins", "enable", "a", "-q"); out != "" {
		t.Errorf("quiet enable = %q", out)
	}
}

func TestPlugins_EnableJSON(t *testing.T) {
	h := newHarness(t).withRepo(newFakeRepo())
	h.programsOnPath("a")
	var got []struct {
		Name    string
		Enabled bool
		Changed bool
		File    string
	}
	if err := json.Unmarshal([]byte(h.must("plugins", "enable", "a", "--json")), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "a" || !got[0].Enabled || !got[0].Changed || !strings.HasSuffix(got[0].File, filepath.Join("blanc", "config.toml")) {
		t.Errorf("json = %+v", got)
	}
}

func TestPlugins_EnableWarnsWhenTheProgramIsNotOnPath(t *testing.T) {
	h := newHarness(t).withRepo(newFakeRepo())
	h.must("plugins", "enable", "ghost")
	if want := "blanc: warning: blanc-plugin-ghost is not on your PATH; blanc cannot run ghost until it is installed, try 'blanc plugins install ghost'\n"; h.Err.String() != want {
		t.Errorf("stderr = %q, want %q", h.Err, want)
	}
	if got := h.userConfigText(); got != "plugins = [\"ghost\"]\n" {
		t.Errorf("config = %q: the plugin is still enabled", got)
	}
}

func TestPlugins_EnableRejectsABadNameBeforeWritingAnything(t *testing.T) {
	h := newHarness(t).withRepo(newFakeRepo())
	h.expectExit(cli.ExitUsage, "plugins", "enable", "a", "Bad Name")
	if got := h.userConfigText(); got != "" {
		t.Errorf("config = %q, want no file", got)
	}
}

func TestPlugins_EnableNeedsAName(t *testing.T) {
	h := newHarness(t).withRepo(newFakeRepo())
	h.expectExit(cli.ExitUsage, "plugins", "enable")
	h.expectExit(cli.ExitUsage, "plugins", "disable")
}

func TestPlugins_EnableThatCannotEditTheConfigFailsAndChangesNothing(t *testing.T) {
	h := newHarness(t).withRepo(newFakeRepo())
	before := "plugins = [\n  \"a\", # keep\n]\n"
	h.userConfig(before)
	h.expectExit(cli.ExitFailure, "plugins", "enable", "b")
	if !strings.Contains(h.Err.String(), "edit plugins by hand") || h.userConfigText() != before {
		t.Errorf("stderr = %q, config = %q", h.Err, h.userConfigText())
	}
}
