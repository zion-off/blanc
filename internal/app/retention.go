package app

import (
	"context"
	"log/slog"

	"github.com/zion-off/blanc/internal/domain"
)

// Retention reads and changes the retention policy: the periods the store
// keeps, with blanc's defaults for a period never set.
type Retention struct {
	settings RetentionSettingsRepository
	log      *slog.Logger
}

func NewRetention(settings RetentionSettingsRepository, rec Recorder, log *slog.Logger) *Retention {
	return &Retention{settings: settings, log: componentLogger(log, "retention", rec)}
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
