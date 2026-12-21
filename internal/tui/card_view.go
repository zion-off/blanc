package tui

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/zion-off/blanc/internal/domain"
)

type cardView struct {
	t          *theme
	c          *card
	rect       rect
	number     int
	focused    bool
	maxed      bool
	inspectorW int
	hover      hitTarget
	statuses   *statusBook
	marks      *markBoard
	offers     func(assignee string) bool
	keys       *keymap
	editor     *inlineEditor
	activity   *activityClock
	last       time.Time
	drag       dragState
	lift       lift
	shown      []shownRow
	now        time.Time
	emit       emitter
	late       []lateHit
}

type lateHit struct {
	area   rect
	target hitTarget
}

func (v *cardView) panelWidth() int { return v.rect.w - v.inspectorW }

func (v *cardView) hasInspector() bool { return v.inspectorW > 0 }

func (v *cardView) dividerHot() bool {
	if v.drag.resizingInspector() {
		return v.drag.list == v.c.list.ID
	}
	return v.hover.kind == hitInspectorDivider && v.hover.list == v.c.list.ID
}

func (v *cardView) divider() string {
	if v.dividerHot() {
		return v.t.paint(v.t.accent, v.t.card, attrBold, "┃")
	}
	return v.t.paint(v.t.line, v.t.card, 0, "│")
}

func (v *cardView) blankInspector() string {
	var side ln
	side.pad(v.t, v.t.card, v.inspectorW-1)
	return v.divider() + side.String()
}

func (v *cardView) bodyRows() int { return max(0, v.rect.h-cardChrome) }

func (v *cardView) shownRows() []shownRow {
	if v.shown == nil {
		v.shown = v.lift.arrange(v.c)
	}
	return v.shown
}

func (v *cardView) itemDropTarget() bool {
	return v.lift.active() && v.drag.overList == v.c.list.ID && v.drag.list != v.c.list.ID
}

func (v *cardView) headerBackground() color.Color {
	if v.itemDropTarget() {
		return v.t.fillOnCard
	}
	return v.t.card
}

func (v *cardView) nameColor() color.Color {
	switch {
	case v.drag.draggingCard() && v.drag.list == v.c.list.ID:
		return v.t.faint
	case v.focused:
		return v.t.accentText
	}
	return v.t.text
}

func (v *cardView) lines() []string {
	out := make([]string, 0, v.rect.h)
	out = append(out, v.blankRows(cardPadY)...)
	out = append(out, v.frame(v.headerLine()+v.headerSide()))
	out = append(out, v.blankRows(cardHeaderGap)...)
	rows := v.bodyRows()
	body := v.rowLines(rows)
	footer := v.footerLine()
	var side []string
	if v.hasInspector() {
		side = v.inspectorLines(rows + 1)
	}
	for i := range rows {
		out = append(out, v.bodyLine(body[i], side, i))
	}
	out = append(out, v.bodyLine(footer, side, rows))
	out = append(out, v.blankRows(cardPadY)...)
	v.emitHits()
	return out
}

func (v *cardView) frame(content string) string {
	if !v.drag.draggingCard() || v.drag.dropCard != v.c.list.ID {
		return content
	}
	marker := v.t.paint(v.t.accent, v.t.bg, 0, "┃")
	if v.drag.dropAfter {
		return ansi.Truncate(content, v.rect.w-1, "") + marker
	}
	return marker + ansi.TruncateLeft(content, 1, "")
}

func (v *cardView) blankRows(n int) []string {
	t := v.t
	var blank ln
	blank.pad(t, t.card, v.panelWidth())
	line := blank.String()
	if v.hasInspector() {
		line += v.blankInspector()
	}
	rows := make([]string, n)
	for i := range rows {
		rows[i] = v.frame(line)
	}
	return rows
}

func (v *cardView) bodyLine(left ln, side []string, row int) string {
	content := left.String()
	if side != nil {
		content += v.divider() + side[row]
	}
	return v.frame(content)
}

func (v *cardView) headerSide() string {
	if !v.hasInspector() {
		return ""
	}
	return v.blankInspector()
}

func (v *cardView) inner(build func(l *ln, cw int)) ln {
	return v.innerOn(v.t.card, build)
}

func (v *cardView) innerOn(bg color.Color, build func(l *ln, cw int)) ln {
	pw := v.panelWidth()
	var l ln
	l.pad(v.t, bg, cardPadX)
	build(&l, pw-cardPadX)
	l.fillTo(v.t, bg, pw)
	return l
}

