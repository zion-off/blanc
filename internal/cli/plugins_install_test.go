package cli_test

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zion-off/blanc/internal/cli"
)

func TestPlugins_InstallPrintsNamesWhenPiped(t *testing.T) {
	repo := newFakeRepo(plugin("claude", "0.2.0"), plugin("other", "1.0.0"))
	h := newHarness(t).withRepo(repo)
	if got := h.must("plugins", "install", "claude", "other", "claude"); got != "claude\nother\n" {
		t.Errorf("output = %q", got)
	}
	if want := "claude@0.2.0 other@1.0.0"; strings.Join(repo.installs, " ") != want {
		t.Errorf("installs = %v, want %v", repo.installs, want)
	}
}

func TestPlugins_InstallConfirmsOnATerminal(t *testing.T) {
	h := newHarness(t).withRepo(newFakeRepo(plugin("claude", "0.2.0"))).terminal()
	out := h.must("plugins", "install", "claude")
	if out != "installed claude 0.2.0 (~/.local/bin/blanc-plugin-claude)\nenabled claude in ~/config/blanc/config.toml\n" {
		t.Errorf("stdout = %q", out)
	}
	if !strings.Contains(h.Err.String(), "downloading claude 0.2.0") {
		t.Errorf("stderr = %q", h.Err)
	}
}

func TestPlugins_InstallEnablesThePlugin(t *testing.T) {
	h := newHarness(t).withRepo(newFakeRepo(plugin("claude", "0.2.0"), plugin("other", "1.0.0")))
	h.userConfig("# mine\nuser = \"sam\"\nplugins = [\"other\"]\n")
	h.must("plugins", "install", "claude")
	if got, want := h.userConfigText(), "# mine\nuser = \"sam\"\nplugins = [\"other\", \"claude\"]\n"; got != want {
		t.Errorf("config = %q, want %q", got, want)
	}
	if got := h.must("plugins", "--json"); !strings.Contains(got, `"name":"claude","installed":"0.2.0","latest":"0.2.0","enabled":true`) {
		t.Errorf("list = %s", got)
	}
}

func TestPlugins_InstallJSONReportsTheEnabledStateAndWhatThisRunChanged(t *testing.T) {
	type result struct {
		Name         string
		Action       string
		Enabled      bool
		NewlyEnabled bool `json:"newly_enabled"`
		Source       string
	}
	run := func(h *harness, args ...string) result {
		t.Helper()
		var got []result
		if err := json.Unmarshal([]byte(h.must(append([]string{"plugins", "install", "claude", "--json"}, args...)...)), &got); err != nil || len(got) != 1 {
			t.Fatalf("json = %v, %v", got, err)
		}
		return got[0]
	}
	h := newHarness(t).withRepo(newFakeRepo(plugin("claude", "0.2.0")))

	if got := run(h); got != (result{"claude", "installed", true, true, "zion-off/blanc"}) {
		t.Errorf("first run = %+v", got)
	}
	if got := run(h); got != (result{"claude", "unchanged", true, false, "zion-off/blanc"}) {
		t.Errorf("second run = %+v", got)
	}

	g := newHarness(t).withRepo(newFakeRepo(plugin("claude", "0.2.0")))
	if got := run(g, "--no-enable"); got != (result{"claude", "installed", false, false, "zion-off/blanc"}) {
		t.Errorf("--no-enable = %+v", got)
	}
	g.userConfig(`plugins = ["claude"]` + "\n")
	if got := run(g, "--no-enable"); got.Enabled != true || got.NewlyEnabled {
		t.Errorf("--no-enable on an enabled plugin = %+v", got)
	}
}

func TestPlugins_InstallCreatesTheConfigFile(t *testing.T) {
	h := newHarness(t).withRepo(newFakeRepo(plugin("claude", "0.2.0")))
	h.must("plugins", "install", "claude")
	if got := h.userConfigText(); got != "plugins = [\"claude\"]\n" {
		t.Errorf("config = %q", got)
	}
}

