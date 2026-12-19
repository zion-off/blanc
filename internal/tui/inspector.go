package tui

import (
	"slices"
	"strings"

	"github.com/zion-off/blanc/internal/domain"
)

const (
	inspectorMaxTitle = 5
	inspectorLabelW   = 11
)

func (v *cardView) editHint() string {
	pair := func(kind actionKind, label string) string {
		if key := v.keys.label(kind); key != "" {
			return key + " " + label
		}
		return ""
	}
	var parts []string
	for _, p := range []string{
		pair(actEditTitle, "title"), pair(actEditNotes, "notes"), pair(actStatus, "status"), pair(actAssign, "assign"),
	} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return "Edit: " + strings.Join(parts, " · ")
}

type inspectorRow struct {
	label string
	value string
}

func authorshipRows(it domain.Item) []inspectorRow {
	var rows []inspectorRow
	if !it.CreatedBy.IsZero() {
		rows = append(rows, inspectorRow{"created by", it.CreatedBy.String()})
	}
	if !it.UpdatedBy.IsZero() {
		rows = append(rows, inspectorRow{"updated by", it.UpdatedBy.String()})
	}
	return rows
}

func metadataRows(meta domain.Meta) []inspectorRow {
	rows := make([]inspectorRow, 0, len(meta))
	for _, key := range meta.Keys() {
		rows = append(rows, inspectorRow{key, meta[key]})
	}
	return rows
}

func (v *cardView) inspectorLines(n int) []string {
	t := v.t
	width := inspectorWide - 1
	cw := width - 4
	var rows []string
	statusRow := -1
	blank := func() { rows = append(rows, "") }
	add := func(build func(l *ln)) {
		var l ln
		l.pad(t, t.card, 2)
		build(&l)
		l.fillTo(t, t.card, width-2)
		l.pad(t, t.card, 2)
		rows = append(rows, l.String())
	}
	it, ok := v.c.selected()
	if !ok {
		add(func(l *ln) { l.put(t, t.dim, t.card, 0, "Nothing selected.") })
	} else {
		st := v.statuses.get(it.Status)
		title := wrapText(it.Title, cw)
		for _, line := range title[:min(len(title), inspectorMaxTitle)] {
			add(func(l *ln) { l.put(t, t.text, t.card, attrBold, line) })
		}
		blank()
		kv := func(label string, value func(l *ln)) {
			add(func(l *ln) {
				l.put(t, t.dim, t.card, 0, fit(strings.ToUpper(label), inspectorLabelW))
				value(l)
			})
		}
		plain := func(value string) func(l *ln) {
			return func(l *ln) { l.put(t, t.text, t.card, 0, fit(value, cw-inspectorLabelW)) }
		}
		statusRow = len(rows)
		hovered := v.hover.kind == hitInspectorStatus && v.hover.list == v.c.list.ID
		sfg, sa := t.hoverText(t.statusColor(st), hovered)
		kv("status", func(l *ln) { l.put(t, sfg, t.card, sa, fit(st.Name+" ▾", cw-inspectorLabelW)) })
		who := "unassigned"
		if it.Assignee != "" {
			who = "@" + it.Assignee
		}
		kv("assignee", plain(who))
		kv("updated", func(l *ln) { l.put(t, t.text, t.card, 0, updatedLabel(v.now, it.UpdatedAt)) })
		kv("list", plain(v.c.list.Name))
		for _, row := range slices.Concat(authorshipRows(it), metadataRows(it.Meta)) {
			kv(row.label, plain(row.value))
		}
		blank()
		add(func(l *ln) { l.put(t, t.line, t.card, 0, strings.Repeat("─", cw)) })
		if strings.TrimSpace(it.Notes) == "" {
			add(func(l *ln) { l.put(t, t.dim, t.card, 0, "No notes.") })
		}
		for _, line := range wrapText(it.Notes, cw) {
			if strings.TrimSpace(it.Notes) == "" {
				break
			}
			add(func(l *ln) { l.put(t, t.text, t.card, 0, line) })
		}
		blank()
		for _, line := range wrapText(v.editHint(), cw) {
			add(func(l *ln) { l.put(t, t.dim, t.card, 0, line) })
		}
	}
	if statusRow >= 0 && statusRow < n {
		x := v.panelWidth() + 1 + 2 + inspectorLabelW
		v.late = append(v.late, lateHit{rect{x, cardBodyTop + statusRow, cw - inspectorLabelW, 1}, hitTarget{kind: hitInspectorStatus, list: v.c.list.ID, item: it.ID}})
	}
	out := make([]string, n)
	for i := range out {
		if i < len(rows) && rows[i] != "" {
			out[i] = rows[i]
			continue
		}
		var l ln
		l.pad(t, t.card, width)
		out[i] = l.String()
	}
	return out
}
