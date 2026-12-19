package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zion-off/blanc/internal/testsupport"
)

func TestConfigShowListsPluginsWithoutOpeningTheStore(t *testing.T) {
	testsupport.RequirePOSIX(t)
	h := newHarness(t)
	program := filepath.Join(h.home, "bin", "ci-plugin")
	h.writeFile(program, "#!/bin/sh\n[ \"$1\" = describe ] && echo '{\"version\":\"0.3.1\",\"subscribe\":[\"list.updated\",\"item.created\"],\"check\":[\"item.updated\"]}'\n")
	if err := os.Chmod(program, 0o755); err != nil {
		t.Fatal(err)
	}
	h.userConfig("plugins = [\"ci\", \"gone\"]\n\n[plugin.ci]\ncommand = \"" + program + "\"\ntimeout = \"5s\"\nmenu_timeout = \"2s\"\ncheck_timeout = \"3s\"\n\n[plugin.gone]\ncommand = \"blanc-plugin-surely-not-installed\"\n")

	out := h.must("config", "show")
	for _, want := range []string{
		"plugins\tci, gone\n",
		"plugin_ci\t" + program + "; version 0.3.1; protocol 1; timeout 5s; menu timeout 2s; check timeout 3s; subscribes list.updated, item.created; checks item.updated\n",
		"plugin_gone\ttimeout 30s; menu timeout 5s; check timeout 5s; problem: exec: \"blanc-plugin-surely-not-installed\": executable file not found in $PATH\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("config show lacks %q:\n%s", want, out)
		}
	}

	h.must("config", "show", "--json")
	var cfg struct {
		Plugins []struct {
			Name            string   `json:"name"`
			Path            string   `json:"path"`
			Timeout         string   `json:"timeout"`
			MenuTimeout     string   `json:"menu_timeout"`
			CheckTimeout    string   `json:"check_timeout"`
			Version         string   `json:"version"`
			ProtocolVersion int      `json:"protocol_version"`
			Subscribe       []string `json:"subscribe"`
			Check           []string `json:"check"`
			Problem         string   `json:"problem"`
		} `json:"plugins"`
	}
	if err := json.Unmarshal([]byte(h.Out.String()), &cfg); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Plugins) != 2 {
		t.Fatalf("plugins = %+v", cfg.Plugins)
	}
	ci, gone := cfg.Plugins[0], cfg.Plugins[1]
	if ci.Name != "ci" || ci.Path != program || ci.Timeout != "5s" || ci.MenuTimeout != "2s" || ci.CheckTimeout != "3s" || ci.Version != "0.3.1" || ci.ProtocolVersion != 1 || len(ci.Subscribe) != 2 || len(ci.Check) != 1 || ci.Problem != "" {
		t.Errorf("ci = %+v", ci)
	}
	if gone.Name != "gone" || gone.Path != "" || gone.MenuTimeout != "5s" || gone.CheckTimeout != "5s" || gone.Subscribe == nil || gone.Check == nil || !strings.Contains(gone.Problem, "not found") {
		t.Errorf("gone = %+v", gone)
	}
	if _, err := os.Stat(h.dbPath); !os.IsNotExist(err) {
		t.Errorf("config show opened the store: %v", err)
	}
}

func TestConfigShowWithoutPlugins(t *testing.T) {
	h := newHarness(t)
	if out := h.must("config", "show"); !strings.Contains(out, "plugins\tnone\n") {
		t.Errorf("config show = %s", out)
	}
	h.must("config", "show", "--json")
	if !strings.Contains(h.Out.String(), `"plugins":[]`) {
		t.Errorf("config show --json = %s", h.Out)
	}
}
