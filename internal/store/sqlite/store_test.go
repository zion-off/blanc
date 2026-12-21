package sqlite_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"sync"
	"testing"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store/sqlite"
	"github.com/zion-off/blanc/internal/store/sqlite/sqlitetest"
	"github.com/zion-off/blanc/internal/store/storetest"
)

func discard() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func capturingLogger() (*slog.Logger, *syncBuffer) {
	var buf syncBuffer
	return slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})), &buf
}

func TestContract(t *testing.T) {
	storetest.Run(t, func(t *testing.T, builtins []domain.Status) storetest.Harness {
		path := filepath.Join(t.TempDir(), "nested", "blanc.db")
		connect := func(t *testing.T) app.Store {
			st, err := sqlite.Open(context.Background(), path, builtins, discard())
			if err != nil {
				t.Fatalf("open %s: %v", path, err)
			}
			return st
		}
		return storetest.Harness{Connect: connect, WriteRanks: sqlitetest.Ranks(path)}
	})
}

func TestOpenIsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "blanc.db")
	for range 3 {
		st, err := sqlite.Open(context.Background(), path, domain.BuiltinStatuses(), discard())
		if err != nil {
			t.Fatal(err)
		}
		statuses, err := st.Statuses().All(context.Background())
		if err != nil || len(statuses) != 5 {
			t.Fatalf("statuses = %d, %v; want 5 built-ins after repeated opens", len(statuses), err)
		}
		st.Close()
	}
}
