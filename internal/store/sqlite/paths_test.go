package sqlite_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store"
	"github.com/zion-off/blanc/internal/store/sqlite"
	"github.com/zion-off/blanc/internal/xdg"
)

func requireUsable(t *testing.T, st app.Store) {
	t.Helper()
	t.Cleanup(func() { st.Close() })
	statuses, err := st.Statuses().All(context.Background())
	if err != nil || len(statuses) != 5 {
		t.Fatalf("statuses = %d, %v; want 5 built-ins", len(statuses), err)
	}
}

func requireFile(t *testing.T, path string) {
	t.Helper()
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("database file %s: %v", path, err)
	}
}

func requireEmptyDir(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		t.Errorf("%s contains %q after a failed open", dir, e.Name())
	}
}

func TestOpenRelativePathCreatesTheDatabaseInTheWorkingDirectory(t *testing.T) {
	for _, rel := range []string{"rel.db", filepath.Join("sub", "rel.db"), "./dot.db"} {
		t.Run(rel, func(t *testing.T) {
			cwd := t.TempDir()
			t.Chdir(cwd)
			st, err := sqlite.Open(context.Background(), rel, domain.BuiltinStatuses(), discard())
			if err != nil {
				t.Fatalf("open %s: %v", rel, err)
			}
			requireUsable(t, st)
			requireFile(t, filepath.Join(cwd, rel))
		})
	}
}

func TestFactoryExpandsHomeInThePathOption(t *testing.T) {
	home := t.TempDir()
	cwd := t.TempDir()
	t.Setenv("HOME", home)
	t.Chdir(cwd)

	st, err := sqlite.Factory(xdg.System())(context.Background(), store.Spec{Options: store.Options{sqlite.OptionPath: "~/notes/blanc.db"}, Builtins: domain.BuiltinStatuses()}, discard())
	if err != nil {
		t.Fatal(err)
	}
	requireUsable(t, st)
	requireFile(t, filepath.Join(home, "notes", "blanc.db"))
	requireEmptyDir(t, cwd)
}

func TestFailedOpenLeavesNoDirectoriesBehind(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()

	t.Run("relative path", func(t *testing.T) {
		cwd := t.TempDir()
		t.Chdir(cwd)
		if _, err := sqlite.Open(cancelled, filepath.Join("sub", "deeper", "blanc.db"), domain.BuiltinStatuses(), discard()); err == nil {
			t.Fatal("expected an error from a cancelled context")
		}
		requireEmptyDir(t, cwd)
	})
	t.Run("absolute path", func(t *testing.T) {
		root := t.TempDir()
		if _, err := sqlite.Open(cancelled, filepath.Join(root, "sub", "deeper", "blanc.db"), domain.BuiltinStatuses(), discard()); err == nil {
			t.Fatal("expected an error from a cancelled context")
		}
		requireEmptyDir(t, root)
	})
	t.Run("home path without a home directory", func(t *testing.T) {
		cwd := t.TempDir()
		t.Chdir(cwd)
		dirs := xdg.Dirs{
			Getenv: func(string) string { return "" },
			Home:   func() (string, error) { return "", errors.New("$HOME is not defined") },
		}
		if _, err := sqlite.Factory(dirs)(context.Background(), store.Spec{Options: store.Options{sqlite.OptionPath: "~/notes/blanc.db"}, Builtins: domain.BuiltinStatuses()}, discard()); err == nil {
			t.Fatal("expected an error without a home directory")
		}
		requireEmptyDir(t, cwd)
	})
}

func TestFailedOpenKeepsDirectoriesThatAlreadyExisted(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	existing := filepath.Join(t.TempDir(), "existing")
	if err := os.Mkdir(existing, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlite.Open(cancelled, filepath.Join(existing, "blanc.db"), domain.BuiltinStatuses(), discard()); err == nil {
		t.Fatal("expected an error from a cancelled context")
	}
	if _, err := os.Stat(existing); err != nil {
		t.Errorf("a directory that existed before the open was removed: %v", err)
	}
}

func TestOpenAbsolutePathWithURISpecialCharacters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a b#c?d%e&f=g", "blanc.db")
	st, err := sqlite.Open(context.Background(), path, domain.BuiltinStatuses(), discard())
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	requireUsable(t, st)
	requireFile(t, path)
}

func TestFailedOpenKeepsADanglingSymlinkDataDirectory(t *testing.T) {
	for _, tc := range []struct {
		name string
		link string
		db   string
	}{
		{"at the data directory", filepath.Join("data"), filepath.Join("data", "blanc.db")},
		{"above the data directory", filepath.Join("share"), filepath.Join("share", "blanc", "blanc.db")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			link := filepath.Join(root, tc.link)
			if err := os.Symlink(filepath.Join(root, "mnt", "usb", "blanc"), link); err != nil {
				t.Fatal(err)
			}
			db := filepath.Join(root, tc.db)
			if _, err := sqlite.Open(context.Background(), db, domain.BuiltinStatuses(), discard()); err == nil {
				t.Fatalf("open %s: want a failure", db)
			}
			info, err := os.Lstat(link)
			if err != nil {
				t.Fatalf("the dangling symlink %s was removed by a failed open: %v", link, err)
			}
			if info.Mode()&os.ModeSymlink == 0 {
				t.Fatalf("%s is no longer a symlink after a failed open", link)
			}
		})
	}
}
