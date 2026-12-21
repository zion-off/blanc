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
func (s *sandbox) seedList(name string, at time.Time) domain.List {
	s.t.Helper()
	var list domain.List
	s.withServices(at, func(ctx context.Context, svc *app.Services) (err error) {
		list, err = svc.Lists.Create(ctx, name, "")
		return err
	})
	return list
}

// seedArchivedList creates a list as if at the time created and archives
// it as if at the time archived.
func (s *sandbox) seedArchivedList(name string, created, archived time.Time) {
	s.t.Helper()
	list := s.seedList(name, created)
	s.withServices(archived, func(ctx context.Context, svc *app.Services) error {
		_, err := svc.Lists.SetArchived(ctx, list, true)
		return err
	})
}

// withServices runs use against the sandbox's database with a clock that
// reads at.
func (s *sandbox) withServices(at time.Time, use func(context.Context, *app.Services) error) {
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
	if err := use(ctx, app.NewServices(st, pastClock{at: at}, log)); err != nil {
		s.t.Fatal(err)
	}
}

type listState struct {
	Name        string `json:"name"`
	Archived    bool   `json:"archived"`
	AutoArchive bool   `json:"auto_archive"`
}

// lists returns every list in the sandbox's store by name, read without
// going through blanc, so reading sweeps nothing.
func (s *sandbox) lists() map[string]listState {
	s.t.Helper()
	byName := map[string]listState{}
	s.withServices(time.Now().UTC(), func(ctx context.Context, svc *app.Services) error {
		all, err := svc.Lists.All(ctx)
		for _, l := range all {
			byName[l.Name] = listState{Name: l.Name, Archived: l.Archived, AutoArchive: l.AutoArchive}
		}
		return err
	})
	return byName
}

// trials is how often a test of a race between a command and the retention
// sweep repeats, each time in a fresh sandbox, so that a race lost now and
// then still fails it.
const trials = 5

func TestRetentionSetNeverSweepsWithTheRuleItTurnsOff(t *testing.T) {
	for range trials {
		s := newSandbox(t)
		now := time.Now().UTC()
		s.seedArchivedList("Old", now.AddDate(0, 0, -50), now.AddDate(0, 0, -40))

		s.must("", "retention", "set", "--delete-after", "0")
		if _, ok := s.lists()["Old"]; !ok {
			t.Fatal("retention set --delete-after 0 deleted the list it should keep")
		}
	}
}

func TestListUnarchiveKeepsAListPastTheDeleteCutOff(t *testing.T) {
	for range trials {
		s := newSandbox(t)
		now := time.Now().UTC()
		s.seedArchivedList("Old", now.AddDate(0, 0, -50), now.AddDate(0, 0, -40))

		s.must("", "list", "unarchive", "Old")
		if old, ok := s.lists()["Old"]; !ok || old.Archived {
			t.Fatalf("after list unarchive, Old = %+v (present %v), want it unarchived", old, ok)
		}
	}
}

func TestListEditKeepsAnIdleListItExemptsFromArchiving(t *testing.T) {
	for range trials {
		s := newSandbox(t)
		s.seedList("Idle", time.Now().UTC().AddDate(0, 0, -10))

		s.must("", "list", "edit", "Idle", "--auto-archive", "off")
		if idle := s.lists()["Idle"]; idle.Archived || idle.AutoArchive {
			t.Fatalf("after list edit --auto-archive off, Idle = %+v, want it unarchived and exempt", idle)
		}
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
