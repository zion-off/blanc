package tui

import (
	"image/color"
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
		pair(actEditTitle, "title"), pair(actEditNotes, "notes"), pair(actStatus, "status"), pair(actAssign, "assign"), pair(actEditMeta, "meta"),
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

const inspectorPadX = 2

type paneHit struct {
	row, x, w int
	target    hitTarget
}

type inspectorPane struct {
	v          *cardView
	visible    int
	item       int64
	t          *theme
	rows       []string
	hits       []paneHit
	revealFrom int
	revealTo   int
}

func newInspectorPane(v *cardView, visible int) *inspectorPane {
	return &inspectorPane{v: v, t: v.t, visible: visible, revealFrom: -1, revealTo: -1}
}

func (p *inspectorPane) width() int { return p.v.inspectorW - 1 }

func (p *inspectorPane) contentW() int { return p.width() - 2*inspectorPadX }

func (p *inspectorPane) valueW() int { return p.contentW() - inspectorLabelW }

func (p *inspectorPane) row(build func(l *ln)) int {
	var l ln
	l.pad(p.t, p.t.card, inspectorPadX)
	build(&l)
	l.fillTo(p.t, p.t.card, p.width()-inspectorPadX)
	l.pad(p.t, p.t.card, inspectorPadX)
	p.rows = append(p.rows, l.String())
	return len(p.rows) - 1
}

func (p *inspectorPane) blank() { p.rows = append(p.rows, "") }

func (p *inspectorPane) text(fg color.Color, a attr, s string) int {
	return p.row(func(l *ln) { l.put(p.t, fg, p.t.card, a, s) })
}

func (p *inspectorPane) hit(row, x, w int, target hitTarget) {
	p.hits = append(p.hits, paneHit{row: row, x: x, w: w, target: target})
}

func labelCell(label string) string {
	return fit(strings.ToUpper(label), inspectorLabelW-1) + " "
}

func (p *inspectorPane) kv(label string, value func(l *ln)) int {
	return p.row(func(l *ln) {
		l.put(p.t, p.t.dim, p.t.card, 0, labelCell(label))
		value(l)
	})
}

func (p *inspectorPane) plain(label, value string) int {
	return p.kv(label, func(l *ln) { l.put(p.t, p.t.text, p.t.card, 0, fit(value, p.valueW())) })
}

func (p *inspectorPane) build() {
	it, ok := p.v.c.selected()
	if !ok {
		p.text(p.t.dim, 0, "Nothing selected.")
		return
	}
	p.item = it.ID
	p.title(it)
	p.blank()
	p.fields(it)
	p.blank()
	p.text(p.t.line, 0, strings.Repeat("─", p.contentW()))
	p.notes(it)
	p.blank()
	p.meta(it)
	p.blank()
	for _, line := range wrapText(p.v.editHint(), p.contentW()) {
		p.text(p.t.dim, 0, line)
	}
}

func (p *inspectorPane) target(kind hitKind, it domain.Item) hitTarget {
	return hitTarget{kind: kind, list: p.v.c.list.ID, item: it.ID}
}

func (p *inspectorPane) targetAt(kind hitKind, it domain.Item, index int) hitTarget {
	t := p.target(kind, it)
	t.index = index
	return t
}

func (p *inspectorPane) editing(it domain.Item, kind fieldKind, key string) bool {
	return p.v.editor.editing(editTarget{p.v.c.list.ID, it.ID}, kind, key)
}

func (p *inspectorPane) hovered(kind hitKind) bool {
	return p.v.hover.kind == kind && p.v.hover.list == p.v.c.list.ID
}

func (p *inspectorPane) hoveredAt(kind hitKind, index int) bool {
	return p.hovered(kind) && p.v.hover.index == index
}

func (p *inspectorPane) editor(it domain.Item, label string) {
	indent := 0
	if label != "" {
		indent = inspectorLabelW
	}
	b := p.v.editor.block(p.contentW()-indent, max(1, p.visible-1))
	editor := p.target(hitInspectorEditor, it)
	start := len(p.rows)
	for i, line := range b.lines {
		row := p.row(func(l *ln) {
			if i == 0 && label != "" {
				l.put(p.t, p.t.dim, p.t.card, 0, label)
			}
			l.pad(p.t, p.t.card, indent-l.w)
			l.raw(line)
		})
		p.hit(row, indent, p.contentW()-indent, editor)
	}
	p.errorRows(b.err, indent)
	p.suggestions(it, indent)
	p.reveal(start+b.cursor, len(p.rows)-1)
}

func (p *inspectorPane) suggestions(it domain.Item, indent int) {
	hover := noHover
	if p.hovered(hitInspectorSuggestion) {
		hover = p.v.hover.index
	}
	lines, first, picks := p.v.editor.menuLines(p.contentW()-indent, p.visible-2, hover)
	for i, line := range lines {
		row := p.row(func(l *ln) {
			l.pad(p.t, p.t.card, indent)
			l.raw(line)
		})
		if i < picks {
			p.hit(row, indent, p.contentW()-indent, p.targetAt(hitInspectorSuggestion, it, first+i))
		}
	}
}

func (p *inspectorPane) errorRows(message string, indent int) {
	if message == "" {
		return
	}
	for _, line := range wrapText(message, p.contentW()-indent) {
		p.row(func(l *ln) {
			l.pad(p.t, p.t.card, indent)
			l.put(p.t, p.t.blocked, p.t.card, 0, line)
		})
	}
}

func (p *inspectorPane) reveal(from, to int) { p.revealFrom, p.revealTo = from, to }

func (p *inspectorPane) offset(n int) int {
	return p.v.c.inspector.resolve(p.item, len(p.rows), n, p.revealFrom, p.revealTo)
}

func (p *inspectorPane) title(it domain.Item) {
	if p.editing(it, fieldTitle, "") {
		p.editor(it, "")
		return
	}
	fg, a := p.t.hoverText(p.t.text, p.hovered(hitInspectorTitle))
	lines := wrapText(it.Title, p.contentW())
	for _, line := range lines[:min(len(lines), inspectorMaxTitle)] {
		row := p.text(fg, attrBold|a, line)
		p.hit(row, 0, p.contentW(), p.target(hitInspectorTitle, it))
	}
}

func (p *inspectorPane) assignee(it domain.Item) {
	if p.editing(it, fieldAssignee, "") {
		p.editor(it, labelCell("assignee"))
		return
	}
	who := unassignedLabel
	if it.Assignee != "" {
		who = "@" + it.Assignee
	}
	fg, a := p.t.hoverText(p.t.text, p.hovered(hitInspectorAssignee))
	row := p.kv("assignee", func(l *ln) { l.put(p.t, fg, p.t.card, a, fit(who, p.valueW())) })
	p.hit(row, inspectorLabelW, p.valueW(), p.target(hitInspectorAssignee, it))
}

func (p *inspectorPane) fields(it domain.Item) {
	t, v := p.t, p.v
	st := v.statuses.get(it.Status)
	hovered := v.hover.kind == hitInspectorStatus && v.hover.list == v.c.list.ID
	sfg, sa := t.hoverText(t.statusColor(st), hovered)
	row := p.kv("status", func(l *ln) { l.put(t, sfg, t.card, sa, fit(st.Name, p.valueW())) })
	p.hit(row, inspectorLabelW, p.valueW(), p.target(hitInspectorStatus, it))
	p.assignee(it)
	p.kv("updated", func(l *ln) { l.put(t, t.text, t.card, 0, updatedLabel(v.now, it.UpdatedAt)) })
	p.plain("list", v.c.list.Name)
	for _, r := range authorshipRows(it) {
		p.plain(r.label, r.value)
	}
}

func (p *inspectorPane) notes(it domain.Item) {
	if p.editing(it, fieldNotes, "") {
		p.editor(it, "")
		return
	}
	fg, a := p.t.hoverText(p.t.text, p.hovered(hitInspectorNotes))
	lines := wrapText(it.Notes, p.contentW())
	if strings.TrimSpace(it.Notes) == "" {
		fg, a = p.t.hoverText(p.t.dim, p.hovered(hitInspectorNotes))
		lines = []string{"No notes."}
	}
	for _, line := range lines {
		row := p.text(fg, a, line)
		p.hit(row, 0, p.contentW(), p.target(hitInspectorNotes, it))
	}
}

func (p *inspectorPane) emit(n, offset int) {
	origin := p.v.panelWidth() + 1 + inspectorPadX
	for _, h := range p.hits {
		if row := h.row - offset; row >= 0 && row < n {
			p.v.late = append(p.v.late, lateHit{rect{origin + h.x, cardBodyTop + row, h.w, 1}, h.target})
		}
	}
}

func (p *inspectorPane) lines(n, offset int) []string {
	out := make([]string, n)
	for i := range out {
		if idx := offset + i; idx < len(p.rows) && p.rows[idx] != "" {
			out[i] = p.rows[idx]
			continue
		}
		var l ln
		l.pad(p.t, p.t.card, p.width())
		out[i] = l.String()
	}
	return out
}

func (v *cardView) inspectorLines(n int) []string {
	p := newInspectorPane(v, n)
	p.build()
	offset := p.offset(n)
	p.emit(n, offset)
	return p.lines(n, offset)
}
