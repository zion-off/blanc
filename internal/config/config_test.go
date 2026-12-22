package config_test

import (
	"errors"
	"io/fs"
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/zion-off/blanc/internal/config"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/xdg"
)

func sources(file string, environ ...string) config.Sources {
	dirs := xdg.Dirs{
		Getenv: func(k string) string {
			switch k {
			case "XDG_CONFIG_HOME":
				return "/cfg"
			case "XDG_STATE_HOME":
				return "/state"
			}
			return ""
		},
		Home: func() (string, error) { return "/home/u", nil },
	}
	return config.Sources{
		Environ: environ,
		Dirs:    dirs,
		ReadFile: func(path string) ([]byte, error) {
			if path != filepath.Join("/cfg", "blanc", "config.toml") {
				return nil, errors.New("unexpected path " + path)
			}
			if file == "" {
				return nil, fs.ErrNotExist
			}
			return []byte(file), nil
		},
	}
}

func TestLoad_Defaults(t *testing.T) {
	cfg, err := config.Load(sources(""))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Backend != "sqlite" || cfg.LogLevel != slog.LevelInfo || len(cfg.Store) != 0 {
		t.Errorf("defaults = %+v", cfg)
	}
	if want := filepath.Join("/state", "blanc", "blanc.log"); cfg.LogFile != want {
		t.Errorf("LogFile = %q, want %q", cfg.LogFile, want)
	}
}

func TestLoad_AuthorIsUndeclaredByDefaultAndFollowsFlagsOverEnv(t *testing.T) {
	cfg, err := config.Load(sources(""))
	if err != nil || !cfg.Author.IsZero() || cfg.User != domain.UserAuthor {
		t.Fatalf("default author = %q, %v", cfg.Author, err)
	}
	cfg, err = config.Load(sources("", "BLANC_AUTHOR=claude:abc"))
	if err != nil || cfg.Author.String() != "claude:abc" {
		t.Fatalf("author from the environment = %q, %v", cfg.Author, err)
	}
	cfg, err = config.Load(withOverrides(sources("", "BLANC_AUTHOR=claude:abc"), config.Overrides{Author: "mark:7"}))
	if err != nil || cfg.Author.String() != "mark:7" {
		t.Fatalf("author from a flag = %q, %v", cfg.Author, err)
	}
}

func TestLoad_RejectsAnInvalidAuthor(t *testing.T) {
	for _, bad := range []string{"two\nlines", "x\x07y"} {
		_, err := config.Load(sources("", "BLANC_AUTHOR="+bad))
		if !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("author %q: got %v, want ErrInvalid", bad, err)
		}
	}
}

func TestLoad_PrecedenceFlagsOverEnvOverFile(t *testing.T) {
	file := `
backend = "file-backend"
log_level = "error"

[store.file-backend]
path = "/from/file"
host = "filehost"
port = 5432
`
	src := sources(file, "BLANC_BACKEND=env-backend", "BLANC_LOG_LEVEL=warn", "BLANC_STORE_PATH=/from/env", "UNRELATED=1")

	cfg, err := config.Load(src)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Backend != "env-backend" || cfg.LogLevel != slog.LevelWarn || cfg.Store["path"] != "/from/env" {
		t.Errorf("env over file: %+v", cfg)
	}

	src.Overrides = config.Overrides{Backend: "file-backend", LogLevel: "debug", StoreOptions: []string{"path=/from/flag"}}
	cfg, err = config.Load(src)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Backend != "file-backend" || cfg.LogLevel != slog.LevelDebug {
		t.Errorf("flags over env: %+v", cfg)
	}
	if cfg.Store["path"] != "/from/flag" || cfg.Store["host"] != "filehost" || cfg.Store["port"] != "5432" {
		t.Errorf("store options merged wrongly: %+v", cfg.Store)
	}
}

func TestLoad_Errors(t *testing.T) {
	cases := map[string]config.Sources{
		"bad toml":       sources("backend = "),
		"bad log level":  sources("", "BLANC_LOG_LEVEL=loud"),
		"bad store opt":  withOverrides(sources(""), config.Overrides{StoreOptions: []string{"novalue"}}),
		"empty opt key":  withOverrides(sources(""), config.Overrides{StoreOptions: []string{"=x"}}),
		"unreadable cfg": {Dirs: sources("").Dirs, ReadFile: func(string) ([]byte, error) { return nil, errors.New("denied") }},
	}
	for name, src := range cases {
		if _, err := config.Load(src); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	_, err := config.Load(withOverrides(sources(""), config.Overrides{StoreOptions: []string{"novalue"}}))
	if !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("bad store option should be ErrInvalid, got %v", err)
	}
}

func withOverrides(src config.Sources, o config.Overrides) config.Sources {
	src.Overrides = o
	return src
}
