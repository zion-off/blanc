package app_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

// fakeRetentionStore keeps retention settings and lists in memory and
// records each sweep it is asked for. A sweep archives the lists named in
// toArchive and deletes those named in toDelete.
type fakeRetentionStore struct {
	mu        sync.Mutex
	settings  domain.RetentionSettings
	lists     []domain.List
	sweeps    []domain.Sweep
	toArchive []int64
	toDelete  []int64
	getErr    error
	sweepErr  error
}

func (f *fakeRetentionStore) Get(context.Context) (domain.RetentionSettings, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.settings, f.getErr
}

func (f *fakeRetentionStore) Set(_ context.Context, patch domain.RetentionPatch) (domain.RetentionSettings, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.settings = patched(f.settings, patch)
	return f.settings, nil
}

// patched returns the settings with the patch applied, as a store does.
func patched(s domain.RetentionSettings, p domain.RetentionPatch) domain.RetentionSettings {
	if p.ArchiveAfterDays != nil {
		s.ArchiveAfterDays = p.ArchiveAfterDays
	}
	if p.DeleteAfterDays != nil {
		s.DeleteAfterDays = p.DeleteAfterDays
	}
	return s
}

// Sweep records the sweep, archives and deletes the lists it is set up to,
// and returns them as a store does.
func (f *fakeRetentionStore) Sweep(_ context.Context, sweep domain.Sweep) (domain.SweepResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sweeps = append(f.sweeps, sweep)
	if f.sweepErr != nil {
		return domain.SweepResult{}, f.sweepErr
	}
	var kept []domain.List
	var result domain.SweepResult
	for _, l := range f.lists {
		switch {
		case slices.Contains(f.toDelete, l.ID):
			result.Deleted = append(result.Deleted, l)
			continue
		case slices.Contains(f.toArchive, l.ID):
			before := l
			l.Archived, l.ArchivedAt, l.UpdatedAt, l.UpdatedBy = true, sweep.Now, sweep.Now, sweep.By
			if sweep.Now.After(l.ActivityAt) {
				l.ActivityAt = sweep.Now
			}
			result.Archived = append(result.Archived, domain.ArchivedList{Before: before, After: l})
		}
		kept = append(kept, l)
	}
	f.lists = kept
	return result, nil
}

func (f *fakeRetentionStore) swept() []domain.Sweep {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]domain.Sweep(nil), f.sweeps...)
}

func (c *captured) all() []domain.Event {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]domain.Event(nil), c.events...)
}

// fakeSweepLog is a SweepLog in memory that can fail to read.
type fakeSweepLog struct {
	last    time.Time
	readErr error
}

func (l *fakeSweepLog) LastSweep() (time.Time, error) { return l.last, l.readErr }

func (l *fakeSweepLog) RecordSweep(at time.Time) error {
	l.last, l.readErr = at, nil
	return nil
}

type retentionFixture struct {
	store *fakeRetentionStore
	log   *fakeSweepLog
	clock *fixedClock
	sink  *captured
	logs  *bytes.Buffer
	svc   *app.Retention
	sweep *app.Sweeper
}

func newRetentionFixture() *retentionFixture {
	f := &retentionFixture{
		store: &fakeRetentionStore{},
		log:   &fakeSweepLog{},
		clock: &fixedClock{now: sweepNow},
		sink:  &captured{},
		logs:  &bytes.Buffer{},
	}
	log := slog.New(slog.NewTextHandler(f.logs, nil))
	f.svc = app.NewRetention(f.store, app.NewRecorder(f.clock, domain.UserAuthor, f.sink), log)
	f.sweep = app.NewSweeper(f.store, f.store, f.log, app.NewRecorder(f.clock, domain.RetentionAuthor, f.sink), log)
	return f
}

func TestRetentionSweepSendsTheDefaultCutoffs(t *testing.T) {
	f := newRetentionFixture()
	if err := f.sweep.Sweep(context.Background()); err != nil {
		t.Fatal(err)
	}
	sweeps := f.store.swept()
	if len(sweeps) != 1 {
		t.Fatalf("store got %d sweeps, want 1", len(sweeps))
	}
	got := sweeps[0]
	if !got.Now.Equal(sweepNow) || got.By != domain.RetentionAuthor {
		t.Errorf("sweep stamped %v by %v, want %v by %v", got.Now, got.By, sweepNow, domain.RetentionAuthor)
	}
	if want := sweepNow.AddDate(0, 0, -7); !got.ArchiveIdleBefore.Equal(want) {
		t.Errorf("archive cut-off = %v, want %v", got.ArchiveIdleBefore, want)
	}
	if want := sweepNow.AddDate(0, 0, -30); !got.DeleteArchivedBefore.Equal(want) {
		t.Errorf("delete cut-off = %v, want %v", got.DeleteArchivedBefore, want)
	}
	if !f.log.last.Equal(sweepNow) {
		t.Errorf("sweep recorded at %v, want %v", f.log.last, sweepNow)
	}
}

