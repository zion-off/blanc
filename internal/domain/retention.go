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

// SweepResult holds the lists a sweep changed, as its transaction read and
// wrote them, each in id order: the lists it archived and the lists it
// deleted, as they were just before.
type SweepResult struct {
	Archived []ArchivedList
	Deleted  []List
}

// ArchivedList is a list a sweep archived, as it was and as stored after.
type ArchivedList struct {
	Before List
	After  List
}
