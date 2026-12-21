//go:build unix

package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store/sqlite"
)

type pastClock struct{ at time.Time }

func (c pastClock) Now() time.Time { return c.at }

// seedList creates a list in the sandbox's database as if at the time at.
func (s *sandbox) seedList(name string, at time.Time) {
	s.t.Helper()
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := os.MkdirAll(filepath.Dir(s.db), 0o755); err != nil {
		s.t.Fatal(err)
	}
	st, err := sqlite.Open(ctx, s.db, domain.BuiltinStatuses(), log)
	if err != nil {
		s.t.Fatal(err)
	}
	defer st.Close()
	if _, err := app.NewServices(st, pastClock{at: at}, log).Lists.Create(ctx, name, ""); err != nil {
		s.t.Fatal(err)
	}
}

func TestAnOrdinaryCommandArchivesAStaleList(t *testing.T) {
	s := newSandbox(t)
	s.seedList("Old", time.Now().UTC().AddDate(0, 0, -8))
	s.seedList("Fresh", time.Now().UTC().Add(-time.Hour))

	s.must("", "status", "ls")
	// The sweep is recorded, so the next command does not sweep again: what
	// it shows is what the first one did.
	entries, err := os.ReadDir(filepath.Join(s.home, "state", "blanc", "sweeps"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("sweep log = %v, %v; want one file for the store", entries, err)
	}

	var lists []struct {
		Name       string  `json:"name"`
		Archived   bool    `json:"archived"`
		ArchivedAt *string `json:"archived_at"`
	}
	if err := json.Unmarshal([]byte(s.must("", "list", "ls", "--all", "--json")), &lists); err != nil {
		t.Fatal(err)
	}
	archived := map[string]bool{}
	for _, l := range lists {
		archived[l.Name] = l.Archived && l.ArchivedAt != nil
	}
	if !archived["Old"] || archived["Fresh"] || len(lists) != 2 {
		t.Fatalf("lists after one command = %+v, want only Old archived", lists)
	}
}
