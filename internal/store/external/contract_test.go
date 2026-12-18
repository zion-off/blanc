package external_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/store"
	"github.com/zion-off/blanc/internal/store/external"
	"github.com/zion-off/blanc/internal/store/sqlite"
	"github.com/zion-off/blanc/internal/store/storetest"
	"github.com/zion-off/blanc/internal/xdg"
)

func TestContract_InProcess(t *testing.T) {
	storetest.Run(t, func(t *testing.T) storetest.Connect {
		path := filepath.Join(t.TempDir(), "blanc.db")
		return func(t *testing.T) app.Store {
			tr := newPipeTransport(sqlite.Factory(xdg.System()))
			st, err := external.Connect(context.Background(), tr, external.Config{Options: store.Options{"path": path}}, discard())
			if err != nil {
				t.Fatalf("connect: %v", err)
			}
			return st
		}
	})
}

func TestContract_RealBinary(t *testing.T) {
	storetest.Run(t, func(t *testing.T) storetest.Connect {
		path := filepath.Join(t.TempDir(), "blanc.db")
		return func(t *testing.T) app.Store {
			st, err := external.Spawn(context.Background(), backendBinary, external.Config{Options: store.Options{"path": path}}, discard())
			if err != nil {
				t.Fatalf("spawn: %v", err)
			}
			return st
		}
	})
}