func TestPlugins_InstallWithNoEnableLeavesTheConfigAlone(t *testing.T) {
	h := newHarness(t).withRepo(newFakeRepo(plugin("claude", "0.2.0")))
	h.must("plugins", "install", "claude", "--no-enable")
	if got := h.userConfigText(); got != "" {
		t.Errorf("config = %q, want no file", got)
	}
}

func TestPlugins_InstallEnablesAPluginThatWasAlreadyInstalled(t *testing.T) {
	repo := newFakeRepo(plugin("claude", "0.2.0"))
	repo.installed["claude"] = "0.2.0"
	h := newHarness(t).withRepo(repo).terminal()
	out := h.must("plugins", "install", "claude")
	if !strings.Contains(out, "claude 0.2.0 is already installed") || !strings.Contains(out, "enabled claude in ") || len(repo.installs) != 0 {
		t.Errorf("stdout = %q, installs = %v", out, repo.installs)
	}
}

func TestPlugins_InstallLeavesAnUpToDatePluginAloneAndPrintsNoName(t *testing.T) {
	repo := newFakeRepo(plugin("a", "1.0.0"), plugin("b", "1.0.0"))
	repo.installed["a"] = "1.0.0"
	h := newHarness(t).withRepo(repo)
	h.userConfig(`plugins = ["a"]` + "\n")
	if out := h.must("plugins", "install", "a", "b"); out != "b\n" {
		t.Errorf("stdout = %q, want only the plugin that changed", out)
	}
	repo.installed["a"] = "2.0.0"
	if out := h.must("plugins", "install", "a@latest"); out != "" || len(repo.installs) != 1 {
		t.Errorf("a newer build: stdout = %q, installs = %v", out, repo.installs)
	}
}

func TestPlugins_InstallReplacesAnOlderOrUnknownVersion(t *testing.T) {
	repo := newFakeRepo(plugin("claude", "0.2.0"), plugin("dev", "1.0.0"))
	repo.installed["claude"] = "0.1.0"
	repo.installed["dev"] = "dev"
	h := newHarness(t).withRepo(repo).terminal()
	out := h.must("plugins", "install", "claude", "dev", "--no-enable")
	for _, want := range []string{"updated claude 0.1.0 -> 0.2.0 (", "updated dev dev -> 1.0.0 ("} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout = %q, want %q", out, want)
		}
	}
}

func TestPlugins_InstallANamedVersionAlwaysInstallsExactlyThatRelease(t *testing.T) {
	repo := newFakeRepo(plugin("claude", "0.3.0", "0.2.0", "0.1.0"))
	repo.installed["claude"] = "0.3.0"
	h := newHarness(t).withRepo(repo).terminal()

	out := h.must("plugins", "install", "claude@0.1.0", "--no-enable")
	if !strings.Contains(out, "updated claude 0.3.0 -> 0.1.0 (") {
		t.Errorf("downgrade stdout = %q", out)
	}
	out = h.must("plugins", "install", "claude@v0.1.0", "--no-enable")
	if !strings.Contains(out, "reinstalled claude 0.1.0 (") {
		t.Errorf("same version stdout = %q", out)
	}
	out = h.must("plugins", "install", "claude@0.3.0", "--no-enable")
	if !strings.Contains(out, "updated claude 0.1.0 -> 0.3.0 (") {
		t.Errorf("explicit latest version stdout = %q", out)
	}
	if want := "claude@0.1.0 claude@0.1.0 claude@0.3.0"; strings.Join(repo.installs, " ") != want {
		t.Errorf("installs = %v, want %v", repo.installs, want)
	}
}

func TestPlugins_InstallAtLatestIsNotForced(t *testing.T) {
	repo := newFakeRepo(plugin("claude", "0.2.0"))
	repo.installed["claude"] = "0.2.0"
	h := newHarness(t).withRepo(repo)
	h.must("plugins", "install", "claude@latest", "--no-enable")
	if len(repo.installs) != 0 {
		t.Errorf("installs = %v, want none", repo.installs)
	}
}

