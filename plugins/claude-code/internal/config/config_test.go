package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zion-off/blanc/plugins/claude-code/internal/config"
)

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestLoadFile_WithoutAFileUsesTheDefaults(t *testing.T) {
	cfg, err := config.LoadFile(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Terminal.Use != "tmux" || cfg.Terminal.Fallback != "background" || cfg.Session.ClaudeCommand != "claude" || cfg.Message.FromName != "blanc" {
		t.Errorf("defaults = %+v", cfg)
	}
}

func TestLoadFile_ASetKeyOverridesOnlyItself(t *testing.T) {
	cfg, err := config.LoadFile(writeConfig(t, "[terminal]\nuse = \"ghostty\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Terminal.Use != "ghostty" || cfg.Terminal.Fallback != "background" {
		t.Errorf("terminal = %+v", cfg.Terminal)
	}
}

func TestLoadFile_AnInvalidFileNamesItself(t *testing.T) {
	dir := writeConfig(t, "[terminal\n")
	_, err := config.LoadFile(dir)
	if err == nil || !strings.Contains(err.Error(), filepath.Join(dir, "config.toml")) {
		t.Errorf("error = %v", err)
	}
}

func TestUnknown_ReportsKeysNobodyDecoded(t *testing.T) {
	cfg, err := config.LoadFile(writeConfig(t, "[terminal]\nuse = \"tmux\"\nuze = \"x\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.Unknown(); err == nil || !strings.Contains(err.Error(), "terminal.uze") {
		t.Errorf("error = %v", err)
	}
}

func TestSection_DecodesATerminalTableAndMarksItsKeysKnown(t *testing.T) {
	cfg, err := config.LoadFile(writeConfig(t, "[terminals.tmux]\nsession = \"work\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	var tmux struct {
		Session string `toml:"session"`
	}
	if err := cfg.Section("tmux").Decode(&tmux); err != nil {
		t.Fatal(err)
	}
	if tmux.Session != "work" {
		t.Errorf("session = %q", tmux.Session)
	}
	if err := cfg.Unknown(); err != nil {
		t.Errorf("unknown = %v", err)
	}
}

func TestSection_AMissingTableDecodesToNothing(t *testing.T) {
	cfg, err := config.LoadFile(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var tmux struct{ Session string }
	if err := cfg.Section("tmux").Decode(&tmux); err != nil || tmux.Session != "" {
		t.Errorf("decode = %v, %+v", err, tmux)
	}
}

func TestSection_AWrongTypeNamesTheTable(t *testing.T) {
	cfg, err := config.LoadFile(writeConfig(t, "[terminals.tmux]\nsession = 3\n"))
	if err != nil {
		t.Fatal(err)
	}
	var tmux struct {
		Session string `toml:"session"`
	}
	if err := cfg.Section("tmux").Decode(&tmux); err == nil || !strings.Contains(err.Error(), "terminals.tmux") {
		t.Errorf("error = %v", err)
	}
}

func TestUnknown_ATerminalTableNobodyDecodesIsReported(t *testing.T) {
	cfg, err := config.LoadFile(writeConfig(t, "[terminals.ghostty]\ncommand = \"x\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.Unknown(); err == nil || !strings.Contains(err.Error(), "terminals.ghostty") {
		t.Errorf("error = %v", err)
	}
}

func TestPluginDir_FollowsTheXDGRule(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"xdg", map[string]string{"XDG_CONFIG_HOME": "/x"}, "/x/blanc/plugins/claude-code"},
		{"home", map[string]string{}, "/h/.config/blanc/plugins/claude-code"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := config.Environment{
				Getenv: func(k string) string { return tt.env[k] },
				Home:   func() (string, error) { return "/h", nil },
			}
			got, err := env.PluginDir()
			if err != nil || got != tt.want {
				t.Errorf("PluginDir() = %q, %v", got, err)
			}
		})
	}
}

func TestUnknown_ADirKeyIsNotTheTemplatesLocation(t *testing.T) {
	dir := writeConfig(t, "dir = \"/elsewhere\"\n")
	cfg, err := config.LoadFile(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Dir != dir {
		t.Errorf("dir = %q", cfg.Dir)
	}
	if err := cfg.Unknown(); err == nil || !strings.Contains(err.Error(), "dir") {
		t.Errorf("error = %v", err)
	}
}
