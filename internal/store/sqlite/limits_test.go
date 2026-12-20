package sqlite

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/zion-off/blanc/internal/domain"
)

func openForTest(t *testing.T) *Store {
	t.Helper()
	st, err := Open(context.Background(), filepath.Join(t.TempDir(), "blanc.db"), domain.BuiltinStatuses(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

// lowerLengthLimit keeps the store on one connection whose limit on the
// length of a value is n bytes.
func lowerLengthLimit(t *testing.T, st *Store, n int) {
	t.Helper()
	st.db.SetMaxOpenConns(1)
	conn, err := st.db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := sqlite.Limit(conn, sqlite3.SQLITE_LIMIT_LENGTH, n); err != nil {
		t.Fatal(err)
	}
}

func TestARequestBeyondSQLiteLimitsIsInvalidAndNamesTheLimit(t *testing.T) {
	ctx := context.Background()
	st := openForTest(t)
	const limit = 1000
	lowerLengthLimit(t, st, limit)
	ids := make([]int64, 500)
	for i := range ids {
		ids[i] = int64(i + 1)
	}
	for name, read := range map[string]func() error{
		"items.get": func() error {
			_, err := st.Items().Get(ctx, ids)
			return err
		},
		"items.by_lists": func() error {
			_, err := st.Items().ByLists(ctx, domain.ListsOf(ids...), domain.ItemFilter{})
			return err
		},
	} {
		err := read()
		if !errors.Is(err, domain.ErrInvalid) || !strings.Contains(err.Error(), "1000 bytes") {
			t.Errorf("%s with 500 ids = %v, want invalid naming the limit of %d bytes", name, err, limit)
		}
	}
}
