package xdg_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/zion-off/blanc/internal/xdg"
)

func dirsWithHome(home string, err error) xdg.Dirs {
	return xdg.Dirs{
		Getenv: func(string) string { return "" },
		Home:   func() (string, error) { return home, err },
	}
}

func TestExpandHome(t *testing.T) {
	dirs := dirsWithHome("/home/u", nil)
	cases := map[string]string{
		"~/notes/blanc.db": filepath.Join("/home/u", "notes", "blanc.db"),
		"~":                "/home/u",
		"~/":               "/home/u",
		"/data/~/blanc.db": "/data/~/blanc.db",
		"~bob/blanc.db":    "~bob/blanc.db",
		"~blanc.db":        "~blanc.db",
		"rel.db":           "rel.db",
		"":                 "",
	}
	for path, want := range cases {
		got, err := dirs.ExpandHome(path)
		if err != nil || got != want {
			t.Errorf("ExpandHome(%q) = %q, %v; want %q", path, got, err, want)
		}
	}
}

func TestExpandHomeWithoutAHomeDirectory(t *testing.T) {
	for name, dirs := range map[string]xdg.Dirs{
		"lookup fails": dirsWithHome("", errors.New("$HOME is not defined")),
		"empty home":   dirsWithHome("", nil),
	} {
		if got, err := dirs.ExpandHome("~/blanc.db"); err == nil {
			t.Errorf("%s: ExpandHome = %q, want an error", name, got)
		}
		if got, err := dirs.ExpandHome("/abs/blanc.db"); err != nil || got != "/abs/blanc.db" {
			t.Errorf("%s: an absolute path needs no home directory, got %q, %v", name, got, err)
		}
	}
}
