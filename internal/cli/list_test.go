package cli_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/zion-off/blanc/internal/cli"
)

func TestListLifecycle(t *testing.T) {
	h := newHarness(t)
	if out := h.must("list", "add", "Work"); out != "1\n" {
		t.Errorf("piped add prints %q, want the new id", out)
	}
	h.must("list", "add", "Home", "--assignee", "sam")

	if out := h.must("list", "ls"); out != "1\tWork\t\t0\t0\t0\n2\tHome\tsam\t0\t0\t0\n" {
		t.Errorf("piped ls = %q", out)
	}

	h.must("list", "edit", "Home", "--name", "Household")
	h.must("list", "edit", "2", "--assignee", "")
	var lists []map[string]any
	if err := json.Unmarshal([]byte(h.must("list", "ls", "--json")), &lists); err != nil {
		t.Fatal(err)
	}
	if lists[1]["name"] != "Household" || lists[1]["assignee"] != "" {
		t.Errorf("after edit: %v", lists[1])
	}

	h.must("list", "rm", "Household", "--yes")
	if out := h.must("list", "ls", "--json"); strings.Contains(out, "Household") {
		t.Errorf("list survives rm: %s", out)
	}
}

func TestListLsEmptyJSONIsAnArray(t *testing.T) {
	h := newHarness(t)
	if out := h.must("list", "ls", "--json"); strings.TrimSpace(out) != "[]" {
		t.Errorf("empty json = %q, want []", out)
	}
	if out := h.must("list", "ls"); out != "" {
		t.Errorf("empty piped ls = %q, want nothing", out)
	}
}

func TestListLsTerminalHasUppercaseHeaders(t *testing.T) {
	h := newHarness(t).terminal()
	h.must("list", "add", "Work")
	out := h.must("list", "ls")
	if !strings.HasPrefix(out, "ID  NAME  ASSIGNEE  OPEN  ACTIVE  CLOSED\n") {
		t.Errorf("terminal ls = %q", out)
	}
}

func TestListLsEmptyTerminalSaysSoOnStderr(t *testing.T) {
	h := newHarness(t).terminal()
	h.must("list", "ls")
	if h.Out.String() != "" || !strings.Contains(h.Err.String(), "no lists yet") {
		t.Errorf("stdout = %q, stderr = %q", h.Out, h.Err)
	}
}

func TestListAddConfirmationOnTerminalAndQuiet(t *testing.T) {
	h := newHarness(t).terminal()
	if out := h.must("list", "add", "Work"); out != "added list 1 \"Work\"\n" {
		t.Errorf("confirmation = %q", out)
	}
	if out := h.must("-q", "list", "add", "Home"); out != "" {
		t.Errorf("quiet confirmation = %q", out)
	}
	if out := h.must("list", "add", "Third", "-q"); out != "" {
		t.Errorf("trailing -q confirmation = %q", out)
	}
}

func TestListAddJSON(t *testing.T) {
	h := newHarness(t)
	var got map[string]any
	if err := json.Unmarshal([]byte(h.must("list", "add", "Work", "--json")), &got); err != nil {
		t.Fatal(err)
	}
	if got["name"] != "Work" || got["id"].(float64) != 1 {
		t.Errorf("json = %v", got)
	}
	for _, key := range []string{"created_at", "updated_at", "assignee"} {
		if _, ok := got[key]; !ok {
			t.Errorf("json lacks %q: %v", key, got)
		}
	}
}

func TestListErrors(t *testing.T) {
	h := newHarness(t)
	h.must("list", "add", "Work")

	h.expectExit(cli.ExitFailure, "list", "add", "work")
	if !strings.Contains(h.Err.String(), "blanc: list \"work\" already exists") {
		t.Errorf("duplicate: %q", h.Err)
	}

	h.expectExit(cli.ExitFailure, "list", "edit", "nope", "--name", "x")
	if !strings.Contains(h.Err.String(), "not found; run 'blanc list ls' to see all lists") {
		t.Errorf("missing list: %q", h.Err)
	}

	h.expectExit(cli.ExitUsage, "list", "add", "12345")
	h.expectExit(cli.ExitUsage, "list", "edit", "Work")
	if !strings.Contains(h.Err.String(), "nothing to change") {
		t.Errorf("empty edit: %q", h.Err)
	}
}

