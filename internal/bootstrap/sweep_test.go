package bootstrap_test

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/bootstrap"
	"github.com/zion-off/blanc/internal/config"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/hooks"
	"github.com/zion-off/blanc/internal/store"
	"github.com/zion-off/blanc/internal/store/sqlite"
	"github.com/zion-off/blanc/internal/xdg"
)

// sweepProbe stands in for a store's retention: it counts sweeps and lets
// a test hold one until it lets go or the sweep is cancelled.
type sweepProbe struct {
	mu      sync.Mutex
	sweeps  int
	started chan struct{}
	release chan struct{}
}

func newSweepProbe() *sweepProbe {
	return &sweepProbe{started: make(chan struct{}, 16), release: make(chan struct{})}
}

func (p *sweepProbe) Get(context.Context) (domain.RetentionSettings, error) {
	return domain.RetentionSettings{}, nil
}

func (p *sweepProbe) Set(context.Context, domain.RetentionPatch) (domain.RetentionSettings, error) {
	return domain.RetentionSettings{}, nil
}

func (p *sweepProbe) Sweep(ctx context.Context, _ domain.Sweep) (domain.SweepResult, error) {
	p.started <- struct{}{}
	select {
	case <-p.release:
	case <-ctx.Done():
		return domain.SweepResult{}, ctx.Err()
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sweeps++
	return domain.SweepResult{}, nil
}

func (p *sweepProbe) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.sweeps
}

type probedStore struct {
	app.Store
	probe *sweepProbe
}

func (s probedStore) Retention() app.RetentionRepository { return s.probe }

func probedOpener(probe *sweepProbe, stateDir string) bootstrap.Opener {
	registry := store.NewRegistry()
	registry.Register("probed", func(ctx context.Context, spec store.Spec, log *slog.Logger) (app.Store, error) {
		st, err := sqlite.Factory(xdg.System())(ctx, spec, log)
		if err != nil {
			return nil, err
		}
		return probedStore{Store: st, probe: probe}, nil
	})
	return bootstrap.Opener{Registry: registry, Clock: app.SystemClock{}, StateDir: stateDir}
}

func openProbed(t *testing.T, opener bootstrap.Opener, db string) *bootstrap.Session {
	t.Helper()
	session, err := opener.Open(context.Background(), config.Config{Backend: "probed", Store: map[string]string{"path": db}}, discard)
	if err != nil {
		t.Fatal(err)
	}
	session.StartSweep(context.Background())
	return session
}

func TestSession_SweepsAStoreAtMostOnceAnHourPerMachine(t *testing.T) {
	probe := newSweepProbe()
	close(probe.release)
	opener := probedOpener(probe, t.TempDir())
	dir := t.TempDir()
	db := filepath.Join(dir, "blanc.db")

	for range 2 {
		if err := openProbed(t, opener, db).Close(); err != nil {
			t.Fatal(err)
		}
	}
	if got := probe.count(); got != 1 {
		t.Fatalf("two sessions on one store swept %d times, want 1", got)
	}
	if err := openProbed(t, opener, filepath.Join(dir, "other.db")).Close(); err != nil {
		t.Fatal(err)
	}
	if got := probe.count(); got != 2 {
		t.Fatalf("a session on another store did not sweep it: %d sweeps, want 2", got)
	}
}

func TestSession_CloseWaitsForTheSweepItStarted(t *testing.T) {
	probe := newSweepProbe()
	stateDir := t.TempDir()
	session := openProbed(t, probedOpener(probe, stateDir), filepath.Join(t.TempDir(), "blanc.db"))
	<-probe.started
	go func() {
		time.Sleep(50 * time.Millisecond)
		close(probe.release)
	}()
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	if got := probe.count(); got != 1 {
		t.Fatalf("Close returned before the sweep finished: %d sweeps", got)
	}
	if entries, _ := os.ReadDir(filepath.Join(stateDir, "sweeps")); len(entries) != 1 {
		t.Fatalf("sweep log has %d files, want 1 after a successful sweep", len(entries))
	}
}

func TestSession_CloseGivesUpOnASlowSweepWithoutRecordingIt(t *testing.T) {
	probe := newSweepProbe()
	stateDir := t.TempDir()
	session := openProbed(t, probedOpener(probe, stateDir), filepath.Join(t.TempDir(), "blanc.db"))
	<-probe.started
	start := time.Now()
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	if waited := time.Since(start); waited > 5*time.Second {
		t.Fatalf("Close waited %v for a sweep that never ends", waited)
	}
	if entries, _ := os.ReadDir(filepath.Join(stateDir, "sweeps")); len(entries) != 0 {
		t.Fatalf("a cancelled sweep was recorded: %v", entries)
	}
}

func TestSession_InsideAHookLeavesTheSweepToTheProcessThatRanTheHook(t *testing.T) {
	probe := newSweepProbe()
	close(probe.release)
	opener := probedOpener(probe, t.TempDir())
	opener.Getenv = func(key string) string {
		if key == hooks.EnvInHook {
			return "1"
		}
		return ""
	}
	if err := openProbed(t, opener, filepath.Join(t.TempDir(), "blanc.db")).Close(); err != nil {
		t.Fatal(err)
	}
	if got := probe.count(); got != 0 {
		t.Fatalf("a session inside a hook swept %d times, want 0", got)
	}
}
