package app

import (
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

// The retention rule used when a store has never been given one: archive a
// list after a week without activity, and delete it after a month in the
// archive.
const (
	DefaultArchiveAfterDays = 7
	DefaultDeleteAfterDays  = 30
)

const day = 24 * time.Hour

// maxRetentionDays caps a period before it becomes a time.Duration, which
// cannot hold much more: a longer period is no different in practice.
const maxRetentionDays = 100_000

// RetentionPeriod is one rule of the retention policy, in days. Zero turns
// the rule off. Default is set when the store has never been given a value
// and the period is blanc's default.
type RetentionPeriod struct {
	Days    int
	Default bool
}

// Off reports whether the rule is turned off.
func (p RetentionPeriod) Off() bool { return p.Days <= 0 }

// before returns the cut-off of the rule at now, or the zero time, which
// the store reads as "off", when the rule is off.
func (p RetentionPeriod) before(now time.Time) time.Time {
	if p.Off() {
		return time.Time{}
	}
	return now.Add(-time.Duration(min(p.Days, maxRetentionDays)) * day)
}

func periodFrom(stored *int, fallback int) RetentionPeriod {
	if stored == nil {
		return RetentionPeriod{Days: fallback, Default: true}
	}
	return RetentionPeriod{Days: *stored}
}

// RetentionPolicy is the retention rule in force: after how many days
// without activity a list is archived, and after how many more days in the
// archive it is deleted.
type RetentionPolicy struct {
	ArchiveAfter RetentionPeriod
	DeleteAfter  RetentionPeriod
}

// RetentionPolicyFrom is the policy the stored settings make, with blanc's
// default for a period the store has never been given.
func RetentionPolicyFrom(settings domain.RetentionSettings) RetentionPolicy {
	return RetentionPolicy{
		ArchiveAfter: periodFrom(settings.ArchiveAfterDays, DefaultArchiveAfterDays),
		DeleteAfter:  periodFrom(settings.DeleteAfterDays, DefaultDeleteAfterDays),
	}
}

// Off reports whether both rules are turned off.
func (p RetentionPolicy) Off() bool { return p.ArchiveAfter.Off() && p.DeleteAfter.Off() }

// Sweep is the sweep the policy asks for at now, made by by.
func (p RetentionPolicy) Sweep(now time.Time, by domain.Author) domain.Sweep {
	return domain.Sweep{
		Now:                  now,
		By:                   by,
		ArchiveIdleBefore:    p.ArchiveAfter.before(now),
		DeleteArchivedBefore: p.DeleteAfter.before(now),
	}
}
