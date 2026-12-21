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

// SweepResult is the result of lists.sweep: the lists it archived, as they
// were and as stored, and the lists it deleted, as they were.
type SweepResult struct {
	Archived []ArchivedList `json:"archived"`
	Deleted  []List         `json:"deleted"`
}

// ArchivedList is a list a sweep archived, as it was and as stored.
type ArchivedList struct {
	Before List `json:"before"`
	After  List `json:"after"`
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
	out := SweepResult{Archived: make([]ArchivedList, len(r.Archived)), Deleted: make([]List, len(r.Deleted))}
	for i, a := range r.Archived {
		out.Archived[i] = ArchivedList{Before: ListFromDomain(a.Before), After: ListFromDomain(a.After)}
	}
	for i, l := range r.Deleted {
		out.Deleted[i] = ListFromDomain(l)
	}
	return out
}

func (r SweepResult) ToDomain() domain.SweepResult {
	var out domain.SweepResult
	for _, a := range r.Archived {
		out.Archived = append(out.Archived, domain.ArchivedList{Before: a.Before.ToDomain(), After: a.After.ToDomain()})
	}
	for _, l := range r.Deleted {
		out.Deleted = append(out.Deleted, l.ToDomain())
	}
	return out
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
