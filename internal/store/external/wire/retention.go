package wire

import (
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

// SweepParams is a lists.sweep request. A cut-off that is left out turns
// its rule off.
type SweepParams struct {
	Now                  time.Time     `json:"now,omitzero"`
	By                   domain.Author `json:"by"`
	ArchiveIdleBefore    *time.Time    `json:"archive_idle_before,omitempty"`
	DeleteArchivedBefore *time.Time    `json:"delete_archived_before,omitempty"`
}

type SweepResult struct {
	Archived []int64 `json:"archived"`
	Deleted  []int64 `json:"deleted"`
}

// Retention is the result of retention.get and retention.set: a period
// that was never set is null.
type Retention struct {
	ArchiveAfterDays *int `json:"archive_after_days"`
	DeleteAfterDays  *int `json:"delete_after_days"`
}

// RetentionSetParams is a retention.set request: a period that is left out
// keeps its stored value.
type RetentionSetParams struct {
	ArchiveAfterDays *int `json:"archive_after_days,omitempty"`
	DeleteAfterDays  *int `json:"delete_after_days,omitempty"`
}

func SweepFromDomain(s domain.Sweep) SweepParams {
	return SweepParams{
		Now: s.Now, By: s.By,
		ArchiveIdleBefore: optionalTime(s.ArchiveIdleBefore), DeleteArchivedBefore: optionalTime(s.DeleteArchivedBefore),
	}
}

func (p SweepParams) ToDomain() domain.Sweep {
	return domain.Sweep{
		Now: p.Now.UTC(), By: p.By,
		ArchiveIdleBefore: timeOrZero(p.ArchiveIdleBefore), DeleteArchivedBefore: timeOrZero(p.DeleteArchivedBefore),
	}
}

// SweepResultFromDomain converts a sweep's outcome, sending [] for no
// lists.
func SweepResultFromDomain(r domain.SweepResult) SweepResult {
	return SweepResult{Archived: append([]int64{}, r.Archived...), Deleted: append([]int64{}, r.Deleted...)}
}

func (r SweepResult) ToDomain() domain.SweepResult {
	return domain.SweepResult{Archived: r.Archived, Deleted: r.Deleted}
}

func RetentionFromDomain(s domain.RetentionSettings) Retention {
	return Retention{ArchiveAfterDays: s.ArchiveAfterDays, DeleteAfterDays: s.DeleteAfterDays}
}

func (r Retention) ToDomain() domain.RetentionSettings {
	return domain.RetentionSettings{ArchiveAfterDays: r.ArchiveAfterDays, DeleteAfterDays: r.DeleteAfterDays}
}

func RetentionPatchFromDomain(p domain.RetentionPatch) RetentionSetParams {
	return RetentionSetParams{ArchiveAfterDays: p.ArchiveAfterDays, DeleteAfterDays: p.DeleteAfterDays}
}

func (p RetentionSetParams) ToDomain() domain.RetentionPatch {
	return domain.RetentionPatch{ArchiveAfterDays: p.ArchiveAfterDays, DeleteAfterDays: p.DeleteAfterDays}
}
