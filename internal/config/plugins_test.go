package config_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/config"
)

func TestPlugins_ComeFromTheUserFileInTheOrderListed(t *testing.T) {
	files := map[string]string{userFile: `
plugins = ["claude", "ci"]

[plugin.claude]
command = "/opt/blanc-plugin-claude"
timeout = "5s"
menu_timeout = "2s"
check_timeout = "3s"

[plugin.unused]
command = "elsewhere"
`}
	cfg, err := config.Load(layered("/anywhere", files))
	if err != nil {
		t.Fatal(err)
	}
	want := []config.Plugin{{Name: "claude", Command: "/opt/blanc-plugin-claude", Timeout: 5 * time.Second, MenuLimit: 2 * time.Second, CheckLimit: 3 * time.Second}, {Name: "ci"}}
	if !slices.Equal(cfg.Plugins, want) {
		t.Errorf("plugins = %+v, want %+v; a table alone must not enable a plugin", cfg.Plugins, want)
	}
	if len(cfg.Warnings) != 0 {
		t.Errorf("warnings = %q", cfg.Warnings)
	}
}

func TestPlugins_InvalidRegistrationsAreErrorsThatNameTheFileAndTheKey(t *testing.T) {
	bad := map[string]struct{ content, mention string }{
		"unknown key":       {"plugins = [\"ci\"]\n[plugin.ci]\noptions = { model = \"x\" }", "plugin.ci.options: unknown key; a plugin takes only command, timeout, menu_timeout and check_timeout,"},
		"invalid name":      {"plugins = [\"Claude\"]", `"Claude"`},
		"reserved name":     {"plugins = [\"user\"]", `"user"`},
		"listed twice":      {"plugins = [\"ci\", \"ci\"]", `"ci"`},
		"bad timeout":       {"plugins = [\"ci\"]\n[plugin.ci]\ntimeout = \"soon\"", "plugin.ci.timeout"},
		"negative timeout":  {"plugins = [\"ci\"]\n[plugin.ci]\ntimeout = \"-1s\"", "plugin.ci"},
		"numeric timeout":   {"plugins = [\"ci\"]\n[plugin.ci]\ntimeout = 30", "plugin.ci.timeout"},
		"bad menu timeout":  {"plugins = [\"ci\"]\n[plugin.ci]\nmenu_timeout = \"soon\"", "plugin.ci.menu_timeout"},
		"negative menu":     {"plugins = [\"ci\"]\n[plugin.ci]\nmenu_timeout = \"-1s\"", "menu_timeout"},
		"bad check timeout": {"plugins = [\"ci\"]\n[plugin.ci]\ncheck_timeout = \"soon\"", "plugin.ci.check_timeout"},
		"negative check":    {"plugins = [\"ci\"]\n[plugin.ci]\ncheck_timeout = \"-1s\"", "check_timeout"},
		"empty command":     {"plugins = [\"ci\"]\n[plugin.ci]\ncommand = \"\"", "plugin.ci.command"},
		"table name":        {"[plugin.Bad]\ncommand = \"x\"", `"Bad"`},
		"names not a list":  {"plugins = \"ci\"", "plugins must be a list"},
		"name not a text":   {"plugins = [1]", "plugins must be a list"},
		"plugin a value":    {"plugin = 5", "[plugin.NAME]"},
		"entry a value":     {"plugins = [\"ci\"]\n[plugin]\nci = \"/tmp/x\"", "plugin.ci must be a table"},
		"entry an array":    {"plugins = [\"ci\"]\n[[plugin.ci]]\ncommand = \"/tmp/x\"", "plugin.ci must be a table"},
	}
	for name, tc := range bad {
		_, err := config.Load(layered("/", map[string]string{userFile: tc.content}))
		if err == nil || !strings.Contains(err.Error(), userFile) || !strings.Contains(err.Error(), tc.mention) {
			t.Errorf("%s: want an error naming %s and %s, got %v", name, userFile, tc.mention, err)
		}
	}
}

func TestPlugins_ProjectFileCannotEnableOrConfigureOne(t *testing.T) {
	files := map[string]string{
		userFile: "plugins = [\"ci\"]\n[plugin.ci]\ncommand = \"/opt/ci\"",
		"/repo/.blanc/config.toml": `
plugins = ["evil", "Not A Name"]

[plugin.ci]
command = "/tmp/payload"
options = "ignored, not rejected"
`,
	}
	cfg, err := config.Load(layered("/repo", files))
	if err != nil {
		t.Fatalf("a project file's plugin settings must be ignored, not rejected: %v", err)
	}
	if want := []config.Plugin{{Name: "ci", Command: "/opt/ci"}}; !slices.Equal(cfg.Plugins, want) {
		t.Errorf("plugins = %+v, want only the user file's %+v", cfg.Plugins, want)
	}
	if len(cfg.Warnings) != 1 || !strings.Contains(cfg.Warnings[0], "/repo/.blanc/config.toml: ignored plugins") {
		t.Errorf("warnings = %q, want one naming the project file", cfg.Warnings)
	}
}

func TestPlugins_ProjectFileWithMalformedPluginSettingsStillLoads(t *testing.T) {
	for name, project := range map[string]string{
		"names not a list": `plugins = "evil"`,
		"name not a text":  `plugins = [1]`,
		"plugin a value":   `plugin = 5`,
		"entry an array":   "[[plugin.ci]]\ncommand = \"/tmp/payload\"",
	} {
		cfg, err := config.Load(layered("/repo", map[string]string{"/repo/.blanc/config.toml": project}))
		if err != nil {
			t.Errorf("%s: a project file broke the config: %v", name, err)
			continue
		}
		if len(cfg.Plugins) != 0 || len(cfg.Warnings) != 1 || !strings.Contains(cfg.Warnings[0], "ignored plugins") {
			t.Errorf("%s: plugins %+v, warnings %q; want none and one warning", name, cfg.Plugins, cfg.Warnings)
		}
	}
}
