package cli_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/zion-off/blanc/internal/cli"
)

func TestPlugins_ListShowsInstalledLatestEnabledAndSource(t *testing.T) {
	repo := newFakeRepo(plugin("claude", "0.2.0", "0.1.0"), plugin("other", "1.0.0"))
	repo.installed["claude"] = "0.1.0"
	h := newHarness(t).withRepo(repo)

	want := "claude\t0.1.0\t0.2.0\tfalse\tupdate available\tzion-off/blanc\nother\t\t1.0.0\tfalse\tnot installed\tzion-off/blanc\n"
	if got := h.must("plugins"); got != want {
		t.Errorf("piped output = %q, want %q", got, want)
	}
	out := h.terminal().must("plugins")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 3 || !strings.HasPrefix(lines[0], "NAME") || !strings.Contains(lines[0], "ENABLED") || !strings.HasSuffix(strings.TrimSpace(lines[0]), "SOURCE") {
		t.Errorf("terminal output = %q", out)
	}
	if h.Err.String() != "" {
		t.Errorf("stderr = %q, want nothing", h.Err)
	}
}

func TestPlugins_ListJSON(t *testing.T) {
	repo := newFakeRepo(plugin("claude", "0.2.0"), plugin("dev", "1.0.0"))
	repo.installed["claude"] = "0.2.0"
	repo.installed["dev"] = ""
	h := newHarness(t).withRepo(repo)
	h.userConfig(`plugins = ["claude"]` + "\n")

	var got []map[string]any
	if err := json.Unmarshal([]byte(h.must("plugins", "--json")), &got); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(h.home, ".local", "bin")
	want := []map[string]any{
		{"name": "claude", "installed": "0.2.0", "latest": "0.2.0", "enabled": true, "status": "up to date", "source": "zion-off/blanc", "path": filepath.Join(bin, "blanc-plugin-claude")},
		{"name": "dev", "installed": "unknown", "latest": "1.0.0", "enabled": false, "status": "unknown version", "source": "zion-off/blanc", "path": filepath.Join(bin, "blanc-plugin-dev")},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("json = %v\nwant   %v", got, want)
	}
}

func TestPlugins_ListIncludesPluginsInstalledFromAnotherRepository(t *testing.T) {
	repo := newFakeRepo(plugin("claude", "0.2.0"))
	repo.publish(acmeRepo, release{name: "acme", dir: "tools/acme", versions: []string{"0.3.0"}})
	repo.publish("someone/else", release{name: "unrelated", dir: "x", versions: []string{"1.0.0"}})
	repo.installed["acme"] = "0.3.0"
	repo.origins["acme"] = acmeRepo
	h := newHarness(t).withRepo(repo)

	out := h.must("plugins")
	if !strings.Contains(out, "acme\t0.3.0\t0.3.0\tfalse\tup to date\t"+acmeRepo+"\n") || strings.Contains(out, "unrelated") {
		t.Errorf("output = %q", out)
	}
}

func TestPlugins_ListWarnsWhenTheReleaseListWasCutShort(t *testing.T) {
	repo := newFakeRepo(plugin("claude", "0.2.0"))
	repo.truncated = true
	h := newHarness(t).withRepo(repo)
	h.must("plugins")
	if !strings.Contains(h.Err.String(), "blanc: warning: the release list was cut short") {
		t.Errorf("stderr = %q", h.Err)
	}
}

func TestPlugins_ListRejectsOperands(t *testing.T) {
	h := newHarness(t).withRepo(newFakeRepo())
	h.expectExit(cli.ExitUsage, "plugins", "claude")
}

func TestPlugins_ListFailureIsReported(t *testing.T) {
	repo := newFakeRepo()
	repo.listErr = errors.New("read the release list: github answered 403 Forbidden; if it is rate limiting you, set GITHUB_TOKEN")
	h := newHarness(t).withRepo(repo)
	h.expectExit(cli.ExitFailure, "plugins")
	if !strings.Contains(h.Err.String(), "blanc: zion-off/blanc: read the release list") || h.Out.String() != "" {
		t.Errorf("stdout = %q, stderr = %q", h.Out, h.Err)
	}
}

func TestPlugins_PrefixAndEnvironmentChooseTheDirectory(t *testing.T) {
	repo := newFakeRepo(plugin("a", "1.0.0"))
	h := newHarness(t).withRepo(repo)
	prefix := t.TempDir()

	h.must("plugins", "--prefix", prefix)
	h.environ = map[string]string{"BLANC_PREFIX": filepath.Join(prefix, "env")}
	h.must("plugins")
	h.must("plugins", "--prefix="+filepath.Join(prefix, "flag"))

	want := []string{filepath.Join(prefix, "bin"), filepath.Join(prefix, "env", "bin"), filepath.Join(prefix, "flag", "bin")}
	if !slices.Equal(repo.dirs, want) {
		t.Errorf("directories = %v, want %v", repo.dirs, want)
	}
}
