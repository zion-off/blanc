package app

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

// listCatalog reads every list, archived ones included.
type listCatalog interface {
	All(ctx context.Context) ([]domain.List, error)
}

// Retention owns the retention rule: it turns the periods the store keeps
// into a policy, with blanc's defaults, and sweeps the store with that
// policy at most once per SweepInterval from this machine.
type Retention struct {
	settings RetentionSettingsRepository
	sweeper  ListSweeper
	lists    listCatalog
	gate     sweepGate
	rec      Recorder
	log      *slog.Logger

	// sweeping lets one sweep of this process run at a time, so a sweep
	// that waits behind another sees the time the other recorded.
	sweeping sync.Mutex
}

func NewRetention(repo RetentionRepository, lists listCatalog, sweeps SweepLog, rec Recorder, log *slog.Logger) *Retention {
	return &Retention{
		settings: repo, sweeper: repo, lists: lists, gate: sweepGate{log: sweeps}, rec: rec,
		log: componentLogger(log, "retention", rec),
	}
}

// Policy returns the retention policy in force.
func (r *Retention) Policy(ctx context.Context) (RetentionPolicy, error) {
	settings, err := r.settings.Get(ctx)
	if err != nil {
		return RetentionPolicy{}, failed(ctx, r.log, "read retention settings", err)
	}
	return RetentionPolicyFrom(settings), nil
}

// SetPolicy stores the periods the patch sets, for every client of the
// store, and returns the policy in force afterwards. Zero turns a rule off.
func (r *Retention) SetPolicy(ctx context.Context, patch domain.RetentionPatch) (RetentionPolicy, error) {
	settings, err := r.settings.Set(ctx, patch)
	if err != nil {
		return RetentionPolicy{}, failed(ctx, r.log, "set retention settings", err)
	}
	policy := RetentionPolicyFrom(settings)
	r.log.InfoContext(ctx, "retention settings changed", "archive_after_days", policy.ArchiveAfter.Days, "delete_after_days", policy.DeleteAfter.Days)
	return policy, nil
}

// Sweep archives the lists idle for longer than the policy allows and
// deletes the lists archived for longer, unless this machine swept the
// store less than SweepInterval ago. It records the time only when the
// sweep succeeds, and publishes an event for each list it archives or
// deletes.
func (r *Retention) Sweep(ctx context.Context) error {
	r.sweeping.Lock()
	defer r.sweeping.Unlock()
	now := r.rec.Now()
	if !r.gate.due(now) {
		r.log.DebugContext(ctx, "retention sweep skipped: swept within the interval", "interval", SweepInterval)
		return nil
	}
	if err := r.sweep(ctx, now); err != nil {
		return failed(ctx, r.log, "retention sweep", err)
	}
	if err := r.gate.record(now); err != nil {
		r.log.WarnContext(ctx, "retention sweep not recorded; the next process sweeps again", "error", err)
	}
	return nil
}

func (r *Retention) sweep(ctx context.Context, now time.Time) error {
	policy, err := r.Policy(ctx)
	if err != nil || policy.Off() {
		return err
	}
	before, err := r.lists.All(ctx)
	if err != nil {
		return err
	}
	result, err := r.sweeper.Sweep(ctx, policy.Sweep(now, r.rec.Author()))
	if err != nil {
		return err
	}
	r.log.InfoContext(ctx, "retention sweep done", "archived", result.Archived, "deleted", result.Deleted)
	r.publish(ctx, result, before)
	return nil
}

// publish publishes list.deleted for each list the sweep deleted, with the
// list as it was before, and list.archived for each list it archived, with
// the list as stored after it. The sweep has happened either way, so a
// failed read loses the events, not the sweep.
func (r *Retention) publish(ctx context.Context, result domain.SweepResult, before []domain.List) {
	if len(result.Archived) == 0 && len(result.Deleted) == 0 {
		return
	}
	after := before
	if len(result.Archived) > 0 {
		var err error
		if after, err = r.lists.All(ctx); err != nil {
			r.log.WarnContext(ctx, "events of the retention sweep not published: lists not read", "error", err)
			return
		}
	}
	was, is := listsByID(before), listsByID(after)
	var changes [][]domain.Event
	for _, id := range result.Deleted {
		if list, ok := was[id]; ok {
			changes = append(changes, []domain.Event{listEvent(domain.EventListDeleted, list)})
		}
	}
	for _, id := range result.Archived {
		if list, ok := is[id]; ok {
			changes = append(changes, []domain.Event{listChange(domain.EventListArchived, was[id], list)})
		}
	}
	r.rec.begin().publishBatch(ctx, changes)
}

func listsByID(lists []domain.List) map[int64]domain.List {
	byID := make(map[int64]domain.List, len(lists))
	for _, l := range lists {
		byID[l.ID] = l
	}
	return byID
}

// Keep sweeps now and then once per SweepInterval until ctx ends, for a
// process that stays open. Each sweep goes through the same gate as Sweep,
// and a failed sweep is logged and tried again at the next interval.
func (r *Retention) Keep(ctx context.Context) {
	ticker := time.NewTicker(SweepInterval)
	defer ticker.Stop()
	for {
		_ = r.Sweep(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