func (v *cardView) headerHovered() bool {
	h := v.hover
	return h.list == v.c.list.ID && (onHeader(h.kind) || onLight(h.kind))
}

type headerLayout struct {
	num, name, who string
	chip           bool
	mark           savingMark
	nameX, whoX    int
}

func (v *cardView) layoutHeader() headerLayout {
	list := v.c.list
	who := ""
	switch {
	case v.rect.w < headerAssigneeMinWidth:
	case list.Assignee != "":
		who = assigneeTag(list.Assignee)
	case v.headerHovered():
		who = unassignedLabel
	}
	num := itoa(v.number) + " "
	x := cardPadX + v.lightsWidth() + headerLightsGap
	avail := v.panelWidth() - cardPadX - x - textWidth(num)
	mark, gap := savingMark(v.marks.shown(listMark(list.ID))), 0
	if mark {
		gap = pendingGap
		avail -= gap
	}
	name, shown := fitHeader(list.Name, who, avail)
	chip := who != "" && list.Assignee != "" && v.hasActions(list.Assignee) && (v.headerHovered() || v.focused)
	if chip {
		if n, w := fitHeader(list.Name, who, avail-chipWidth); w != "" {
			name, shown = n, w
		} else {
			chip = false
		}
	}
	nameX := x + textWidth(num)
	return headerLayout{num: num, name: name, who: shown, chip: chip, mark: mark, nameX: nameX, whoX: nameX + textWidth(name) + gap + 1}
}

func (v *cardView) headerLine() string {
	t := v.t
	list := v.c.list
	bg := v.headerBackground()
	l := v.innerOn(bg, func(l *ln, cw int) {
		hl := v.layoutHeader()
		put := hl.mark.painter(l, t, bg)
		v.paintLights(put)
		l.pad(t, bg, headerLightsGap)
		put(t.dim, 0, hl.num)
		put(v.nameColor(), attrBold, hl.name)
		if hl.mark {
			l.putPending(t, bg, " "+pendingGlyph)
		}
		if hl.who != "" {
			fg, a := t.hoverText(t.dim, v.hover.kind == hitCardAssignee && v.hover.list == list.ID)
			put(fg, 0, " ")
			put(fg, a, hl.who)
			if hl.chip {
				chipFg, chipAttr := t.hoverText(t.dim, v.hover.kind == hitCardActions && v.hover.list == list.ID)
				put(chipFg, 0, " ")
				put(chipFg, chipAttr, actionsGlyph)
			}
		}
	})
	return l.String()
}

type headerLight struct {
	kind  hitKind
	glyph string
	color func(*theme) color.Color
}

func (v *cardView) lights() []headerLight {
	return []headerLight{
		{hitCardArchive, archiveGlyph, func(t *theme) color.Color { return t.blocked }},
		{hitCardHide, hideGlyph, func(t *theme) color.Color { return t.prog }},
		{hitCardMaximize, maximizeGlyph(v.maxed), func(t *theme) color.Color { return t.closed }},
	}
}

func (v *cardView) lightsWidth() int { return (len(v.lights())-1)*headerLightPitch + 1 }

func (v *cardView) paintLights(put painter) {
	t := v.t
	lit := v.focused || v.headerHovered()
	for i, light := range v.lights() {
		if i > 0 {
			put.pad(headerLightPitch - 1)
		}
		hovered := v.hover.kind == light.kind && v.hover.list == v.c.list.ID
		fg, a, glyph := t.faint, attr(0), headerLightDot
		if lit {
			fg = light.color(t)
		}
		if hovered {
			fg = t.glow(light.color(t))
			if t.noColor() {
				a, glyph = attrReverse, light.glyph
			}
		}
		put(fg, a, glyph)
	}
}

const (
	headerLightDot         = "●"
	archiveGlyph           = "↧"
	hideGlyph              = "−"
	headerAssigneeMinWidth = 34
	headerLightPitch       = 2
	headerLightsGap        = 2
)

func maximizeGlyph(maxed bool) string {
	if maxed {
		return "⤡"
	}
	return "⤢"
}