func TestRetentionSweepUsesTheStoredPeriods(t *testing.T) {
	f := newRetentionFixture()
	f.store.settings = domain.RetentionSettings{ArchiveAfterDays: days(2), DeleteAfterDays: days(0)}
	if err := f.sweep.Sweep(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := f.store.swept()[0]
	if want := sweepNow.AddDate(0, 0, -2); !got.ArchiveIdleBefore.Equal(want) {
		t.Errorf("archive cut-off = %v, want %v", got.ArchiveIdleBefore, want)
	}
	if !got.DeleteArchivedBefore.IsZero() {
		t.Errorf("delete cut-off = %v, want none: 0 turns the rule off", got.DeleteArchivedBefore)
	}
}

func TestRetentionSweepWithBothRulesOffSendsNothing(t *testing.T) {
	f := newRetentionFixture()
	f.store.settings = domain.RetentionSettings{ArchiveAfterDays: days(0), DeleteAfterDays: days(0)}
	if err := f.sweep.Sweep(context.Background()); err != nil {
		t.Fatal(err)
	}
	if sweeps := f.store.swept(); len(sweeps) != 0 {
		t.Fatalf("store got %v, want no sweep with both rules off", sweeps)
	}
}

func TestRetentionSweepRunsAtMostOnceAnHour(t *testing.T) {
	ctx := context.Background()
	f := newRetentionFixture()
	for _, step := range []struct {
		after time.Duration
		want  int
	}{{0, 1}, {59 * time.Minute, 1}, {time.Minute, 2}, {30 * time.Minute, 2}} {
		f.clock.now = f.clock.now.Add(step.after)
		if err := f.sweep.Sweep(ctx); err != nil {
			t.Fatal(err)
		}
		if got := len(f.store.swept()); got != step.want {
			t.Fatalf("at %v: %d sweeps, want %d", f.clock.now, got, step.want)
		}
	}
}

// heldSweeps holds each store sweep until the test lets go.
type heldSweeps struct {
	*fakeRetentionStore
	started chan struct{}
	release chan struct{}
}

func (h heldSweeps) Sweep(ctx context.Context, sweep domain.Sweep) (domain.SweepResult, error) {
	h.started <- struct{}{}
	<-h.release
	return h.fakeRetentionStore.Sweep(ctx, sweep)
}

func TestRetentionSweepRunsOnceWhenTwoStartTogether(t *testing.T) {
	f := newRetentionFixture()
	held := heldSweeps{fakeRetentionStore: f.store, started: make(chan struct{}, 2), release: make(chan struct{})}
	sweeper := app.NewSweeper(held, held, f.log, app.NewRecorder(f.clock, domain.RetentionAuthor, f.sink), slog.New(slog.NewTextHandler(io.Discard, nil)))

	var wg sync.WaitGroup
	sweep := func() {
		defer wg.Done()
		if err := sweeper.Sweep(context.Background()); err != nil {
			t.Error(err)
		}
	}
	wg.Add(2)
	go sweep()
	<-held.started
	go sweep()
	time.Sleep(20 * time.Millisecond) // time for the second sweep to get past the gate if nothing holds it
	close(held.release)
	wg.Wait()
	if got := len(f.store.swept()); got != 1 {
		t.Fatalf("two sweeps started together sent %d store sweeps, want 1", got)
	}
}

func TestRetentionSweepIsRecordedOnlyWhenItSucceeds(t *testing.T) {
	ctx := context.Background()
	f := newRetentionFixture()
	f.store.sweepErr = errors.New("store unreachable")
	if err := f.sweep.Sweep(ctx); err == nil {
		t.Fatal("a failed sweep reported success")
	}
	if !f.log.last.IsZero() {
		t.Fatalf("a failed sweep was recorded at %v", f.log.last)
	}
	f.store.sweepErr = nil
	f.clock.now = f.clock.now.Add(time.Minute)
	if err := f.sweep.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	if got := len(f.store.swept()); got != 2 {
		t.Fatalf("%d sweeps, want 2: a failed sweep does not hold the next one back", got)
	}
}

func TestRetentionSweepLogsAStoreWithoutRetentionOnceAsAWarning(t *testing.T) {
	f := newRetentionFixture()
	f.store.getErr = errors.New("the backend does not implement a method blanc needs (retention.get)")
	if err := f.sweep.Sweep(context.Background()); err == nil {
		t.Fatal("a sweep that could not read the settings reported success")
	}
	lines := strings.Split(strings.TrimSpace(f.logs.String()), "\n")
	if len(lines) != 1 || !strings.Contains(lines[0], "level=WARN") || !strings.Contains(lines[0], "retention.get") {
		t.Fatalf("logs = %q, want the failure once, as a warning", lines)
	}
}

func TestRetentionSweepIsNotHeldBackByAnUnreadableOrFutureLog(t *testing.T) {
	for name, log := range map[string]fakeSweepLog{
		"unreadable": {readErr: errors.New("corrupt")},
		"future":     {last: sweepNow.Add(24 * time.Hour)},
	} {
		f := newRetentionFixture()
		*f.log = log
		if err := f.sweep.Sweep(context.Background()); err != nil {
			t.Fatal(err)
		}
		if got := len(f.store.swept()); got != 1 {
			t.Errorf("%s log: %d sweeps, want 1", name, got)
		}
		if !f.log.last.Equal(sweepNow) {
			t.Errorf("%s log: recorded %v, want %v", name, f.log.last, sweepNow)
		}
	}
}

func TestRetentionSweepPublishesWhatItArchivedAndDeleted(t *testing.T) {
	f := newRetentionFixture()
	old := sweepNow.AddDate(0, -3, 0)
	f.store.lists = []domain.List{
		{ID: 1, Name: "Idle", ActivityAt: old, UpdatedAt: old},
		{ID: 2, Name: "Long archived", Archived: true, ArchivedAt: old, UpdatedAt: old},
		{ID: 3, Name: "Busy", ActivityAt: sweepNow, UpdatedAt: sweepNow},
	}
	f.store.toArchive, f.store.toDelete = []int64{1}, []int64{2}
	if err := f.sweep.Sweep(context.Background()); err != nil {
		t.Fatal(err)
	}
	events := f.sink.all()
	if len(events) != 2 {
		t.Fatalf("events = %v, want list.deleted and list.archived", events)
	}
	deleted, archived := events[0], events[1]
	if deleted.Name != domain.EventListDeleted || deleted.List.Name != "Long archived" {
		t.Errorf("first event = %s of %v, want list.deleted of the archived list", deleted.Name, deleted.List)
	}
	if archived.Name != domain.EventListArchived || archived.List.Name != "Idle" || !archived.List.Archived {
		t.Errorf("second event = %s of %+v, want list.archived of the idle list as stored", archived.Name, archived.List)
	}
	if archived.PreviousList == nil || archived.PreviousList.Archived {
		t.Errorf("list.archived previous list = %+v, want the list before the sweep", archived.PreviousList)
	}
	if logs := f.logs.String(); !strings.Contains(logs, "archived=[1] deleted=[2]") {
		t.Errorf("logs = %q, want the ids of the lists archived and deleted", logs)
	}
}

// TestRetentionSweepCostsTheSettingsAndTheSweep checks that a sweep that
// archives and deletes lists sends the store two requests, and publishes
// its events from the sweep's own result: the deleted list as it was, the
// archived one as it was and as stored.
func TestRetentionSweepCostsTheSettingsAndTheSweep(t *testing.T) {
	ctx := context.Background()
	st := countRequests(openSQLite(t))
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	long := sweepNow.AddDate(0, -3, 0)
	earlier := app.NewServices(st, &fixedClock{now: long}, log)
	idle, err := earlier.Lists.Create(ctx, "Idle", "")
	if err != nil {
		t.Fatal(err)
	}
	old, err := earlier.Lists.Create(ctx, "Old", "")
	if err != nil {
		t.Fatal(err)
	}
	if old, err = earlier.Lists.SetArchived(ctx, old, true); err != nil {
		t.Fatal(err)
	}
	sink := &captured{}
	sweeper := app.NewServices(st, &fixedClock{now: sweepNow}, log, app.WithEventSink(sink)).Sweeper
	st.take()

	if err := sweeper.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	requests(t, st, map[string]int{"retention.get": 1, "lists.sweep": 1})
	stored, err := st.Lists().Get(ctx, idle.ID)
	if err != nil {
		t.Fatal(err)
	}
	events := sink.all()
	if len(events) != 2 {
		t.Fatalf("events = %+v, want list.deleted and list.archived", events)
	}
	if deleted := events[0]; deleted.Name != domain.EventListDeleted || !reflect.DeepEqual(*deleted.List, old) {
		t.Errorf("first event = %s of %+v, want list.deleted of the list as it was: %+v", deleted.Name, deleted.List, old)
	}
	archived := events[1]
	if archived.Name != domain.EventListArchived || !reflect.DeepEqual(*archived.List, stored) || !reflect.DeepEqual(*archived.PreviousList, idle) {
		t.Errorf("second event = %s of %+v after %+v, want list.archived of %+v after %+v", archived.Name, archived.List, archived.PreviousList, stored, idle)
	}
}

func TestRetentionKeepSweepsAtOnceAndStopsWithItsContext(t *testing.T) {
	f := newRetentionFixture()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		f.sweep.Keep(ctx)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for len(f.store.swept()) == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Keep did not return after its context ended")
	}
	if got := len(f.store.swept()); got != 1 {
		t.Fatalf("%d sweeps, want 1", got)
	}
}

func TestRetentionPolicyAndSetPolicy(t *testing.T) {
	ctx := context.Background()
	f := newRetentionFixture()
	policy, err := f.svc.SetPolicy(ctx, domain.RetentionPatch{DeleteAfterDays: days(0)})
	if err != nil {
		t.Fatal(err)
	}
	want := app.RetentionPolicy{
		ArchiveAfter: app.RetentionPeriod{Days: 7, Default: true},
		DeleteAfter:  app.RetentionPeriod{Days: 0},
	}
	if policy != want {
		t.Fatalf("SetPolicy = %+v, want %+v", policy, want)
	}
	if read, err := f.svc.Policy(ctx); err != nil || read != want {
		t.Fatalf("Policy = %+v, %v; want %+v", read, err, want)
	}
}
