package sqlite

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

func openWithRetention(t *testing.T, keep int) *Store {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	st, err := open(context.Background(), filepath.Join(t.TempDir(), "blanc.db"), domain.BuiltinStatuses(), retention{keep: keep, log: log}, log)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func addLists(t *testing.T, st *Store, prefix string, n int) {
	t.Helper()
	for i := range n {
		l, err := domain.NewList(prefix+string(rune('a'+i%26))+string(rune('a'+i/26)), "", domain.UserAuthor, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if err := st.Lists().Create(context.Background(), &l); err != nil {
			t.Fatal(err)
		}
	}
}

func TestChangeLogStaysWithinItsRetentionWhileRunning(t *testing.T) {
	const keep = 5
	st := openWithRetention(t, keep)
	addLists(t, st, "list ", 40)
	var rows int64
	if err := st.db.QueryRow("SELECT COUNT(*) FROM changes").Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows > 2*keep {
		t.Errorf("the change log holds %d rows after 40 writes, want at most %d", rows, 2*keep)
	}
}

// The subscriber cannot keep up whatever the timing: the early changes
// outnumber its buffer, which the test does not drain until every write is
// done, and the late writes trim away every change it has not read.
func TestASubscriberBehindATrimIsAskedToResync(t *testing.T) {
	const keep = 5
	st := openWithRetention(t, keep)
	sub, err := st.Changes().Subscribe(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer sub.Close()
	sub.Watch(domain.ChangeScope{AllLists: true})

	addLists(t, st, "early ", changesBuffer+20)
	addLists(t, st, "late ", 4*keep)

	timeout := time.After(10 * time.Second)
	for {
		select {
		case c, ok := <-sub.Changes():
			if !ok {
				t.Fatal("feed closed")
			}
			if c.Op == domain.OpResync {
				return
			}
		case <-timeout:
			t.Fatal("no resync after the change log was trimmed past undelivered changes")
		}
	}
}
