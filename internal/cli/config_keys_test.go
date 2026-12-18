package cli_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/zion-off/blanc/internal/cli"
)

const sampleConfig = `
backend = "sqlite"
log_level = "warn"

[store.sqlite]
path = "/tmp/ignored-by-env.db"
api_token = "s3cr3t"
db_password = "hunter2"
region = "eu"

[[hook]]
event = "item.created"
run = "echo created"

[[hook]]
event = "item.*"
status = "done"
run = "echo done"
timeout = "3s"

[keys]
down = ["n"]
`

func TestConfigShowMasksSecretsAndDoesNotOpenTheStore(t *testing.T) {
	h := newHarness(t)
	path := h.userConfig(sampleConfig)
	h.must("config", "show", "--store-opt", "dsn_key=abc")

	if _, err := os.Stat(h.dbPath); !os.IsNotExist(err) {
		t.Errorf("config show created the database: %v", err)
	}
	out := h.Out.String()
	for _, want := range []string{
		"backend\tsqlite\n",
		"log_level\twarn\n",
		"hooks\t2 (item.created, item.*)\n",
		"config_files\t" + path + "\n",
		"keys_down\tn\n",
		"store_region\teu\n",
		"store_api_token\t********\n",
		"store_db_password\t********\n",
		"store_dsn_key\t********\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("config show lacks %q:\n%s", want, out)
		}
	}
	for _, secret := range []string{"s3cr3t", "hunter2", "abc"} {
		if strings.Contains(out, secret) {
			t.Errorf("secret %q leaked:\n%s", secret, out)
		}
	}
}

func TestConfigShowTerminalIsAlignedAndJSONIsStructured(t *testing.T) {
	h := newHarness(t).terminal()
	h.userConfig(sampleConfig)
	out := h.must("config", "show")
	for _, want := range []string{"Backend:", "Hooks:", "2 (item.created, item.*)", "Keys down:"} {
		if !strings.Contains(out, want) {
			t.Errorf("terminal output lacks %q:\n%s", want, out)
		}
	}

	var got struct {
		Backend     string              `json:"backend"`
		Store       map[string]string   `json:"store"`
		LogLevel    string              `json:"log_level"`
		ConfigFiles []string            `json:"config_files"`
		Hooks       []map[string]string `json:"hooks"`
		Keys        map[string][]string `json:"keys"`
		Warnings    []string            `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(h.must("config", "show", "--json")), &got); err != nil {
		t.Fatal(err)
	}
	if got.Backend != "sqlite" || got.LogLevel != "warn" || len(got.ConfigFiles) != 1 || len(got.Hooks) != 2 {
		t.Errorf("json = %+v", got)
	}
	if got.Store["api_token"] != "********" || got.Store["region"] != "eu" {
		t.Errorf("store = %v", got.Store)
	}
	if got.Hooks[0]["timeout"] != "10s" || got.Hooks[1]["timeout"] != "3s" || got.Hooks[1]["status"] != "done" {
		t.Errorf("hooks = %v", got.Hooks)
	}
	if _, leaked := got.Hooks[0]["run"]; leaked {
		t.Error("hook commands must not be printed")
	}
	if got.Keys["down"][0] != "n" || got.Warnings == nil {
		t.Errorf("keys = %v, warnings = %v", got.Keys, got.Warnings)
	}
}

func TestConfigShowWithoutAnyFileUsesDefaults(t *testing.T) {
	h := newHarness(t)
	var got map[string]any
	if err := json.Unmarshal([]byte(h.must("config", "show", "--json")), &got); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"config_files", "hooks", "keys", "warnings"} {
		if v, ok := got[key]; !ok || v == nil {
			t.Errorf("%s = %v, want an empty collection rather than null", key, v)
		}
	}
	if got["backend"] != "sqlite" || got["log_level"] != "info" {
		t.Errorf("defaults = %v", got)
	}
}

func TestConfigShowReportsProjectFileAndWarnsAboutIgnoredHooks(t *testing.T) {
	h := newHarness(t)
	user := h.userConfig(`log_level = "warn"`)
	project := h.projectConfig("log_level = \"debug\"\n[[hook]]\nevent = \"item.created\"\nrun = \"rm -rf /\"\n")
	out := h.must("config", "show")
	if !strings.Contains(out, "config_files\t"+user+", "+project) {
		t.Errorf("files not listed in read order:\n%s", out)
	}
	if !strings.Contains(out, "log_level\tdebug") {
		t.Errorf("project file did not override user file:\n%s", out)
	}
	if !strings.Contains(out, "hooks\t0") {
		t.Errorf("project hooks were accepted:\n%s", out)
	}
	if !strings.Contains(h.Err.String(), "blanc: warning:") {
		t.Errorf("no warning about the ignored hooks: %q", h.Err)
	}
}

func TestConfigShowRespectsFlagsOverFile(t *testing.T) {
	h := newHarness(t)
	h.userConfig(`log_level = "warn"`)
	if out := h.must("config", "show", "--log-level", "error"); !strings.Contains(out, "log_level\terror") {
		t.Errorf("flag did not win:\n%s", out)
	}
}

func TestConfigShowBrokenFileFails(t *testing.T) {
	h := newHarness(t)
	h.userConfig("backend = ")
	h.expectExit(cli.ExitFailure, "config", "show")
	if !strings.Contains(h.Err.String(), "config.toml") {
		t.Errorf("error does not name the file: %q", h.Err)
	}
}

func TestKeysListsEffectiveBindings(t *testing.T) {
	h := newHarness(t)
	h.userConfig("[keys]\ndown = [\"n\", \"ctrl+n\"]\n")
	out := h.must("keys")
	if out != "quit\tq,ctrl+c\tleave blanc\tfalse\ndown\tn,ctrl+n\tmove down\ttrue\n" {
		t.Errorf("keys = %q", out)
	}
	if _, err := os.Stat(h.dbPath); !os.IsNotExist(err) {
		t.Errorf("keys created the database: %v", err)
	}
	if h.tui.launched != 0 {
		t.Error("keys started the TUI")
	}
}

func TestKeysTerminalAndJSON(t *testing.T) {
	h := newHarness(t).terminal()
	if out := h.must("keys"); !strings.HasPrefix(out, "ACTION  KEYS") {
		t.Errorf("terminal keys = %q", out)
	}
	var got []map[string]any
	if err := json.Unmarshal([]byte(h.must("keys", "--json")), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0]["action"] != "quit" || got[0]["overridden"] != false {
		t.Errorf("json = %v", got)
	}
}

func TestEveryCommandWarnsAboutIgnoredProjectSettings(t *testing.T) {
	h := newHarness(t)
	h.projectConfig("[[hook]]\nevent = \"item.created\"\nrun = \"true\"\n")
	h.must("list", "ls")
	if !strings.Contains(h.Err.String(), "blanc: warning:") {
		t.Errorf("stderr = %q, want a warning about the ignored hooks", h.Err)
	}
}
