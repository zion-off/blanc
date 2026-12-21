package storetest

import (
	"context"
	"reflect"
	"strconv"
	"testing"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

// testRetentionSettings checks retention.get and retention.set: nothing
// until set, each value replaced only when sent, 0 stored like any other
// number, a negative number invalid with nothing stored, and the values
// shared by every connection.
func testRetentionSettings(t *testing.T, connect Connect) {
	ctx := context.Background()
	st := connect(t)
	t.Cleanup(func() { st.Close() })

	expectSettings(t, st, "settings never set", domain.RetentionSettings{})
	steps := []struct {
		what  string
		patch domain.RetentionPatch
		want  domain.RetentionSettings
	}{
		{"archive_after_days alone", domain.RetentionPatch{ArchiveAfterDays: ptr(3)}, domain.RetentionSettings{ArchiveAfterDays: ptr(3)}},
		{"delete_after_days set to 0", domain.RetentionPatch{DeleteAfterDays: ptr(0)}, domain.RetentionSettings{ArchiveAfterDays: ptr(3), DeleteAfterDays: ptr(0)}},
		{"nothing", domain.RetentionPatch{}, domain.RetentionSettings{ArchiveAfterDays: ptr(3), DeleteAfterDays: ptr(0)}},
		{"both", domain.RetentionPatch{ArchiveAfterDays: ptr(7), DeleteAfterDays: ptr(30)}, domain.RetentionSettings{ArchiveAfterDays: ptr(7), DeleteAfterDays: ptr(30)}},
	}
	for _, step := range steps {
		got, err := st.Retention().Set(ctx, step.patch)
		if err != nil || !reflect.DeepEqual(got, step.want) {
			t.Errorf("set %s = %s, %v; want %s", step.what, describeSettings(got), err, describeSettings(step.want))
		}
		expectSettings(t, st, "after setting "+step.what, step.want)
	}
	stored := steps[len(steps)-1].want

	for what, patch := range map[string]domain.RetentionPatch{
		"a negative archive_after_days": {ArchiveAfterDays: ptr(-1), DeleteAfterDays: ptr(5)},
		"a negative delete_after_days":  {ArchiveAfterDays: ptr(5), DeleteAfterDays: ptr(-1)},
	} {
		_, err := st.Retention().Set(ctx, patch)
		expectRequestError(t, what, err, domain.ErrInvalid)
		expectSettings(t, st, "after "+what, stored)
	}

	other := connect(t)
	t.Cleanup(func() { other.Close() })
	expectSettings(t, other, "settings read on another connection", stored)
}

func expectSettings(t *testing.T, st app.Store, what string, want domain.RetentionSettings) {
	t.Helper()
	got, err := st.Retention().Get(context.Background())
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%s: retention.get = %s, %v; want %s", what, describeSettings(got), err, describeSettings(want))
	}
}

func describeSettings(s domain.RetentionSettings) string {
	return "{archive_after_days: " + describeDays(s.ArchiveAfterDays) + ", delete_after_days: " + describeDays(s.DeleteAfterDays) + "}"
}

func describeDays(days *int) string {
	if days == nil {
		return "null"
	}
	return strconv.Itoa(*days)
}