func TestPlugins_InstallRejectsAVersionThatDoesNotExistOrParse(t *testing.T) {
	repo := newFakeRepo(plugin("claude", "0.2.0", "0.1.0"))
	h := newHarness(t).withRepo(repo)
	h.expectExit(cli.ExitUsage, "plugins", "install", "claude@9.9.9")
	if want := "blanc: plugin 'claude' has no release 9.9.9; available: 0.2.0, 0.1.0\n"; h.Err.String() != want {
		t.Errorf("stderr = %q, want %q", h.Err, want)
	}
	for _, bad := range []string{"claude@", "claude@1.0", "claude@1.0.0-rc.1", "claude@main"} {
		h.expectExit(cli.ExitUsage, "plugins", "install", bad)
	}
	if len(repo.installs) != 0 || h.userConfigText() != "" {
		t.Errorf("installs = %v, config = %q: a bad argument must change nothing", repo.installs, h.userConfigText())
	}
}

func TestPlugins_InstallNamingAPluginTwiceWithDifferentVersionsIsAnError(t *testing.T) {
	h := newHarness(t).withRepo(newFakeRepo(plugin("claude", "0.2.0", "0.1.0")))
	h.expectExit(cli.ExitUsage, "plugins", "install", "claude@0.1.0", "claude")
	if !strings.Contains(h.Err.String(), "named twice") {
		t.Errorf("stderr = %q", h.Err)
	}
	if out := h.must("plugins", "install", "claude@0.1.0", "claude@v0.1.0", "--no-enable"); out != "claude\n" {
		t.Errorf("the same version twice: stdout = %q", out)
	}
}

func TestPlugins_InstallWithNoEnableLeavesAnExistingListAlone(t *testing.T) {
	h := newHarness(t).withRepo(newFakeRepo(plugin("claude", "0.2.0")))
	h.userConfig("plugins = []\n")
	h.must("plugins", "install", "claude", "--no-enable")
	if got := h.userConfigText(); got != "plugins = []\n" {
		t.Errorf("config = %q", got)
	}
}

func TestPlugins_InstallQuietPrintsNothingOnATerminal(t *testing.T) {
	h := newHarness(t).withRepo(newFakeRepo(plugin("claude", "0.2.0"))).terminal()
	h.programsOnPath("claude")
	if out := h.must("plugins", "install", "claude", "-q"); out != "" {
		t.Errorf("stdout = %q", out)
	}
	if h.Err.String() != "" {
		t.Errorf("stderr = %q", h.Err)
	}
}

func TestPlugins_InstallUnknownNameIsAUsageError(t *testing.T) {
	repo := newFakeRepo(plugin("claude", "0.2.0"))
	h := newHarness(t).withRepo(repo)
	h.expectExit(cli.ExitUsage, "plugins", "install", "claude", "nope")
	if want := "blanc: unknown plugin 'nope'; run 'blanc plugins' to list the available plugins\n"; h.Err.String() != want {
		t.Errorf("stderr = %q, want %q", h.Err, want)
	}
	if len(repo.installs) != 0 {
		t.Errorf("installs = %v, want none: a bad name must stop before anything is installed", repo.installs)
	}
}

func TestPlugins_InstallNeedsAName(t *testing.T) {
	h := newHarness(t).withRepo(newFakeRepo())
	h.expectExit(cli.ExitUsage, "plugins", "install")
}

func TestPlugins_InstallStopsAtTheFirstFailureAndReportsWhatWasDone(t *testing.T) {
	repo := newFakeRepo(plugin("a", "1.0.0"), plugin("b", "1.0.0"), plugin("c", "1.0.0"))
	repo.failOn = "b"
	h := newHarness(t).withRepo(repo)
	h.expectExit(cli.ExitFailure, "plugins", "install", "a", "b", "c")
	if h.Out.String() != "a\n" {
		t.Errorf("stdout = %q, want only the plugin that was installed", h.Out)
	}
	if !strings.Contains(h.Err.String(), "blanc: install b 1.0.0: download failed") {
		t.Errorf("stderr = %q", h.Err)
	}
	if got := h.userConfigText(); got != "plugins = [\"a\"]\n" {
		t.Errorf("config = %q: the installed plugin should be enabled, the failed one not", got)
	}
}

