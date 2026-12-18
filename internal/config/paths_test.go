package config_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/zion-off/blanc/internal/config"
)

func TestLoad_ExpandsHomeInStorePathAndLogFile(t *testing.T) {
	file := `
log_file = "~/logs/blanc.log"

[store.sqlite]
path = "~/notes/blanc.db"
`
	cfg, err := config.Load(sources(file))
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join("/home/u", "notes", "blanc.db"); cfg.Store["path"] != want {
		t.Errorf("store path = %q, want %q", cfg.Store["path"], want)
	}
	if want := filepath.Join("/home/u", "logs", "blanc.log"); cfg.LogFile != want {
		t.Errorf("log file = %q, want %q", cfg.LogFile, want)
	}
}

func TestLoad_ExpandsHomeFromEveryLayer(t *testing.T) {
	cases := map[string]struct {
		src       config.Sources
		wantStore string
		wantLog   string
	}{
		"environment": {
			src:       sources("", "BLANC_STORE_PATH=~/env.db", "BLANC_LOG_FILE=~/env.log"),
			wantStore: filepath.Join("/home/u", "env.db"),
			wantLog:   filepath.Join("/home/u", "env.log"),
		},
		"flag": {
			src:       withOverrides(sources(""), config.Overrides{StoreOptions: []string{"path=~/flag.db"}}),
			wantStore: filepath.Join("/home/u", "flag.db"),
			wantLog:   filepath.Join("/state", "blanc", "blanc.log"),
		},
		"bare tilde": {
			src:       sources("log_file = \"~\"\n[store.sqlite]\npath = \"~\"\n"),
			wantStore: "/home/u",
			wantLog:   "/home/u",
		},
	}
	for name, tc := range cases {
		cfg, err := config.Load(tc.src)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if cfg.Store["path"] != tc.wantStore || cfg.LogFile != tc.wantLog {
			t.Errorf("%s: store path = %q, log file = %q; want %q, %q", name, cfg.Store["path"], cfg.LogFile, tc.wantStore, tc.wantLog)
		}
	}
}

func TestLoad_LeavesOtherPathsAlone(t *testing.T) {
	cases := map[string]string{
		"relative":          "rel.db",
		"relative dir":      "sub/rel.db",
		"dot relative":      "./dot.db",
		"tilde mid-path":    "/data/~/blanc.db",
		"tilde user":        "~bob/blanc.db",
		"tilde in the name": "~blanc.db",
	}
	for name, path := range cases {
		cfg, err := config.Load(sources("log_file = \"" + path + "\"\n[store.sqlite]\npath = \"" + path + "\"\n"))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if cfg.Store["path"] != path || cfg.LogFile != path {
			t.Errorf("%s: store path = %q, log file = %q; want both %q", name, cfg.Store["path"], cfg.LogFile, path)
		}
	}
}

func TestLoad_LeavesOtherStoreOptionsAlone(t *testing.T) {
	cfg, err := config.Load(sources("[store.sqlite]\ncommand = \"~/bin/store\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Store["command"] != "~/bin/store" {
		t.Errorf("command = %q, want it untouched", cfg.Store["command"])
	}
}

func TestLoad_HomePathWithoutAHomeDirectoryFails(t *testing.T) {
	noHome := func(src config.Sources) config.Sources {
		src.Dirs.Home = func() (string, error) { return "", errors.New("$HOME is not defined") }
		return src
	}
	cases := map[string]config.Sources{
		"store path": noHome(sources("[store.sqlite]\npath = \"~/notes/blanc.db\"\n")),
		"log file":   noHome(sources("log_file = \"~/logs/blanc.log\"\n")),
	}
	for name, src := range cases {
		if _, err := config.Load(src); err == nil {
			t.Errorf("%s: expected an error when the home directory is unknown", name)
		}
	}
}