func TestListEditOnlyTouchesGivenFields(t *testing.T) {
	h := newHarness(t)
	h.must("list", "add", "Work", "-a", "sam")
	h.must("list", "edit", "Work", "--name", "Job")
	if out := h.must("list", "ls"); !strings.Contains(out, "Job\tsam") {
		t.Errorf("assignee was reset by rename: %q", out)
	}
}

func TestListRmConfirmation(t *testing.T) {
	t.Run("refuses without yes when stdin is not a terminal", func(t *testing.T) {
		h := newHarness(t)
		h.must("list", "add", "Work")
		h.expectExit(cli.ExitUsage, "list", "rm", "Work")
		if !strings.Contains(h.Err.String(), "without --yes") {
			t.Errorf("stderr = %q", h.Err)
		}
		if out := h.must("list", "ls"); !strings.Contains(out, "Work") {
			t.Error("list was deleted without confirmation")
		}
	})
	t.Run("prompts on a terminal and accepts yes", func(t *testing.T) {
		h := newHarness(t).terminal().withStdin("y\n")
		h.must("list", "add", "Work")
		h.must("list", "rm", "Work")
		if !strings.Contains(h.Err.String(), "delete list \"Work\" and all its items? [y/N]") {
			t.Errorf("prompt = %q", h.Err)
		}
		if !strings.Contains(h.Out.String(), "deleted list 1") {
			t.Errorf("stdout = %q", h.Out)
		}
	})
	t.Run("declining cancels with 130", func(t *testing.T) {
		h := newHarness(t).terminal().withStdin("n\n")
		h.must("list", "add", "Work")
		h.expectExit(cli.ExitInterrupted, "list", "rm", "Work")
		if out := h.must("list", "ls"); !strings.Contains(out, "Work") {
			t.Error("list was deleted after declining")
		}
	})
}

func TestListArchiveHidesTheListUntilItIsRestored(t *testing.T) {
	h := newHarness(t)
	h.must("list", "add", "Work")
	h.must("list", "add", "Home")
	h.must("item", "add", "Work", "write the report")

	h.must("list", "archive", "Work")
	if out := h.must("list", "ls"); out != "2\tHome\t\t0\t0\t0\n" {
		t.Errorf("ls after archive = %q", out)
	}
	if out := h.must("list", "ls", "--archived"); out != "1\tWork\t\t1\t0\t0\n" {
		t.Errorf("ls --archived = %q", out)
	}
	if out := h.must("item", "ls", "Work"); !strings.Contains(out, "write the report") {
		t.Errorf("archived list is not addressable: %q", out)
	}

	var archived []map[string]any
	if err := json.Unmarshal([]byte(h.must("list", "ls", "--archived", "--json")), &archived); err != nil {
		t.Fatal(err)
	}
	if len(archived) != 1 || archived[0]["archived"] != true {
		t.Errorf("archived json = %v", archived)
	}

	h.must("list", "unarchive", "1")
	if out := h.must("list", "ls", "--archived"); out != "" {
		t.Errorf("ls --archived after unarchive = %q", out)
	}
	if out := h.must("list", "ls"); !strings.Contains(out, "Work") {
		t.Errorf("ls after unarchive = %q", out)
	}
}

func TestListLsAllShowsTheActiveAndTheArchivedLists(t *testing.T) {
	h := newHarness(t)
	h.must("list", "add", "Work")
	h.must("list", "add", "Home")
	h.must("list", "archive", "Work")
	if out := h.must("list", "ls", "--all"); out != "1\tWork\t\t0\t0\t0\ttrue\n2\tHome\t\t0\t0\t0\tfalse\n" {
		t.Errorf("ls --all = %q, want each list marked archived or not", out)
	}
	if out := h.must("list", "ls"); out != "2\tHome\t\t0\t0\t0\n" {
		t.Errorf("ls = %q, want the active lists without an archived column", out)
	}
	h.expectExit(cli.ExitUsage, "list", "ls", "--all", "--archived")
}

func TestListLsEmptyArchivedTerminalSaysSoOnStderr(t *testing.T) {
	h := newHarness(t).terminal()
	h.must("list", "add", "Work")
	h.resetIO()
	h.must("list", "ls", "--archived")
	if h.Out.String() != "" || !strings.Contains(h.Err.String(), "no archived lists") {
		t.Errorf("stdout = %q, stderr = %q", h.Out, h.Err)
	}
}

func TestListArchiveUnknownListFails(t *testing.T) {
	h := newHarness(t)
	h.expectExit(cli.ExitFailure, "list", "archive", "nope")
}