func TestPlugins_InstallThatCannotEditTheConfigStillReportsTheInstall(t *testing.T) {
	h := newHarness(t).withRepo(newFakeRepo(plugin("claude", "0.2.0")))
	h.userConfig("plugins = [\n  \"a\", # keep\n]\n")
	h.expectExit(cli.ExitFailure, "plugins", "install", "claude")
	if h.Out.String() != "claude\n" || !strings.Contains(h.Err.String(), "the plugins were installed but could not be enabled") {
		t.Errorf("stdout = %q, stderr = %q", h.Out, h.Err)
	}
}

func TestPlugins_AnEnableFailureIsStillShownWhenTheInstallWasInterrupted(t *testing.T) {
	repo := newFakeRepo(plugin("a", "1.0.0"), plugin("b", "1.0.0"))
	repo.failOn = "b"
	h := newHarness(t).withRepo(repo)
	h.userConfig("plugins = [\n  \"x\", # keep\n]\n")
	h.expectExit(cli.ExitFailure, "plugins", "install", "a", "b")
	if !strings.Contains(h.Err.String(), "could not be enabled") || !strings.Contains(h.Err.String(), "install b 1.0.0") {
		t.Errorf("stderr = %q, want both errors", h.Err)
	}
}

func TestPlugins_InterruptedInstallExitsWith130(t *testing.T) {
	repo := newFakeRepo(plugin("claude", "0.2.0"))
	repo.listErr = fmt.Errorf("read the release list: %w", context.Canceled)
	h := newHarness(t).withRepo(repo)
	h.expectExit(cli.ExitInterrupted, "plugins", "install", "claude")
	if h.Err.String() != "" {
		t.Errorf("stderr = %q, want silence after Ctrl+C", h.Err)
	}
}

func TestPlugins_UpdateAlwaysReinstallsTheLatestRelease(t *testing.T) {
	repo := newFakeRepo(plugin("a", "2.0.0"), plugin("b", "2.0.0"), plugin("c", "2.0.0"), plugin("d", "2.0.0"))
	repo.installed["a"] = "1.0.0"
	repo.installed["c"] = "2.0.0"
	repo.installed["d"] = "dev"
	h := newHarness(t).withRepo(repo).terminal()

	out := h.must("plugins", "update")
	for _, want := range []string{"updated a 1.0.0 -> 2.0.0 (", "reinstalled c 2.0.0 (", "updated d dev -> 2.0.0 ("} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout = %q, want %q", out, want)
		}
	}
	if strings.Join(repo.installs, " ") != "a@2.0.0 c@2.0.0 d@2.0.0" {
		t.Errorf("installs = %v", repo.installs)
	}
	if _, ok := repo.installed["b"]; ok {
		t.Error("update installed b, which was not installed")
	}
}

func TestPlugins_UpdateOverwritesANewerBuildToo(t *testing.T) {
	repo := newFakeRepo(plugin("a", "0.1.0"))
	repo.installed["a"] = "0.2.0"
	h := newHarness(t).withRepo(repo).terminal()
	if out := h.must("plugins", "update"); !strings.Contains(out, "updated a 0.2.0 -> 0.1.0 (") {
		t.Errorf("stdout = %q", out)
	}
}

func TestPlugins_UpdateNamedPluginOnly(t *testing.T) {
	repo := newFakeRepo(plugin("a", "2.0.0"), plugin("b", "2.0.0"))
	repo.installed["a"] = "1.0.0"
	repo.installed["b"] = "1.0.0"
	h := newHarness(t).withRepo(repo).terminal()
	if out := h.must("plugins", "update", "b", "b"); out != "updated b 1.0.0 -> 2.0.0 (~/.local/bin/blanc-plugin-b)\n" {
		t.Errorf("stdout = %q", out)
	}
	if repo.installed["a"] != "1.0.0" {
		t.Error("update changed a, which was not named")
	}
}

func TestPlugins_UpdateNeverEnables(t *testing.T) {
	repo := newFakeRepo(plugin("claude", "0.2.0"))
	repo.installed["claude"] = "0.1.0"
	h := newHarness(t).withRepo(repo)
	h.must("plugins", "update")
	if got := h.userConfigText(); got != "" {
		t.Errorf("config = %q, want no file", got)
	}
}

