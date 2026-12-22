package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zion-off/blanc/internal/cli"
	"github.com/zion-off/blanc/internal/config"
	"github.com/zion-off/blanc/internal/domain"
)

func TestHelpGoesToStdoutAndExitsZero(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"-h"}, {"help"}} {
		h := newHarness(t)
		out := h.must(args...)
		for _, want := range []string{"Usage:", "Commands:", "Environment:", "Examples:", "item add LIST [TITLE|-]", "BLANC_STORE_<KEY>"} {
			if !strings.Contains(out, want) {
				t.Errorf("blanc %v: help lacks %q", args, want)
			}
		}
		if h.Err.String() != "" {
			t.Errorf("blanc %v: stderr = %q, want empty", args, h.Err)
		}
	}
}

func TestVersion(t *testing.T) {
	h := newHarness(t)
	if out := h.must("--version"); out != "blanc 1.2.3\n" {
		t.Errorf("--version = %q", out)
	}
}

func TestHelpAndVersionDoNotOpenTheStore(t *testing.T) {
	h := newHarness(t)
	h.must("--help")
	h.must("--version")
	h.must("item", "add", "--help")
	h.must("help", "list", "ls")
	if _, err := os.Stat(h.dbPath); !os.IsNotExist(err) {
		t.Errorf("database was created by help or version: %v", err)
	}
}

func TestUnknownCommand(t *testing.T) {
	h := newHarness(t)
	h.expectExit(cli.ExitUsage, "frobnicate")
	if got := h.Err.String(); got != "blanc: unknown command 'frobnicate'; try 'blanc --help'\n" {
		t.Errorf("stderr = %q", got)
	}
	if h.Out.String() != "" {
		t.Errorf("stdout = %q, want empty", h.Out)
	}
}

func TestUnknownSubcommand(t *testing.T) {
	h := newHarness(t)
	h.expectExit(cli.ExitUsage, "item", "frobnicate")
	if !strings.Contains(h.Err.String(), "unknown command 'item frobnicate'") {
		t.Errorf("stderr = %q", h.Err)
	}
}

func TestNounAloneShowsGroupUsageOnStderr(t *testing.T) {
	h := newHarness(t)
	h.expectExit(cli.ExitUsage, "item")
	if !strings.Contains(h.Err.String(), "item add") || h.Out.String() != "" {
		t.Errorf("stdout = %q, stderr = %q", h.Out, h.Err)
	}
}

func TestGroupHelpExitsZero(t *testing.T) {
	h := newHarness(t)
	out := h.must("item", "--help")
	if !strings.Contains(out, "item mv") {
		t.Errorf("group help = %q", out)
	}
}

func TestCommandHelp(t *testing.T) {
	h := newHarness(t)
	out := h.must("item", "add", "-h")
	for _, want := range []string{"blanc item add LIST [TITLE|-]", "--notes", "--before", "Run 'blanc --help'"} {
		if !strings.Contains(out, want) {
			t.Errorf("command help lacks %q:\n%s", want, out)
		}
	}
}

func TestNoArgumentsWithoutTerminalPrintsUsageToStderr(t *testing.T) {
	h := newHarness(t)
	h.expectExit(cli.ExitUsage)
	if h.Out.String() != "" || !strings.Contains(h.Err.String(), "Usage:") {
		t.Errorf("stdout = %q, stderr = %q", h.Out, h.Err)
	}
	if h.tui.launched != 0 {
		t.Error("TUI launched without a terminal")
	}
}

func TestNoArgumentsOnTerminalOpensTUI(t *testing.T) {
	h := newHarness(t).terminal()
	h.must()
	if h.tui.launched != 1 {
		t.Errorf("TUI launched %d times, want 1", h.tui.launched)
	}
}

func TestFlagsOnlyOnTerminalOpensTUI(t *testing.T) {
	h := newHarness(t).terminal()
	h.must("--backend", "sqlite")
	if h.tui.launched != 1 {
		t.Errorf("TUI launched %d times, want 1", h.tui.launched)
	}
}

func TestUnknownFlagIsAUsageError(t *testing.T) {
	h := newHarness(t)
	h.expectExit(cli.ExitUsage, "list", "ls", "--bogus")
	if !strings.Contains(h.Err.String(), "unknown flag: --bogus; try 'blanc list ls --help'") {
		t.Errorf("stderr = %q", h.Err)
	}
}

