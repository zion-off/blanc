package domain

import "time"

// RetentionSettings are the retention periods a store keeps for every
// client that uses it: how many days a list may be idle before a sweep
// archives it, and how many days it may stay archived before a sweep
// deletes it. A nil field was never set. The store keeps the numbers and
// nothing else; what they mean, defaults and 0 included, is up to blanc.
type RetentionSettings struct {
	ArchiveAfterDays *int
	DeleteAfterDays  *int
}

// RetentionPatch changes RetentionSettings: a non-nil field replaces the
// stored value, a nil one keeps it.
type RetentionPatch struct {
	ArchiveAfterDays *int
	DeleteAfterDays  *int
}

// With returns the settings with p applied.
func (s RetentionSettings) With(p RetentionPatch) RetentionSettings {
	if p.ArchiveAfterDays != nil {
		s.ArchiveAfterDays = p.ArchiveAfterDays
	}
	if p.DeleteAfterDays != nil {
		s.DeleteAfterDays = p.DeleteAfterDays
	}
	return s
}

// Sweep is one retention sweep, which a store runs as one atomic step. It
// deletes every archived list with AutoDelete that was archived before
// DeleteArchivedBefore, and then archives every list that is not archived,
// has AutoArchive and had its last activity before ArchiveIdleBefore,
// stamping it with Now and By. A zero cut-off turns its rule off.
type Sweep struct {
	Now                  time.Time
	By                   Author
	ArchiveIdleBefore    time.Time
	DeleteArchivedBefore time.Time
}

// SweepResult names the lists a sweep archived and deleted, each in id
// order.
type SweepResult struct {
	Archived []int64
	Deleted  []int64
}
