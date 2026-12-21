package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

func days(n int) *int { return &n }

func TestNewListHasBothRetentionSwitches(t *testing.T) {
	l, err := domain.NewList("Work", "", domain.UserAuthor, now)
	if err != nil || !l.AutoArchive || !l.AutoDelete {
		t.Fatalf("NewList = %+v, %v; want auto_archive and auto_delete on", l, err)
	}
}

func TestListApplySetsRetentionSwitches(t *testing.T) {
	l, _ := domain.NewList("Work", "", domain.UserAuthor, now)
	off := false
	if err := l.Apply(domain.ListPatch{AutoArchive: &off}, domain.UserAuthor, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if l.AutoArchive || !l.AutoDelete || !l.UpdatedAt.After(now) {
		t.Fatalf("after turning auto_archive off: %+v", l)
	}
	if err := l.Apply(domain.ListPatch{AutoDelete: &off}, domain.UserAuthor, now.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if l.AutoArchive || l.AutoDelete {
		t.Fatalf("after turning auto_delete off: %+v", l)
	}
	if (domain.ListPatch{AutoArchive: &off}).Empty() || (domain.ListPatch{AutoDelete: &off}).Empty() {
		t.Error("a patch of a retention switch is not empty")
	}
}

func TestRetentionSettingsWith(t *testing.T) {
	stored := domain.RetentionSettings{ArchiveAfterDays: days(7)}
	got := stored.With(domain.RetentionPatch{DeleteAfterDays: days(0)})
	if *got.ArchiveAfterDays != 7 || got.DeleteAfterDays == nil || *got.DeleteAfterDays != 0 {
		t.Fatalf("With(delete 0) = %+v", got)
	}
	got = got.With(domain.RetentionPatch{ArchiveAfterDays: days(3)})
	if *got.ArchiveAfterDays != 3 || *got.DeleteAfterDays != 0 {
		t.Fatalf("With(archive 3) = %+v", got)
	}
	if got := stored.With(domain.RetentionPatch{}); got != stored {
		t.Errorf("an empty patch changed the settings: %+v", got)
	}
}

func TestValidateRetentionPatch(t *testing.T) {
	valid := []domain.RetentionPatch{{}, {ArchiveAfterDays: days(0)}, {ArchiveAfterDays: days(7), DeleteAfterDays: days(30)}}
	for _, p := range valid {
		if err := domain.ValidateRetentionPatch(p); err != nil {
			t.Errorf("ValidateRetentionPatch(%+v) = %v", p, err)
		}
	}
	invalid := []domain.RetentionPatch{{ArchiveAfterDays: days(-1)}, {DeleteAfterDays: days(-30)}}
	for _, p := range invalid {
		if err := domain.ValidateRetentionPatch(p); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("ValidateRetentionPatch(%+v) = %v, want invalid", p, err)
		}
	}
}

func TestValidateSweep(t *testing.T) {
	if err := domain.ValidateSweep(domain.Sweep{Now: now, By: domain.UserAuthor}); err != nil {
		t.Errorf("a sweep with no cut-offs: %v", err)
	}
	for name, s := range map[string]domain.Sweep{
		"no now": {By: domain.UserAuthor, ArchiveIdleBefore: now},
		"no by":  {Now: now, ArchiveIdleBefore: now},
	} {
		if err := domain.ValidateSweep(s); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("%s: %v, want invalid", name, err)
		}
	}
}
