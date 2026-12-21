package sqlite_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store/sqlite"
)

const feedClosedMessage = "database file removed or replaced; change feed closed"

func TestFeedClosesWhenTheDatabaseDisappears(t *testing.T) {
	cases := []struct {
		name      string
		disappear func(t *testing.T, path string)
	}{
		{"folder removed and recreated", func(t *testing.T, path string) {
			if err := os.RemoveAll(filepath.Dir(path)); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
		}},
		{"files removed and recreated by another store", func(t *testing.T, path string) {
			for _, suffix := range []string{"", "-wal", "-shm"} {
				if err := os.Remove(path + suffix); err != nil && !os.IsNotExist(err) {
					t.Fatal(err)
				}
			}
			other := openStore(t, path)
			createList(t, other, "Recreated")
		}},
		{"file replaced by rename", func(t *testing.T, path string) {
			replacement := filepath.Join(filepath.Dir(path), "replacement.db")
			other, err := sqlite.Open(context.Background(), replacement, domain.BuiltinStatuses(), discard())
			if err != nil {
				t.Fatal(err)
			}
			createList(t, other, "Replacement")
			if err := other.Close(); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(replacement, path); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "data", "s.db")
			log, logs := capturingLogger()
			st, err := sqlite.Open(context.Background(), path, domain.BuiltinStatuses(), log)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { st.Close() })
			sub, err := st.Changes().Subscribe(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			sub.Watch(domain.ChangeScope{AllLists: true})

			c.disappear(t, path)

			waitClosed(t, sub, 10*time.Second)
			assertFeedClosedLogged(t, logs.String(), path)
			if err := sub.Close(); err != nil {
				t.Errorf("Close after the feed closed itself: %v", err)
			}
		})
	}
}

func TestFeedIgnoresOtherFilesButClosesWhenTheDatabaseIsRenamedAway(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	path := filepath.Join(dir, "s.db")
	log, logs := capturingLogger()
	st, err := sqlite.Open(context.Background(), path, domain.BuiltinStatuses(), log)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	before := runtime.NumGoroutine()
	sub, err := st.Changes().Subscribe(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	sub.Watch(domain.ChangeScope{AllLists: true})

	for _, name := range []string{"other.db", "s.db-journal", "s.dbx"} {
		other := filepath.Join(dir, name)
		if err := os.WriteFile(other, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(other, other+".moved"); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(other + ".moved"); err != nil {
			t.Fatal(err)
		}
	}
	sub1 := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub1, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(sub1); err != nil {
		t.Fatal(err)
	}

	createList(t, st, "Still watched")
	select {
	case change, open := <-sub.Changes():
		if !open {
			t.Fatalf("feed closed by events for other files:\n%s", logs)
		}
		if change.Entity != domain.EntityList || change.Op != domain.OpCreated {
			t.Errorf("change = %+v, want the list creation", change)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no change delivered after events for other files")
	}
	if strings.Contains(logs.String(), feedClosedMessage) {
		t.Fatalf("events for other files were taken for the database disappearing:\n%s", logs)
	}

	if err := os.Rename(path, path+".bak"); err != nil {
		t.Fatal(err)
	}
	waitClosed(t, sub, 10*time.Second)
	assertFeedClosedLogged(t, logs.String(), path)
	deadline := time.Now().Add(5 * time.Second)
	for runtime.NumGoroutine() > before && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if n := runtime.NumGoroutine(); n > before {
		t.Errorf("%d goroutines after the feed closed itself, %d before it was opened: the watcher was not released", n, before)
	}
	if err := sub.Close(); err != nil {
		t.Errorf("Close after the feed closed itself: %v", err)
	}
}

func waitClosed(t *testing.T, sub app.Subscription, limit time.Duration) {
	t.Helper()
	timeout := time.After(limit)
	for {
		select {
		case _, open := <-sub.Changes():
			if !open {
				return
			}
		case <-timeout:
			t.Fatalf("subscription still open %s after the database file went away", limit)
		}
	}
}

func assertFeedClosedLogged(t *testing.T, logs, path string) {
	t.Helper()
	if n := strings.Count(logs, feedClosedMessage); n != 1 {
		t.Errorf("feed close logged %d times, want once:\n%s", n, logs)
	}
	for _, line := range strings.Split(logs, "\n") {
		if strings.Contains(line, feedClosedMessage) {
			if !strings.Contains(line, "level=ERROR") || !strings.Contains(line, logAttrs("path", path)) {
				t.Errorf("feed close line lacks level=ERROR or %s:\n%s", logAttrs("path", path), line)
			}
			return
		}
	}
	t.Errorf("no %q line in logs:\n%s", feedClosedMessage, logs)
}
