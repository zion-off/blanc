package brief

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/zion-off/blanc/plugins/claude-code/internal/notice"
	"github.com/zion-off/blanc/plugins/claude-code/internal/protocol"
	"github.com/zion-off/blanc/plugins/claude-code/internal/text"
)

const (
	emptyValue = "(empty)"
	valueLimit = 300
	titleLimit = 200
	fieldRank  = "rank"
	fieldPlace = "position"
)

type Change struct {
	Field  string
	Before string
	After  string
	Shown  bool
}

type View struct {
	Kind        string
	ID          int64
	Title       string
	Status      string
	Notes       string
	Author      string
	ChangedBy   string
	NewAssignee string
	Changes     []Change
}

func newView(n notice.Notice, maxNotes int) View {
	title := n.Record.Title
	if n.RecordKind == protocol.KindList {
		title = n.Record.Name
	}
	return View{
		Kind:        string(n.RecordKind),
		ID:          n.Record.ID,
		Title:       text.OneLine(title, titleLimit),
		Status:      n.Record.Status,
		Notes:       text.Truncate(n.Record.Notes, maxNotes),
		Author:      n.Identity,
		ChangedBy:   n.ChangedBy,
		NewAssignee: n.NewAssignee,
		Changes:     changes(n),
	}
}

func changes(n notice.Notice) []Change {
	var out []Change
	for _, field := range n.Fields {
		out = append(out, describe(field, n.Previous, &n.Record))
	}
	return out
}

func describe(field string, before, after *protocol.Record) Change {
	if field == fieldRank {
		return Change{Field: fieldPlace}
	}
	if before == nil {
		return Change{Field: field}
	}
	return Change{Field: field, Before: value(field, before), After: value(field, after), Shown: true}
}

func value(field string, record *protocol.Record) string {
	var raw string
	switch field {
	case "title":
		raw = record.Title
	case "name":
		raw = record.Name
	case "notes":
		raw = record.Notes
	case "status":
		raw = record.Status
	case "assignee":
		raw = record.Assignee
	case "list_id":
		raw = fmt.Sprint(record.ListID)
	case "archived":
		raw = fmt.Sprint(record.Archived)
	case "meta":
		raw = formatMeta(record.Meta)
	}
	if raw == "" {
		return emptyValue
	}
	return text.OneLine(raw, valueLimit)
}

func formatMeta(meta map[string]string) string {
	keys := slices.Sorted(maps.Keys(meta))
	pairs := make([]string, len(keys))
	for i, key := range keys {
		pairs[i] = key + "=" + meta[key]
	}
	return strings.Join(pairs, ", ")
}