func TestPlugins_UpdateWithNothingInstalledSaysSo(t *testing.T) {
	h := newHarness(t).withRepo(newFakeRepo(plugin("a", "2.0.0")))
	if out := h.must("plugins", "update"); out != "" {
		t.Errorf("piped stdout = %q, want nothing", out)
	}
	if out := h.must("plugins", "update", "--json"); out != "[]\n" {
		t.Errorf("json stdout = %q", out)
	}
	if out := h.terminal().must("plugins", "update"); !strings.Contains(out, "no plugins are installed") {
		t.Errorf("terminal stdout = %q", out)
	}
}

func TestPlugins_UpdateOfAPluginThatIsNotInstalledFails(t *testing.T) {
	h := newHarness(t).withRepo(newFakeRepo(plugin("a", "2.0.0")))
	h.expectExit(cli.ExitFailure, "plugins", "update", "a")
	if want := "blanc: plugin 'a' is not installed; run 'blanc plugins install a'\n"; h.Err.String() != want {
		t.Errorf("stderr = %q, want %q", h.Err, want)
	}
}

func TestPlugins_UpdateTakesNamesOnly(t *testing.T) {
	repo := newFakeRepo(plugin("a", "2.0.0"))
	repo.installed["a"] = "1.0.0"
	h := newHarness(t).withRepo(repo)
	for _, arg := range []string{"a@1.0.0", "a@latest", "owner/repo", "zion-off/blanc/plugins/a"} {
		h.expectExit(cli.ExitUsage, "plugins", "update", arg)
	}
	h.expectExit(cli.ExitUsage, "plugins", "update", "nope")
	if len(repo.installs) != 0 {
		t.Errorf("installs = %v", repo.installs)
	}
}

func TestPlugins_WarnsWhenTheProgramCannotBeFoundOnPath(t *testing.T) {
	h := newHarness(t).withRepo(newFakeRepo(plugin("a", "1.0.0")))
	h.must("plugins", "install", "a")
	if !strings.Contains(h.Err.String(), "blanc: warning: ") || !strings.Contains(h.Err.String(), "is not on your PATH") {
		t.Errorf("stderr = %q", h.Err)
	}

	h.programsOnPath("b")
	h.repo = newFakeRepo(plugin("b", "1.0.0"))
	h.must("plugins", "install", "b")
	if h.Err.String() != "" {
		t.Errorf("stderr = %q, want no warning when the directory is on PATH", h.Err)
	}
}

func TestPlugins_WarnsWhenAnotherProgramComesFirstOnPath(t *testing.T) {
	h := newHarness(t).withRepo(newFakeRepo(plugin("a", "1.0.0")))
	other := filepath.Join(h.home, "other")
	h.writeFile(filepath.Join(other, "blanc-plugin-a"), "x")
	h.environ = map[string]string{"PATH": other + string(filepath.ListSeparator) + filepath.Join(h.home, ".local", "bin")}
	h.must("plugins", "install", "a")
	if !strings.Contains(h.Err.String(), "another blanc-plugin-a at "+filepath.Join(other, "blanc-plugin-a")+" comes first on your PATH") {
		t.Errorf("stderr = %q", h.Err)
	}
}

func TestPlugins_HelpListsEverySubcommand(t *testing.T) {
	h := newHarness(t).withRepo(newFakeRepo())
	root := h.must("--help")
	for _, want := range []string{"plugins ", "plugins install NAME[@VERSION]...", "plugins update [NAME]...", "plugins enable NAME...", "plugins disable NAME..."} {
		if !strings.Contains(root, want) {
			t.Errorf("root help lacks %q", want)
		}
	}
	help := h.must("plugins", "--help")
	for _, want := range []string{"plugins install NAME[@VERSION]...", "plugins update [NAME]...", "plugins enable NAME...", "plugins disable NAME...", "--prefix DIR"} {
		if !strings.Contains(help, want) {
			t.Errorf("plugins help lacks %q: %q", want, help)
		}
	}
}