func fitHeader(name, who string, avail int) (string, string) {
	whoW := 0
	if who != "" {
		whoW = 1 + textWidth(who)
	}
	if textWidth(name)+whoW <= avail {
		return name, who
	}
	over := textWidth(name) + whoW - avail
	if who != "" {
		cut := min(over, whoW)
		if textWidth(who)-cut >= 3 {
			who = fit(who, textWidth(who)-cut)
			over -= cut
		} else {
			over -= whoW
			who = ""
		}
	}
	if over > 0 {
		name = fit(name, max(min(textWidth(name), 8), textWidth(name)-over))
	}
	return strings.TrimRight(name, " "), strings.TrimRight(who, " ")
}

func (v *cardView) rowBackground(sel bool, hovered bool) (bg color.Color, fg color.Color, a attr) {
	t := v.t
	switch {
	case sel && v.focused && !t.noColor():
		return t.accent, t.onAccent, attrBold
	case sel && v.focused:
		return t.card, t.text, attrReverse | attrBold
	case sel && !t.noColor():
		return t.selInactive, t.text, 0
	case sel:
		return t.card, t.text, attrBold
	case hovered:
		return t.hover, t.text, 0
	}
	return t.card, t.text, 0
}

func (v *cardView) liftedBackground() (color.Color, color.Color, attr) {
	t := v.t
	if t.noColor() {
		return t.card, t.text, attrReverse | attrBold
	}
	return t.fillOnCard, t.text, attrBold
}

func (v *cardView) rowLines(n int) []ln {
	t := v.t
	pw := v.panelWidth()
	lines := make([]ln, 0, n)
	shown := v.shownRows()
	if len(shown) == 0 {
		hint := "No items yet."
		if key := v.keys.label(actAddEnd); key != "" {
			hint = "No items yet. Press " + key + " to add one."
		}
		if v.c.query != "" {
			hint = "No items match the filter."
		}
		for i := range n {
			lines = append(lines, v.inner(func(l *ln, cw int) {
				if i == 1 && !v.c.loaded {
					return
				}
				if i == 1 {
					l.put(t, t.dim, t.card, 0, fit(hint, cw-cardPadX))
				}
			}))
		}
		return lines
	}
	for i := range n {
		idx := v.c.vp.offset + i
		if idx >= len(shown) {
			lines = append(lines, v.inner(func(*ln, int) {}))
			continue
		}
		lines = append(lines, v.itemLine(shown[idx], pw))
	}
	return lines
}

const (
	unassignedLabel  = "unassigned"
	assigneeMaxWidth = 10
)

func assigneeTag(name string) string {
	if textWidth(name) <= assigneeMaxWidth {
		return "@" + name
	}
	return "@" + ansi.Truncate(name, assigneeMaxWidth, "") + "…"
}

func (v *cardView) rowHovered(it domain.Item) bool {
	h := v.hover
	if h.item != it.ID || h.list != v.c.list.ID {
		return false
	}
	return onRow(h.kind)
}

const (
	actionsGlyph = "⋯"
	chipWidth    = 2
	chipMinSlot  = 4
)

type rowLayout struct {
	label string
	chip  bool
	mark  savingMark
	geom  rowGeom
}

func (v *cardView) hasActions(assignee string) bool { return v.offers != nil && v.offers(assignee) }

func (v *cardView) layoutRow(it domain.Item, bw int) rowLayout {
	hovered := v.rowHovered(it)
	label := v.assigneeLabel(it, hovered)
	chip := it.Assignee != "" && v.hasActions(it.Assignee) && (hovered || v.focused && it.ID == v.c.cursorID)
	mark := savingMark(v.marks.shown(rowMark(it.ID)))
	statusW := v.statuses.width
	if mark {
		statusW = max(statusW, textWidth(v.statuses.get(it.Status).Name)+pendingGap)
	}
	extra := 0
	if chip {
		extra = chipWidth
	}
	g := planRow(bw, v.rect.w, textWidth(it.Title), textWidth(label)+extra, statusW, v.maxed)
	if chip && g.assignW < chipMinSlot {
		chip = false
		g = planRow(bw, v.rect.w, textWidth(it.Title), textWidth(label), statusW, v.maxed)
	}
	return rowLayout{label: label, chip: chip, mark: mark, geom: g}
}

func (g rowGeom) tagW(chip bool) int {
	if chip {
		return g.assignW - chipWidth
	}
	return g.assignW
}

