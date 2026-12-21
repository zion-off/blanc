package external_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store"
	"github.com/zion-off/blanc/internal/store/external"
	"github.com/zion-off/blanc/internal/store/sqlite"
	"github.com/zion-off/blanc/internal/store/sqlite/sqlitetest"
	"github.com/zion-off/blanc/internal/store/storetest"
	"github.com/zion-off/blanc/internal/xdg"
)

func TestContract_InProcess(t *testing.T) {
	storetest.Run(t, func(t *testing.T, builtins []domain.Status) storetest.Harness {
		path := filepath.Join(t.TempDir(), "blanc.db")
		cfg := external.Config{Options: store.Options{"path": path}, Builtins: builtins}
		connect := func(t *testing.T) app.Store {
			st, err := external.Connect(context.Background(), newPipeTransport(sqlite.Factory(xdg.System())), cfg, discard())
			if err != nil {
				t.Fatalf("connect: %v", err)
			}
			return st
		}
		return storetest.Harness{Connect: connect, WriteRanks: sqlitetest.Ranks(path)}
	})
}

func TestContract_RealBinary(t *testing.T) {
	storetest.Run(t, func(t *testing.T, builtins []domain.Status) storetest.Harness {
		path := filepath.Join(t.TempDir(), "blanc.db")
		cfg := external.Config{Options: store.Options{"path": path}, Builtins: builtins}
		connect := func(t *testing.T) app.Store {
			st, err := external.Spawn(context.Background(), backendBinary, cfg, discard())
			if err != nil {
				t.Fatalf("spawn: %v", err)
			}
			return st
		}
		return storetest.Harness{
			Connect:    connect,
			WriteRanks: sqlitetest.Ranks(path),
			Probe:      func() (storetest.Probe, error) { return external.StartProbe(backendBinary, cfg, discard()) },
		}
	})
}
