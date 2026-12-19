package notice

import (
	"strings"

	"github.com/zion-off/blanc/plugins/claude-code/internal/protocol"
)

type Kind string

const (
	Assigned   Kind = "assigned"
	Unassigned Kind = "unassigned"
	Changed    Kind = "changed"
	Deleted    Kind = "deleted"
)

type Notice struct {
	Kind        Kind
	Target      string
	Identity    string
	RecordKind  protocol.Kind
	Namespace   string
	Record      protocol.Record
	Previous    *protocol.Record
	ChangedBy   string
	Fields      []string
	EventName   string
	NewAssignee string
}

func Classify(e protocol.Event) []Notice {
	if e.Name == "item.status_changed" {
		return nil
	}
	kind, record, previous := subject(e)
	if record == nil {
		return nil
	}
	base := Notice{
		RecordKind: kind, Record: *record, Previous: previous,
		ChangedBy: e.Author, Fields: e.Changed, EventName: e.Name,
	}
	switch {
	case strings.HasSuffix(e.Name, ".created"):
		return only(e.AssigneeID, base, Assigned, record.Assignee)
	case strings.HasSuffix(e.Name, ".deleted"):
		return only(e.AssigneeID, base, Deleted, record.Assignee)
	}
	return updated(e, base)
}

func updated(e protocol.Event, base Notice) []Notice {
	var notices []Notice
	if e.BeforeAssigneeID != "" && e.BeforeAssigneeID != e.AssigneeID {
		leaving := base
		leaving.NewAssignee = base.Record.Assignee
		identity := ""
		if base.Previous != nil {
			identity = base.Previous.Assignee
		}
		notices = append(notices, with(leaving, Unassigned, e.BeforeAssigneeID, identity))
	}
	switch {
	case e.AssigneeID == "":
	case e.AssigneeID != e.BeforeAssigneeID:
		notices = append(notices, with(base, Assigned, e.AssigneeID, base.Record.Assignee))
	case len(e.Changed) > 0:
		notices = append(notices, with(base, Changed, e.AssigneeID, base.Record.Assignee))
	}
	return notices
}

func only(target string, base Notice, kind Kind, identity string) []Notice {
	if target == "" {
		return nil
	}
	return []Notice{with(base, kind, target, identity)}
}

func with(base Notice, kind Kind, target, identity string) Notice {
	base.Kind, base.Target, base.Identity = kind, target, identity
	base.Namespace = strings.TrimSuffix(identity, target)
	return base
}

func (n Notice) WithSession(id string) Notice {
	n.Target = id
	n.Identity = n.Namespace + id
	return n
}

func subject(e protocol.Event) (protocol.Kind, *protocol.Record, *protocol.Record) {
	var previous *protocol.Record
	if e.Item != nil {
		if e.Before != nil {
			previous = e.Before.Item
		}
		return protocol.KindItem, e.Item, previous
	}
	if e.List != nil && e.Before != nil {
		previous = e.Before.List
	}
	return protocol.KindList, e.List, previous
}
