package config_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/zion-off/blanc/internal/config"
)

func edit(t *testing.T, before string, enable bool, names ...string) (config.PluginEdit, string, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "blanc", "config.toml")
	if before != "\x00missing" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(before), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	change := config.DisablePlugins
	if enable {
		change = config.EnablePlugins
	}
	result, err := change(path, names)
	after, _ := os.ReadFile(path)
	return result, string(after), err
}

func TestEditPlugins(t *testing.T) {
	cases := []struct {
		name    string
		before  string
		enable  bool
		names   []string
		after   string
		changed []string
	}{
		{"adds to an empty list", "plugins = []\n", true, []string{"claude"}, "plugins = [\"claude\"]\n", []string{"claude"}},
		{"appends to a list", "plugins = [\"a\"]\n", true, []string{"b"}, "plugins = [\"a\", \"b\"]\n", []string{"b"}},
		{"keeps what follows on the line", "plugins=[\"a\"] # mine\nuser = \"sam\"\n", true, []string{"b"}, "plugins = [\"a\", \"b\"] # mine\nuser = \"sam\"\n", []string{"b"}},
		{"rewrites a list over several lines", "user = \"sam\"\nplugins = [\n  \"a\",\n  \"b\",\n]\ntheme = \"dark\"\n", true, []string{"c"}, "user = \"sam\"\nplugins = [\"a\", \"b\", \"c\"]\ntheme = \"dark\"\n", []string{"c"}},
		{"adding a present name changes nothing", "plugins = [\"a\"]\n", true, []string{"a"}, "plugins = [\"a\"]\n", nil},
		{"adds several and skips a repeat", "plugins = [\"a\"]\n", true, []string{"b", "a", "c"}, "plugins = [\"a\", \"b\", \"c\"]\n", []string{"b", "c"}},
		{"removes a name", "plugins = [\"a\", \"b\"]\n", false, []string{"a"}, "plugins = [\"b\"]\n", []string{"a"}},
		{"removing the last name leaves an empty list", "plugins = [\"a\"]\n", false, []string{"a"}, "plugins = []\n", []string{"a"}},
		{"removing an absent name changes nothing", "plugins = [\"a\"]\n", false, []string{"b"}, "plugins = [\"a\"]\n", nil},
		{"removing from a file without the key changes nothing", "user = \"sam\"\n", false, []string{"a"}, "user = \"sam\"\n", nil},
		{"creates the file", "\x00missing", true, []string{"claude"}, "plugins = [\"claude\"]\n", []string{"claude"}},
		{"adds the key to an empty file", "", true, []string{"claude"}, "plugins = [\"claude\"]\n", []string{"claude"}},
		{"adds the key after other top-level keys", "user = \"sam\"\n", true, []string{"claude"}, "user = \"sam\"\nplugins = [\"claude\"]\n", []string{"claude"}},
		{"adds the key to a file without a final newline", "user = \"sam\"", true, []string{"claude"}, "user = \"sam\"\nplugins = [\"claude\"]\n", []string{"claude"}},
		{"adds the key before the first table and its comment", "user = \"sam\"\n\n# colors\n[colors.dark]\nbg = \"#000000\"\n", true, []string{"claude"}, "user = \"sam\"\n\nplugins = [\"claude\"]\n\n# colors\n[colors.dark]\nbg = \"#000000\"\n", []string{"claude"}},
		{"does not mistake a table key for the top-level list", "[plugin.claude]\ntimeout = \"5s\"\n", true, []string{"claude"}, "plugins = [\"claude\"]\n\n[plugin.claude]\ntimeout = \"5s\"\n", []string{"claude"}},
		{"keeps CRLF line ends", "user = \"sam\"\r\n[x]\r\n", true, []string{"claude"}, "user = \"sam\"\r\nplugins = [\"claude\"]\r\n\r\n[x]\r\n", []string{"claude"}},
		{"keeps a bracket inside a string", "plugins = [\"a]\"]\n", true, []string{"b"}, "plugins = [\"a]\", \"b\"]\n", []string{"b"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			result, after, err := edit(t, c.before, c.enable, c.names...)
			if err != nil {
				t.Fatal(err)
			}
			if after != c.after {
				t.Errorf("file = %q, want %q", after, c.after)
			}
			if !slices.Equal(result.Changed, c.changed) {
				t.Errorf("changed = %v, want %v", result.Changed, c.changed)
			}
		})
	}
}

