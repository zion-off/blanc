package app_test

import (
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

var sweepNow = time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)

func days(n int) *int { return &n }

func TestRetentionPolicyDefaults(t *testing.T) {
	policy := app.RetentionPolicyFrom(domain.RetentionSettings{})
	want := app.RetentionPolicy{
		ArchiveAfter: app.RetentionPeriod{Days: app.DefaultArchiveAfterDays, Default: true},
		DeleteAfter:  app.RetentionPeriod{Days: app.DefaultDeleteAfterDays, Default: true},
	}
	if policy != want {
		t.Fatalf("policy of a store never given one = %+v, want %+v", policy, want)
	}
	if app.DefaultArchiveAfterDays != 7 || app.DefaultDeleteAfterDays != 30 {
		t.Fatalf("defaults = %d and %d, want 7 and 30", app.DefaultArchiveAfterDays, app.DefaultDeleteAfterDays)
	}
}

func TestRetentionPolicyUsesStoredPeriods(t *testing.T) {
	policy := app.RetentionPolicyFrom(domain.RetentionSettings{ArchiveAfterDays: days(3), DeleteAfterDays: days(0)})
	want := app.RetentionPolicy{ArchiveAfter: app.RetentionPeriod{Days: 3}, DeleteAfter: app.RetentionPeriod{Days: 0}}
	if policy != want {
		t.Fatalf("policy = %+v, want %+v", policy, want)
	}
	if !policy.DeleteAfter.Off() || policy.ArchiveAfter.Off() || policy.Off() {
		t.Fatalf("a stored 0 turns only its own rule off: %+v", policy)
	}
}

func TestRetentionSweepCutoffs(t *testing.T) {
	by := domain.UserAuthor
	sweep := app.RetentionPolicyFrom(domain.RetentionSettings{}).Sweep(sweepNow, by)
	if !sweep.Now.Equal(sweepNow) || sweep.By != by {
		t.Errorf("sweep stamped %v by %v, want %v by %v", sweep.Now, sweep.By, sweepNow, by)
	}
	if want := sweepNow.AddDate(0, 0, -7); !sweep.ArchiveIdleBefore.Equal(want) {
		t.Errorf("archive cut-off = %v, want %v", sweep.ArchiveIdleBefore, want)
	}
	if want := sweepNow.AddDate(0, 0, -30); !sweep.DeleteArchivedBefore.Equal(want) {
		t.Errorf("delete cut-off = %v, want %v", sweep.DeleteArchivedBefore, want)
	}
}

func TestRetentionSweepZeroTurnsARuleOff(t *testing.T) {
	archiveOnly := app.RetentionPolicyFrom(domain.RetentionSettings{DeleteAfterDays: days(0)}).Sweep(sweepNow, domain.UserAuthor)
	if archiveOnly.ArchiveIdleBefore.IsZero() || !archiveOnly.DeleteArchivedBefore.IsZero() {
		t.Errorf("delete off: %+v, want only an archive cut-off", archiveOnly)
	}
	deleteOnly := app.RetentionPolicyFrom(domain.RetentionSettings{ArchiveAfterDays: days(0)}).Sweep(sweepNow, domain.UserAuthor)
	if !deleteOnly.ArchiveIdleBefore.IsZero() || deleteOnly.DeleteArchivedBefore.IsZero() {
		t.Errorf("archive off: %+v, want only a delete cut-off", deleteOnly)
	}
	if off := app.RetentionPolicyFrom(domain.RetentionSettings{ArchiveAfterDays: days(0), DeleteAfterDays: days(0)}); !off.Off() {
		t.Errorf("both at 0 = %+v, want Off", off)
	}
}

func TestRetentionSweepWithAVeryLongPeriod(t *testing.T) {
	sweep := app.RetentionPolicyFrom(domain.RetentionSettings{ArchiveAfterDays: days(1 << 40)}).Sweep(sweepNow, domain.UserAuthor)
	if sweep.ArchiveIdleBefore.IsZero() || !sweep.ArchiveIdleBefore.Before(sweepNow.AddDate(-200, 0, 0)) {
		t.Fatalf("archive cut-off for a huge period = %v, want a time centuries back", sweep.ArchiveIdleBefore)
	}
}
