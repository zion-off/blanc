package brief_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/zion-off/blanc/plugins/claude-code/internal/brief"
	"github.com/zion-off/blanc/plugins/claude-code/internal/notice"
	"github.com/zion-off/blanc/plugins/claude-code/internal/protocol"
)

func newRenderer(t *testing.T, overrides fstest.MapFS) *brief.Renderer {
	t.Helper()
	renderer, err := brief.NewRenderer(overrides, 100)
	if err != nil {
		t.Fatal(err)
	}
	return renderer
}

func itemNotice(kind notice.Kind) notice.Notice {
	return notice.Notice{
		Kind: kind, Target: "abc", Identity: "claude:abc", RecordKind: protocol.KindItem, ChangedBy: "user",
		Record: protocol.Record{ID: 12, Title: "Write the report", Status: "todo", Notes: "Cover Q3", Assignee: "claude:abc"},
	}
}

func TestRender_AssignedItemTellsTheSessionWhoItIsAndHowToReport(t *testing.T) {
	got, err := newRenderer(t, nil).Render(itemNotice(notice.Assigned))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"blanc assigned you item 12: Write the report",
		"Status: todo",
		"Notes:\nCover Q3",
		"Your identity in blanc is claude:abc.",
		"does not send it back:\n\n  blanc item show 12\n  blanc item edit 12 --author claude:abc ...\n\nRun `blanc status ls`",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("message lacks %q:\n%s", want, got)
		}
	}
}

func TestRender_AssignedListPointsAtTheItemsOfTheList(t *testing.T) {
	n := itemNotice(notice.Assigned)
	n.RecordKind = protocol.KindList
	n.Record = protocol.Record{ID: 3, Name: "Work", Assignee: "claude:abc"}
	got, err := newRenderer(t, nil).Render(n)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"assigned you list 3: Work", "does not send it back:\n\n  blanc item ls 3\n  blanc list edit 3 --author claude:abc ..."} {
		if !strings.Contains(got, want) {
			t.Errorf("message lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "Status:") {
		t.Errorf("a list has no status:\n%s", got)
	}
}

func TestRender_ChangedListsEachChangeWithItsBeforeAndAfter(t *testing.T) {
	n := itemNotice(notice.Changed)
	n.Fields = []string{"status", "rank", "notes", "meta"}
	n.Previous = &protocol.Record{ID: 12, Title: "Write the report", Status: "todo", Notes: "", Meta: map[string]string{"a": "1"}}
	n.Record.Status = "in-progress"
	n.Record.Meta = map[string]string{"b": "2", "a": "1"}
	got, err := newRenderer(t, nil).Render(n)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`item 12 ("Write the report") was changed by user:`,
		"- status: todo -> in-progress",
		"- position\n",
		"- notes: (empty) -> Cover Q3",
		"- meta: a=1 -> a=1, b=2",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("message lacks %q:\n%s", want, got)
		}
	}
}

func TestRender_UnassignedNamesWhoTookItOver(t *testing.T) {
	n := itemNotice(notice.Unassigned)
	n.NewAssignee = "claude:def"
	got, err := newRenderer(t, nil).Render(n)
	if err != nil {
		t.Fatal(err)
	}
	if want := `item 12 ("Write the report") is no longer assigned to you. user reassigned it to claude:def.`; got != want {
		t.Errorf("message = %q", got)
	}
}

func TestRender_DeletedAndUnassignedWithoutANewAssignee(t *testing.T) {
	renderer := newRenderer(t, nil)
	deleted, err := renderer.Render(itemNotice(notice.Deleted))
	if err != nil || deleted != `item 12 ("Write the report") was deleted by user.` {
		t.Errorf("deleted = %q, %v", deleted, err)
	}
	unassigned, err := renderer.Render(itemNotice(notice.Unassigned))
	if err != nil || unassigned != `item 12 ("Write the report") is no longer assigned to you. user reassigned it.` {
		t.Errorf("unassigned = %q, %v", unassigned, err)
	}
}

func TestRender_LongNotesAreCut(t *testing.T) {
	n := itemNotice(notice.Assigned)
	n.Record.Notes = strings.Repeat("n", 500)
	got, err := newRenderer(t, nil).Render(n)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(got, "n") > 200 || !strings.Contains(got, "…") {
		t.Errorf("notes were not cut:\n%s", got)
	}
}

func TestRender_AnOverrideReplacesTheBuiltInTemplate(t *testing.T) {
	overrides := fstest.MapFS{"deleted.tmpl": {Data: []byte("gone: {{.Title}}\n")}}
	got, err := newRenderer(t, overrides).Render(itemNotice(notice.Deleted))
	if err != nil || got != "gone: Write the report" {
		t.Errorf("message = %q, %v", got, err)
	}
	other, err := newRenderer(t, overrides).Render(itemNotice(notice.Unassigned))
	if err != nil || !strings.Contains(other, "no longer assigned") {
		t.Errorf("an untouched template changed: %q, %v", other, err)
	}
}

func TestNewRenderer_ABrokenOverrideNamesTheFile(t *testing.T) {
	_, err := brief.NewRenderer(fstest.MapFS{"deleted.tmpl": {Data: []byte("{{.Nope")}}, 100)
	if err == nil || !strings.Contains(err.Error(), "deleted.tmpl") {
		t.Errorf("error = %v", err)
	}
}

func TestRender_AnOverrideUsingAnUnknownFieldFailsToRender(t *testing.T) {
	renderer := newRenderer(t, fstest.MapFS{"deleted.tmpl": {Data: []byte("{{.Nope}}")}})
	if _, err := renderer.Render(itemNotice(notice.Deleted)); err == nil {
		t.Error("expected an error")
	}
}
