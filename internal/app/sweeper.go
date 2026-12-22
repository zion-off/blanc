package app

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

// Sweeper applies the retention policy to the store: it asks the store to
// archive the lists idle for longer than the policy allows and to delete
// the lists archived for longer, unless a process on this machine swept
// the store within SweepInterval. Processes that check at the same moment
// may each sweep, which is harmless: a list is archived or deleted once.
type Sweeper struct {
	settings RetentionSettingsRepository
	store    ListSweeper
	gate     sweepGate
	rec      Recorder
	log      *slog.Logger

	// sweeping lets one sweep of this process run at a time, so a sweep
	// that waits behind another sees the time the other recorded.
	sweeping sync.Mutex
}

func NewSweeper(settings RetentionSettingsRepository, store ListSweeper, sweeps SweepLog, rec Recorder, log *slog.Logger) *Sweeper {
	return &Sweeper{
		settings: settings, store: store, gate: sweepGate{log: sweeps, interval: SweepInterval}, rec: rec,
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
	result, err := s.store.Sweep(ctx, policy.Sweep(now, s.rec.ResolveAuthor(ctx)))
	if err != nil {
		return err
	}
	archived, deleted := sweptListIDs(result)
	s.log.InfoContext(ctx, "retention sweep done", "archived", archived, "deleted", deleted)
	s.publish(ctx, result)
	return nil
}

// publish publishes list.deleted for each list the sweep deleted, with the
// list as it was, and list.archived for each list it archived, with the
// list as it was and as stored, all from the store's answer to the sweep.
func (s *Sweeper) publish(ctx context.Context, result domain.SweepResult) {
	var changes [][]domain.Event
	for _, list := range result.Deleted {
		changes = append(changes, []domain.Event{listEvent(domain.EventListDeleted, list)})
	}
	for _, a := range result.Archived {
		changes = append(changes, []domain.Event{listChange(domain.EventListArchived, a.Before, a.After)})
	}
	s.rec.begin().publishBatch(ctx, changes)
}

// sweptListIDs returns the ids of the lists a sweep archived and of the
// lists it deleted.
func sweptListIDs(result domain.SweepResult) (archived, deleted []int64) {
	for _, a := range result.Archived {
		archived = append(archived, a.After.ID)
	}
	for _, l := range result.Deleted {
		deleted = append(deleted, l.ID)
	}
	return archived, deleted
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
