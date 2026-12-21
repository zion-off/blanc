package app

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

// ListCatalog reads every list, archived ones included.
type ListCatalog interface {
	All(ctx context.Context) ([]domain.List, error)
}

// Sweeper applies the retention policy to the store: it asks the store to
// archive the lists idle for longer than the policy allows and to delete
// the lists archived for longer, unless a process on this machine swept
// the store within SweepInterval. Processes that check at the same moment
// may each sweep, which is harmless: a list is archived or deleted once.
type Sweeper struct {
	settings RetentionSettingsRepository
	store    ListSweeper
	lists    ListCatalog
	gate     sweepGate
	rec      Recorder
	log      *slog.Logger

	// sweeping lets one sweep of this process run at a time, so a sweep
	// that waits behind another sees the time the other recorded.
	sweeping sync.Mutex
}

func NewSweeper(settings RetentionSettingsRepository, store ListSweeper, lists ListCatalog, sweeps SweepLog, rec Recorder, log *slog.Logger) *Sweeper {
	return &Sweeper{
		settings: settings, store: store, lists: lists, gate: sweepGate{log: sweeps, interval: SweepInterval}, rec: rec,
		log: componentLogger(log, "retention", rec),
	}
}

// Sweep sweeps the store unless this machine swept it less than
// SweepInterval ago. It records the time only when the sweep succeeds, and
// publishes an event for each list it archives or deletes.
func (s *Sweeper) Sweep(ctx context.Context) error {
	s.sweeping.Lock()
	defer s.sweeping.Unlock()
	now := s.rec.Now()
	if !s.gate.due(now) {
		s.log.DebugContext(ctx, "retention sweep skipped: swept within the interval", "interval", s.gate.interval)
		return nil
	}
	if err := s.sweep(ctx, now); err != nil {
		// A failed sweep fails no command and the next process tries
		// again, so it is a warning at most.
		s.log.Log(ctx, min(failureLevel(err), slog.LevelWarn), "retention sweep failed", "error", err)
		return err
	}
	if err := s.gate.record(now); err != nil {
		s.log.WarnContext(ctx, "retention sweep not recorded; the next process sweeps again", "error", err)
	}
	return nil
}

func (s *Sweeper) sweep(ctx context.Context, now time.Time) error {
	settings, err := s.settings.Get(ctx)
	if err != nil {
		return err
	}
	policy := RetentionPolicyFrom(settings)
	if policy.Off() {
		return nil
	}
	before, err := s.lists.All(ctx)
	if err != nil {
		return err
	}
	result, err := s.store.Sweep(ctx, policy.Sweep(now, s.rec.Author()))
	if err != nil {
		return err
	}
	s.log.InfoContext(ctx, "retention sweep done", "archived", result.Archived, "deleted", result.Deleted)
	s.publish(ctx, result, before)
	return nil
}

// publish publishes list.deleted for each list the sweep deleted, with the
// list as it was before, and list.archived for each list it archived, with
// the list as stored after it. The sweep has happened either way, so a
// failed read loses the events, not the sweep.
func (s *Sweeper) publish(ctx context.Context, result domain.SweepResult, before []domain.List) {
	if len(result.Archived) == 0 && len(result.Deleted) == 0 {
		return
	}
	after := before
	if len(result.Archived) > 0 {
		var err error
		if after, err = s.lists.All(ctx); err != nil {
			s.log.WarnContext(ctx, "events of the retention sweep not published: lists not read", "error", err)
			return
		}
	}
	was, is := listsByID(before), listsByID(after)
	var changes [][]domain.Event
	for _, d := range result.Deleted {
		if list, ok := was[d.ID]; ok {
			changes = append(changes, []domain.Event{listEvent(domain.EventListDeleted, list)})
		}
	}
	for _, a := range result.Archived {
		if list, ok := is[a.After.ID]; ok {
			changes = append(changes, []domain.Event{listChange(domain.EventListArchived, was[a.After.ID], list)})
		}
	}
	s.rec.begin().publishBatch(ctx, changes)
}

func listsByID(lists []domain.List) map[int64]domain.List {
	byID := make(map[int64]domain.List, len(lists))
	for _, l := range lists {
		byID[l.ID] = l
	}
	return byID
}

// Keep sweeps now and then whenever the next sweep is due, until ctx ends,
// for a process that stays open. It schedules each sweep from the last one
// recorded, by this process or another, and each goes through the same
// gate as Sweep. A failed sweep is logged and tried again an interval
// later.
func (s *Sweeper) Keep(ctx context.Context) {
	for {
		_ = s.Sweep(ctx)
		timer := time.NewTimer(s.gate.wait(s.rec.Now()))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}
