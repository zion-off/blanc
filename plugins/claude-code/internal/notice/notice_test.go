package notice_test

import (
	"testing"

	"github.com/zion-off/blanc/plugins/claude-code/internal/notice"
	"github.com/zion-off/blanc/plugins/claude-code/internal/protocol"
)

func item(assignee string) *protocol.Record {
	return &protocol.Record{ID: 12, Title: "Write the report", Assignee: assignee}
}

func update(after, before string, afterID, beforeID string, changed ...string) protocol.Event {
	return protocol.Event{
		Name: "item.updated", Author: "user", Item: item(after), Before: &protocol.Before{Item: item(before)},
		Changed: changed, AssigneeID: afterID, BeforeAssigneeID: beforeID,
	}
}

type want struct {
	kind     notice.Kind
	target   string
	identity string
}

func TestClassify(t *testing.T) {
	tests := []struct {
		name  string
		event protocol.Event
		want  []want
	}{
		{"assigning an item", update("claude:abc", "", "abc", "", "assignee"), []want{{notice.Assigned, "abc", "claude:abc"}}},
		{"an edit while assigned", update("claude:abc", "claude:abc", "abc", "abc", "title"), []want{{notice.Changed, "abc", "claude:abc"}}},
		{"unassigning", update("", "claude:abc", "", "abc", "assignee"), []want{{notice.Unassigned, "abc", "claude:abc"}}},
		{"handing over between sessions", update("claude:def", "claude:abc", "def", "abc", "assignee"), []want{
			{notice.Unassigned, "abc", "claude:abc"},
			{notice.Assigned, "def", "claude:def"},
		}},
		{"an assigned item being created", protocol.Event{Name: "item.created", Item: item("claude:abc"), AssigneeID: "abc"}, []want{{notice.Assigned, "abc", "claude:abc"}}},
		{"an assigned item being deleted", protocol.Event{Name: "item.deleted", Item: item("claude:abc"), AssigneeID: "abc"}, []want{{notice.Deleted, "abc", "claude:abc"}}},
		{"a move", protocol.Event{Name: "item.moved", Item: item("claude:abc"), Before: &protocol.Before{Item: item("claude:abc")}, Changed: []string{"rank"}, AssigneeID: "abc", BeforeAssigneeID: "abc"}, []want{{notice.Changed, "abc", "claude:abc"}}},
		{"a list being archived", protocol.Event{Name: "list.archived", List: &protocol.Record{ID: 3, Name: "Work", Assignee: "claude:abc"}, Before: &protocol.Before{List: &protocol.Record{ID: 3, Name: "Work", Assignee: "claude:abc"}}, Changed: []string{"archived"}, AssigneeID: "abc", BeforeAssigneeID: "abc"}, []want{{notice.Changed, "abc", "claude:abc"}}},
		{"the second event of a status change", protocol.Event{Name: "item.status_changed", Item: item("claude:abc"), Changed: []string{"status"}, AssigneeID: "abc", BeforeAssigneeID: "abc"}, nil},
		{"a record nobody here owns", update("", "", "", "", "title"), nil},
		{"an update that changes nothing", update("claude:abc", "claude:abc", "abc", "abc"), nil},
		{"an event without a record", protocol.Event{Name: "status.created"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := notice.Classify(tt.event)
			if len(got) != len(tt.want) {
				t.Fatalf("notices = %+v, want %d", got, len(tt.want))
			}
			for i, w := range tt.want {
				if got[i].Kind != w.kind || got[i].Target != w.target || got[i].Identity != w.identity {
					t.Errorf("notice %d = %s %s %s, want %+v", i, got[i].Kind, got[i].Target, got[i].Identity, w)
				}
			}
		})
	}
}

func TestClassify_UnassigningNamesTheNewAssignee(t *testing.T) {
	got := notice.Classify(update("claude:def", "claude:abc", "def", "abc", "assignee"))
	if got[0].NewAssignee != "claude:def" || got[0].ChangedBy != "user" || got[0].RecordKind != protocol.KindItem {
		t.Errorf("notice = %+v", got[0])
	}
}

func TestClassify_AListEventIsAListNotice(t *testing.T) {
	list := &protocol.Record{ID: 3, Name: "Work", Assignee: "claude:abc"}
	got := notice.Classify(protocol.Event{Name: "list.created", List: list, AssigneeID: "abc"})
	if len(got) != 1 || got[0].RecordKind != protocol.KindList || got[0].Record.Name != "Work" {
		t.Errorf("notices = %+v", got)
	}
}

func TestWithSession_ReplacesTheIdentityInsideTheOwnersNamespace(t *testing.T) {
	got := notice.Classify(update("claude:new", "", "new", "", "assignee"))[0]
	if got.Namespace != "claude:" {
		t.Fatalf("namespace = %q", got.Namespace)
	}
	started := got.WithSession("abc-123")
	if started.Target != "abc-123" || started.Identity != "claude:abc-123" {
		t.Errorf("notice = %+v", started)
	}
}

func TestWithSession_AnIdThatEndsInNewIsNotMangled(t *testing.T) {
	got := notice.Classify(update("claude:brand-new", "", "brand-new", "", "assignee"))[0]
	if got.Namespace != "claude:" || got.WithSession("x").Identity != "claude:x" {
		t.Errorf("notice = %+v", got)
	}
}