func TestMissingArgumentIsAUsageError(t *testing.T) {
	h := newHarness(t)
	h.expectExit(cli.ExitUsage, "list", "add")
	if !strings.Contains(h.Err.String(), "usage: list add NAME") {
		t.Errorf("stderr = %q", h.Err)
	}
}

func TestExtraArgumentIsAUsageError(t *testing.T) {
	h := newHarness(t)
	h.expectExit(cli.ExitUsage, "list", "ls", "extra")
	if !strings.Contains(h.Err.String(), "unexpected argument 'extra' (usage: list ls)") {
		t.Errorf("stderr = %q", h.Err)
	}
}

func TestUnknownSubcommandOfACommandIsNamed(t *testing.T) {
	for _, group := range []string{"retention", "plugins"} {
		h := newHarness(t)
		h.expectExit(cli.ExitUsage, group, "bogus")
		want := "unknown command '" + group + " bogus'; try 'blanc " + group + " --help'"
		if !strings.Contains(h.Err.String(), want) {
			t.Errorf("stderr = %q, want %q", h.Err, want)
		}
	}
}

func TestOptionsBeforeASubcommandAreExplained(t *testing.T) {
	h := newHarness(t)
	h.expectExit(cli.ExitUsage, "retention", "--json", "set")
	if !strings.Contains(h.Err.String(), "put options after the whole command: 'blanc retention set [OPTION]...'") {
		t.Errorf("stderr = %q", h.Err)
	}
}

func TestCommandHelpLeavesGlobalOptionsToRootHelp(t *testing.T) {
	h := newHarness(t)
	out := h.must("retention", "--help")
	if strings.Contains(out, "--author") || !strings.Contains(out, "Run 'blanc --help'") {
		t.Errorf("retention help = %q", out)
	}
	if root := h.must("--help"); !strings.Contains(root, "--author") {
		t.Errorf("root help = %q", root)
	}
	h.must("retention", "--author", "sam")
}

func TestCommandHelpListsItsSubcommands(t *testing.T) {
	h := newHarness(t)
	for _, args := range [][]string{{"retention", "--help"}, {"help", "retention"}} {
		if out := h.must(args...); !strings.Contains(out, "retention set") || !strings.Contains(out, "--archive-after DAYS") {
			t.Errorf("%v = %q", args, out)
		}
	}
}

func TestOptionsAfterOperandsAndDoubleDash(t *testing.T) {
	h := newHarness(t)
	h.must("list", "add", "Work", "-a", "sam")
	h.must("list", "add", "--", "-dashed")
	out := h.must("list", "ls", "--json")
	if !strings.Contains(out, `"name":"-dashed"`) || !strings.Contains(out, `"assignee":"sam"`) {
		t.Errorf("lists = %s", out)
	}
}

func TestGlobalFlagsWorkBeforeAndAfterTheCommand(t *testing.T) {
	h := newHarness(t)
	h.expectExit(cli.ExitUsage, "--backend", "nonexistent", "list", "ls")
	if !strings.Contains(h.Err.String(), "unknown backend") {
		t.Errorf("stderr = %q", h.Err)
	}
	h.expectExit(cli.ExitUsage, "list", "ls", "--backend=nonexistent")
	if !strings.Contains(h.Err.String(), "unknown backend") {
		t.Errorf("stderr = %q", h.Err)
	}
}

func TestStoreOptionOverridesPath(t *testing.T) {
	h := newHarness(t)
	other := h.dbPath + ".other"
	h.must("--store-opt", "path="+other, "list", "add", "Elsewhere")
	if _, err := os.Stat(other); err != nil {
		t.Errorf("store-opt path not used: %v", err)
	}
	if out := h.must("list", "ls", "--json"); strings.Contains(out, "Elsewhere") {
		t.Errorf("default store sees the other store's list: %s", out)
	}
}

func TestInvalidLogLevelIsAUsageError(t *testing.T) {
	h := newHarness(t)
	h.expectExit(cli.ExitUsage, "--log-level", "loud", "list", "ls")
	if !strings.Contains(h.Err.String(), "log level") {
		t.Errorf("stderr = %q", h.Err)
	}
}

