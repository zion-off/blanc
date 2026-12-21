package tui

import (
	"image/color"
	"strings"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

const (
	inspectorMaxTitle  = 5
	inspectorNotesRows = 8
	inspectorLabelW    = 11
	inspectorMinBody   = 12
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

const noNotesLabel = "No notes."

func assigneeText(it domain.Item) string {
	if it.Assignee == "" {
		return unassignedLabel
	}
	return "@" + it.Assignee
}

func detailRows(it domain.Item, list string, now time.Time) []inspectorRow {
	rows := []inspectorRow{{"updated", updatedLabel(now, it.UpdatedAt)}, {"list", list}}
	return append(rows, authorshipRows(it)...)
}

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
	hint       []string
	pinned     bool
}

func newInspectorPane(v *cardView, rows int) *inspectorPane {
	p := &inspectorPane{v: v, t: v.t, revealFrom: -1, revealTo: -1}
	p.hint = wrapText(v.editHint(), p.contentW())
	p.pinned = rows >= inspectorMinBody+len(p.hint)+1
	p.visible = rows - p.hintRows()
	return p
}

func (p *inspectorPane) hintRows() int {
	if !p.pinned {
		return 0
	}
	return len(p.hint) + 1
}

func (p *inspectorPane) width() int { return p.v.inspectorW - 1 }

func (p *inspectorPane) contentW() int { return p.width() - 2*inspectorPadX }

func (p *inspectorPane) valueW() int { return p.contentW() - inspectorLabelW }

func (p *inspectorPane) styled(build func(l *ln)) string {
	var l ln
	l.pad(p.t, p.t.card, inspectorPadX)
	build(&l)
	l.fillTo(p.t, p.t.card, p.width()-inspectorPadX)
	l.pad(p.t, p.t.card, inspectorPadX)
	return l.String()
}

func (p *inspectorPane) row(build func(l *ln)) int {
	p.rows = append(p.rows, p.styled(build))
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
	if !p.pinned {
		p.blank()
		for _, line := range p.hint {
			p.text(p.t.dim, 0, line)
		}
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
	limits := rowLimits{ceiling: max(1, p.visible-1), room: max(1, p.visible-len(p.rows)-1)}
	b := p.v.editor.block(p.contentW()-indent, limits)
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
	p.suggestions(it, indent)
	p.noteRows(b.notes, b.noteFg, indent)
	p.reveal(start+b.cursor, len(p.rows)-1)
}

func (p *inspectorPane) suggestions(it domain.Item, indent int) {
	lines, first, picks := p.v.editor.menuLines(p.contentW()-indent, p.visible-2)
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

func (p *inspectorPane) noteRows(lines []string, fg color.Color, indent int) {
	if len(lines) == 0 {
		return
	}
	p.blank()
	for _, line := range lines {
		p.row(func(l *ln) {
			l.pad(p.t, p.t.card, indent)
			l.put(p.t, fg, p.t.card, 0, line)
		})
	}
	p.blank()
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
	who := assigneeText(it)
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
	for _, r := range detailRows(it, v.c.list.Name, v.now) {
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
		lines = []string{noNotesLabel}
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

func (p *inspectorPane) blankLine() string {
	var l ln
	l.pad(p.t, p.t.card, p.width())
	return l.String()
}

func (p *inspectorPane) lines(offset int) []string {
	out := make([]string, 0, p.visible+len(p.hint)+1)
	for i := range p.visible {
		if idx := offset + i; idx < len(p.rows) && p.rows[idx] != "" {
			out = append(out, p.rows[idx])
			continue
		}
		out = append(out, p.blankLine())
	}
	if !p.pinned {
		return out
	}
	out = append(out, p.blankLine())
	for _, line := range p.hint {
		out = append(out, p.styled(func(l *ln) { l.put(p.t, p.t.dim, p.t.card, 0, line) }))
	}
	return out
}

func (v *cardView) inspectorLines(n int) []string {
	p := newInspectorPane(v, n)
	p.build()
	offset := p.offset(p.visible)
	p.emit(p.visible, offset)
	return p.lines(offset)
}