func (v *cardView) rowCellStyle(onAccent, hovered bool) (color.Color, attr) {
	if onAccent {
		return v.t.onAccent, 0
	}
	return v.t.hoverText(v.t.dim, hovered)
}

func (v *cardView) assigneeLabel(it domain.Item, hovered bool) string {
	switch {
	case it.Assignee != "":
		return assigneeTag(it.Assignee)
	case hovered:
		return unassignedLabel
	}
	return ""
}

func (v *cardView) itemLine(row shownRow, pw int) ln {
	t := v.t
	it := row.item
	st := v.statuses.get(it.Status)
	selected := it.ID == v.c.cursorID && !row.lifted
	h := v.hover
	hovered := v.rowHovered(it)
	bg, fg, a := v.rowBackground(selected, hovered)
	if row.lifted {
		bg, fg, a = v.liftedBackground()
	}
	bw := pw - 2*cardPadX
	layout := v.layoutRow(it, bw)
	assignee, g := layout.label, layout.geom
	onAccent := selected && v.focused && !t.noColor()

	var region ln
	marker := " "
	switch {
	case row.lifted && t.noColor():
		marker = "≡"
	case selected && t.noColor():
		marker = "›"
	}
	region.put(t, t.accentText, bg, 0, marker)

	titleFg, titleAttr := fg, a
	if st.Closed() && !isCancelled(st) && !onAccent {
		titleFg = t.dim
	}
	if isCancelled(st) {
		titleAttr |= attrStrike
	}
	if hovered && t.noColor() {
		titleAttr |= attrUnderline
	}
	put := layout.mark.painter(&region, t, bg)
	put(titleFg, titleAttr, fit(it.Title, g.titleW))
	if g.assignW > 0 {
		assignFg, assignAttr := v.rowCellStyle(onAccent, h.kind == hitRowAssignee && h.item == it.ID)
		put(assignFg, assignAttr, spaces(rowGap)+fit(assignee, g.tagW(layout.chip)))
		if layout.chip {
			chipFg, chipAttr := v.rowCellStyle(onAccent, h.kind == hitRowActions && h.item == it.ID)
			put(chipFg, chipAttr, " "+actionsGlyph)
		}
	}
	next := g.statusX
	if v.maxed {
		next = g.updatedX
	}
	region.pad(t, bg, 1+next-region.w)
	if v.maxed {
		put(t.dim, 0, alignRight(updatedAgo(v.now, it.UpdatedAt), rowUpdatedWidth-1)+" ")
	}
	if g.statusW > 0 {
		stFg, sa := t.statusColor(st), attr(0)
		switch {
		case onAccent:
			stFg = t.onAccent
		case h.kind == hitRowStatus && h.item == it.ID:
			stFg, sa = t.hoverText(stFg, true)
		}
		name := alignRight(st.Name, g.statusW)
		if layout.mark {
			name = st.Name
			region.putPending(t, bg, alignRight(pendingGlyph+" ", g.statusW-textWidth(name)))
		}
		put(stFg, sa, name)
	}
	region.fillTo(t, bg, bw+2)

	var line ln
	line.pad(t, t.card, cardPadX-1)
	line.write(region.String())
	line.w += region.w
	line.pad(t, t.card, cardPadX-1)
	return line
}

func (v *cardView) footerLine() ln {
	t := v.t
	return v.inner(func(l *ln, cw int) {
		if v.c.filtering {
			v.filterField(l, cw)
			return
		}
		hovered := v.hover.kind == hitAdd && v.hover.list == v.c.list.ID
		fg, a := t.hoverText(t.accentText, hovered)
		l.put(t, fg, t.card, attrBold|a, "＋ Add item")
		right := ""
		if n := v.c.hiddenBelow(len(v.shownRows())); n > 0 {
			right = fmt.Sprintf("▾ %d more", n)
		}
		if v.c.query != "" {
			v.filterSummary(l, cw, right)
			return
		}
		v.footerRight(l, cw, right)
	})
}

const filterMinQuery = 4

