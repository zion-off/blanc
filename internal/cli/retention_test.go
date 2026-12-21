package cli_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/zion-off/blanc/internal/cli"
)

type retentionJSON struct {
	ArchiveAfter struct {
		Days    int  `json:"days"`
		Default bool `json:"default"`
	} `json:"archive_after"`
	DeleteAfter struct {
		Days    int  `json:"days"`
		Default bool `json:"default"`
	} `json:"delete_after"`
}

func decodeRetention(t *testing.T, out string) retentionJSON {
	t.Helper()
	var got retentionJSON
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("not retention JSON: %v\n%s", err, out)
	}
	return got
}

func TestRetentionShowsTheDefaults(t *testing.T) {
	h := newHarness(t)
	want := "archive_idle_lists_after\t7 days (default)\ndelete_archived_lists_after\t30 days (default)\n"
	if out := h.must("retention"); out != want {
		t.Errorf("piped retention = %q, want %q", out, want)
	}
	got := decodeRetention(t, h.must("retention", "--json"))
	if got.ArchiveAfter.Days != 7 || !got.ArchiveAfter.Default || got.DeleteAfter.Days != 30 || !got.DeleteAfter.Default {
		t.Errorf("retention --json = %+v, want 7 and 30, both defaults", got)
	}
}

func TestRetentionSetChangesOnlyWhatItIsGiven(t *testing.T) {
	h := newHarness(t)
	got := decodeRetention(t, h.must("retention", "set", "--delete-after", "0", "--json"))
	if got.ArchiveAfter.Days != 7 || !got.ArchiveAfter.Default || got.DeleteAfter.Days != 0 || got.DeleteAfter.Default {
		t.Errorf("retention set --delete-after 0 = %+v, want archive 7 (default) and delete 0", got)
	}
	h.must("retention", "set", "--archive-after", "3")
	want := "archive_idle_lists_after\t3 days\ndelete_archived_lists_after\toff\n"
	if out := h.must("retention"); out != want {
		t.Errorf("retention = %q, want %q", out, want)
	}
}

func TestRetentionSaysOneDayInTheSingular(t *testing.T) {
	h := newHarness(t)
	h.must("retention", "set", "--archive-after", "1")
	if out := h.must("retention"); !strings.Contains(out, "archive_idle_lists_after\t1 day\n") {
		t.Errorf("retention = %q, want 1 day", out)
	}
}

func TestRetentionSetOnATerminalConfirms(t *testing.T) {
	h := newHarness(t).terminal()
	out := h.must("retention", "set", "--archive-after", "0")
	if !strings.Contains(out, "archive idle lists after off") || !strings.Contains(out, "delete archived lists after 30 days (default)") {
		t.Errorf("confirmation = %q", out)
	}
	if out := h.must("retention"); !strings.Contains(out, "Archive idle lists after:") {
		t.Errorf("terminal retention = %q", out)
	}
}

func TestRetentionSetRefusesNothingAndNegativeDays(t *testing.T) {
	h := newHarness(t)
	h.expectExit(cli.ExitUsage, "retention", "set")
	if !strings.Contains(h.Err.String(), "nothing to change") {
		t.Errorf("stderr = %q", h.Err)
	}
	h.expectExit(cli.ExitUsage, "retention", "set", "--archive-after", "-1")
	if out := h.must("retention", "--json"); decodeRetention(t, out).ArchiveAfter.Days != 7 {
		t.Errorf("a refused setting was stored: %s", out)
	}
}

func TestListEditRetentionSwitches(t *testing.T) {
	h := newHarness(t)
	h.must("list", "add", "Work")
	var edited map[string]any
	if err := json.Unmarshal([]byte(h.must("list", "edit", "Work", "--auto-archive", "off", "--json")), &edited); err != nil {
		t.Fatal(err)
	}
	if edited["auto_archive"] != false || edited["auto_delete"] != true {
		t.Errorf("after --auto-archive off: %v", edited)
	}
	h.must("list", "edit", "Work", "--auto-archive", "on", "--auto-delete", "off")
	lists := listsJSON(t, h, "--all")
	if lists[0]["auto_archive"] != true || lists[0]["auto_delete"] != false {
		t.Errorf("after --auto-archive on --auto-delete off: %v", lists[0])
	}
	h.expectExit(cli.ExitUsage, "list", "edit", "Work", "--auto-delete", "maybe")
}

func TestListLsJSONShowsRetentionFields(t *testing.T) {
	h := newHarness(t)
	h.must("list", "add", "Work")
	list := listsJSON(t, h)[0]
	if list["auto_archive"] != true || list["auto_delete"] != true {
		t.Errorf("a new list's switches = %v, %v; want both on", list["auto_archive"], list["auto_delete"])
	}
	if archivedAt, ok := list["archived_at"]; !ok || archivedAt != nil {
		t.Errorf("archived_at of an active list = %v (present %v), want null", archivedAt, ok)
	}
	if list["activity_at"] == nil || list["activity_at"] == "" {
		t.Errorf("activity_at = %v, want a time", list["activity_at"])
	}
	h.must("list", "archive", "Work")
	if archived := listsJSON(t, h, "--archived")[0]; archived["archived_at"] == nil {
		t.Errorf("archived_at of an archived list = %v, want a time", archived["archived_at"])
	}
}

func listsJSON(t *testing.T, h *harness, flags ...string) []map[string]any {
	t.Helper()
	var lists []map[string]any
	if err := json.Unmarshal([]byte(h.must(append([]string{"list", "ls", "--json"}, flags...)...)), &lists); err != nil {
		t.Fatal(err)
	}
	if len(lists) == 0 {
		t.Fatal("list ls --json printed no lists")
	}
	return lists
}