func TestVerboseMirrorsLogsToStderr(t *testing.T) {
	h := newHarness(t)
	h.opener.Stderr = nil
	var mirrored syncBuffer
	h.opener.Stderr = &mirrored
	h.must("-v", "list", "add", "Work")
	if !strings.Contains(mirrored.String(), "list created") {
		t.Errorf("verbose logs = %q", mirrored.String())
	}
}

func TestSilentByDefaultOnSuccess(t *testing.T) {
	h := newHarness(t)
	h.must("list", "add", "Work")
	if h.Err.String() != "" {
		t.Errorf("stderr = %q, want empty", h.Err)
	}
}

func TestJSONBeforeTheCommandAppliesToIt(t *testing.T) {
	h := newHarness(t)
	h.must("list", "add", "Work")
	h.must("item", "add", "Work", "a")
	if out := h.must("--json", "list", "ls"); !strings.Contains(out, `"name":"Work"`) {
		t.Errorf("blanc --json list ls = %q", out)
	}
	if out := h.must("--json", "keys"); !strings.HasPrefix(out, "[") {
		t.Errorf("blanc --json keys = %q", out)
	}
	h.expectExit(cli.ExitUsage, "--json", "item", "mv", "1", "--top")
	if !strings.Contains(h.Err.String(), "--json") || !strings.Contains(h.Err.String(), "item mv") {
		t.Errorf("stderr = %q", h.Err)
	}
	h.terminal().expectExit(cli.ExitUsage, "--json")
	if h.tui.launched != 0 {
		t.Error("--json without a command opened the interactive view")
	}
}

func TestVersionAfterACommand(t *testing.T) {
	h := newHarness(t)
	for _, args := range [][]string{{"list", "ls", "--version"}, {"keys", "--version"}, {"item", "add", "Work", "x", "--version"}, {"item", "--version"}} {
		if out := h.must(args...); out != "blanc 1.2.3\n" {
			t.Errorf("blanc %v = %q", args, out)
		}
	}
	if _, err := os.Stat(h.dbPath); !os.IsNotExist(err) {
		t.Errorf("database was created by --version: %v", err)
	}
}

func TestInteractiveViewAlwaysRecordsTheUserAsAuthor(t *testing.T) {
	h := newHarness(t).terminal()
	h.opener.Sources = withEnviron(h.opener.Sources, "BLANC_AUTHOR=claude:abc")
	h.must("--author", "mark:7")
	if h.tui.launched != 1 {
		t.Fatal("TUI was not launched")
	}
	if got := h.tui.runtime.Config.Author; got != domain.UserAuthor {
		t.Errorf("TUI author = %q, want user", got)
	}
}

func withEnviron(sources func(config.Overrides) config.Sources, extra ...string) func(config.Overrides) config.Sources {
	return func(o config.Overrides) config.Sources {
		src := sources(o)
		src.Environ = append(src.Environ, extra...)
		return src
	}
}

func writeUserConfig(t *testing.T, h *harness, body string) {
	t.Helper()
	dir := filepath.Join(h.home, "config", "blanc")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestConfiguredUserNameIsTheDefaultAuthorAndTheInteractiveAuthor(t *testing.T) {
	h := newHarness(t)
	writeUserConfig(t, h, `user = "zion"`)
	h.must("list", "add", "Work")
	var added, flagged map[string]any
	if err := json.Unmarshal([]byte(h.must("item", "add", "Work", "a", "--json")), &added); err != nil {
		t.Fatal(err)
	}
	if added["created_by"] != "zion" {
		t.Errorf("created_by = %v, want zion", added["created_by"])
	}
	if err := json.Unmarshal([]byte(h.must("--author", "claude:abc", "item", "add", "Work", "b", "--json")), &flagged); err != nil {
		t.Fatal(err)
	}
	if flagged["created_by"] != "claude:abc" {
		t.Errorf("created_by = %v, want claude:abc", flagged["created_by"])
	}

	h = newHarness(t).terminal()
	writeUserConfig(t, h, `user = "zion"`)
	h.opener.Sources = withEnviron(h.opener.Sources, "BLANC_AUTHOR=claude:abc")
	h.must("--author", "mark:7")
	if got := h.tui.runtime.Config.Author.String(); got != "zion" {
		t.Errorf("interactive author = %q, want zion", got)
	}
}