func TestEditPlugins_LeavesEveryOtherSettingAlone(t *testing.T) {
	before := "# my config\nuser = \"sam\"\n\n[[hook]]\nevent = \"item.created\"\nrun = \"echo hi\" # greet\n\n[store.sqlite]\npath = \"~/x.db\"\n"
	_, after, err := edit(t, before, true, "claude")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(after, "# my config\nuser = \"sam\"\n\nplugins = [\"claude\"]\n\n[[hook]]") || !strings.HasSuffix(after, "run = \"echo hi\" # greet\n\n[store.sqlite]\npath = \"~/x.db\"\n") {
		t.Errorf("file = %q", after)
	}
}

func TestEditPlugins_RefusesWhatItCannotEditSafely(t *testing.T) {
	cases := map[string]string{
		"a comment inside the list":  "plugins = [\n  \"a\", # first\n]\n",
		"a value that is not a list": "plugins = \"claude\"\n",
		"a list of numbers":          "plugins = [1]\n",
		"a file that does not parse": "plugins = [\n",
		"a quoted key":               "\"plugins\" = [\"a\"]\n",
	}
	for name, before := range cases {
		t.Run(name, func(t *testing.T) {
			_, after, err := edit(t, before, true, "b")
			if err == nil {
				t.Fatal("edit succeeded")
			}
			if after != before {
				t.Errorf("file changed to %q", after)
			}
		})
	}
}

func TestEditPlugins_WritesThroughASymlink(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "dotfiles", "blanc.toml")
	link := filepath.Join(dir, "config", "blanc", "config.toml")
	for _, d := range []string{filepath.Dir(real), filepath.Dir(link)} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(real, []byte("plugins = []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if _, err := config.EnablePlugins(link, []string{"claude"}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link was replaced: %v, %v", info, err)
	}
	if got, _ := os.ReadFile(real); string(got) != "plugins = [\"claude\"]\n" {
		t.Errorf("target = %q", got)
	}
	if info, _ := os.Stat(real); info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want 0600", info.Mode().Perm())
	}
}

func TestEditPlugins_NoChangeCreatesNoFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "blanc", "config.toml")
	result, err := config.DisablePlugins(path, []string{"claude"})
	if err != nil || len(result.Changed) != 0 {
		t.Fatalf("result = %+v, %v", result, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("file exists: %v", err)
	}
}

func TestEditPlugins_RefusesADanglingSymlinkInsteadOfReplacingIt(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "config.toml")
	if err := os.Symlink(filepath.Join(dir, "missing.toml"), link); err != nil {
		t.Fatal(err)
	}
	if _, err := config.EnablePlugins(link, []string{"claude"}); err == nil || !strings.Contains(err.Error(), "symbolic link") {
		t.Fatalf("err = %v", err)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link was replaced: %v, %v", info, err)
	}
}

func TestEditPlugins_ConcurrentEditsKeepEveryName(t *testing.T) {
	path := filepath.Join(t.TempDir(), "blanc", "config.toml")
	names := []string{"a", "b", "c", "d", "e", "f", "g", "h"}
	var wg sync.WaitGroup
	for _, name := range names {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := config.EnablePlugins(path, []string{name}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	data, _ := os.ReadFile(path)
	for _, name := range names {
		if !strings.Contains(string(data), `"`+name+`"`) {
			t.Errorf("%s was lost: %s", name, data)
		}
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Errorf("directory holds %d entries, want only config.toml", len(entries))
	}
}