func (v *cardView) filterSummary(l *ln, cw int, right string) {
	t := v.t
	count := fmt.Sprintf(" · %d ", len(v.c.rows))
	fixed := textWidth("/"+count+"✕") + 1
	rightW := 0
	if right != "" {
		rightW = textWidth(right) + 1
	}
	room := cw - l.w - fixed - rightW
	if room < filterMinQuery && right != "" {
		right, rightW = "", 0
		room = cw - l.w - fixed
	}
	matches := "/" + truncateLeft(v.c.query, max(0, room)) + count
	l.pad(t, t.card, cw-l.w-rightW-textWidth(matches)-1)
	if right != "" {
		l.put(t, t.dim, t.card, 0, right+" ")
	}
	clear := v.hover.kind == hitFilterClear && v.hover.list == v.c.list.ID
	cfg, ca := t.hoverText(t.accentText, clear)
	l.put(t, t.dim, t.card, 0, matches)
	l.put(t, cfg, t.card, ca, "✕")
}

func (v *cardView) filterField(l *ln, cw int) {
	t := v.t
	count := fmt.Sprintf("%d match", len(v.c.rows))
	if len(v.c.rows) != 1 {
		count += "es"
	}
	l.put(t, t.accentText, t.card, attrBold, "/")
	room := cw - l.w - textWidth("▏") - 1 - textWidth(count)
	l.put(t, t.text, t.card, 0, truncateLeft(v.c.filter.Value(), max(0, room)))
	l.put(t, t.accentText, t.card, 0, "▏")
	l.pad(t, t.card, cw-l.w-textWidth(count))
	l.put(t, t.dim, t.card, 0, count)
}

func (v *cardView) emitDivider() {
	if v.hasInspector() {
		v.emit(rect{v.panelWidth() + 1, 0, v.inspectorW - 1, v.rect.h}, hitTarget{kind: hitInspectorPane, list: v.c.list.ID})
		v.emit(rect{v.panelWidth(), 0, 1, v.rect.h}, hitTarget{kind: hitInspectorDivider, list: v.c.list.ID})
	}
}

func (v *cardView) emitHits() {
	w, id := v.rect.w, v.c.list.ID
	pw := v.panelWidth()
	cw := pw - 2*cardPadX
	end := pw - cardPadX
	top := cardPadY
	v.emit(rect{0, 0, w, v.rect.h}, hitTarget{kind: hitCardBody, list: id})
	v.emit(rect{0, 0, w, cardBodyTop}, hitTarget{kind: hitCardTop, list: id})
	v.emit(rect{0, top, w, 1}, hitTarget{kind: hitCardHeader, list: id})
	if hl := v.layoutHeader(); hl.who != "" {
		v.emit(rect{hl.whoX, top, textWidth(hl.who), 1}, hitTarget{kind: hitCardAssignee, list: id})
		if hl.chip {
			v.emit(rect{hl.whoX + textWidth(hl.who) + 1, top, 1, 1}, hitTarget{kind: hitCardActions, list: id})
		}
	}
	for i, light := range v.lights() {
		v.emit(rect{cardPadX + i*headerLightPitch, top, headerLightPitch, 1}, hitTarget{kind: light.kind, list: id})
	}
	shown := v.shownRows()
	for i := range v.bodyRows() {
		idx := v.c.vp.offset + i
		if idx >= len(shown) {
			break
		}
		it := shown[idx].item
		y := cardBodyTop + i
		v.emit(rect{0, y, pw, 1}, hitTarget{kind: hitRow, list: id, item: it.ID, index: idx})
		layout := v.layoutRow(it, cw)
		geom := layout.geom
		x0 := cardPadX
		if geom.statusW > 0 {
			v.emit(rect{x0 + geom.statusX, y, geom.statusW, 1}, hitTarget{kind: hitRowStatus, list: id, item: it.ID, index: idx})
		}
		if geom.assignW > 0 {
			v.emit(rect{x0 + geom.assignX, y, geom.tagW(layout.chip), 1}, hitTarget{kind: hitRowAssignee, list: id, item: it.ID, index: idx})
		}
		if layout.chip {
			v.emit(rect{x0 + geom.assignX + geom.assignW - 1, y, 1, 1}, hitTarget{kind: hitRowActions, list: id, item: it.ID, index: idx})
		}
	}
	fy := cardBodyTop + v.bodyRows()
	if !v.c.filtering {
		v.emit(rect{cardPadX, fy, textWidth("＋ Add item"), 1}, hitTarget{kind: hitAdd, list: id})
	}
	if v.c.query != "" && !v.c.filtering {
		v.emit(rect{end - 2, fy, 3, 1}, hitTarget{kind: hitFilterClear, list: id})
	}
	v.emitDivider()
	for _, h := range v.late {
		v.emit(h.area, h.target)
	}
}
