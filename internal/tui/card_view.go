package tui

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/zion-off/blanc/internal/domain"
	tokens "github.com/zion-off/blanc/internal/theme"
)

type cardView struct {
	t          *theme
	c          *card
	rect       rect
	number     int
	focused    bool
	maxed      bool
	inspectorW int
	// standalone is an inspector drawn on its own, whose divider is its edge.
	standalone bool
	hover      hitTarget
	statuses   *statusBook
	marks      *markBoard
	offers     func(assignee string) bool
	listName   func(list int64) string
	keys       *keymap
	editor     *inlineEditor
	activity   *activityClock
	last       time.Time
	drag       dragState
	lift       lift
	shown      []shownRow
	items      []domain.Item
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
		return v.drag.card == v.c.id
	}
	return v.hover.kind == hitInspectorDivider && v.hover.card == v.c.id
}

// divider is the line the inspector is resized by. On a standalone inspector
// it sits on the left side of its cell, where the panel starts.
func (v *cardView) divider() string {
	line, hot := "│", "┃"
	if v.standalone {
		line, hot = "▏", "▎"
	}
	if v.dividerHot() {
		return v.t.paint(v.t.accent, v.t.card, attrBold, hot)
	}
	return v.t.paint(v.t.line, v.t.card, 0, line)
}

func (v *cardView) blankInspector() string {
	var side ln
	side.pad(v.t, v.t.card, v.inspectorW-1)
	return v.divider() + side.String()
}

func (v *cardView) bodyRows() int { return max(0, v.rect.h-v.c.chrome()) }

func (v *cardView) shownRows() []shownRow {
	if v.shown == nil {
		v.shown = v.lift.arrange(v.c)
	}
	return v.shown
}

func (v *cardView) itemDropTarget() bool {
	return v.lift.active() && v.drag.overCard == v.c.id && v.drag.card != v.c.id
}

func (v *cardView) headerBackground() color.Color {
	if v.itemDropTarget() {
		return v.t.fillOnCard
	}
	return v.t.card
}

func (v *cardView) nameColor() color.Color {
	switch {
	case v.drag.draggingCard() && v.drag.card == v.c.id:
		return v.t.faint
	case v.focused:
		return v.t.accentText
	}
	return v.t.text
}

func (v *cardView) lines() []string {
	out := make([]string, 0, v.rect.h)
	out = append(out, v.blankRows(cardPadY)...)
	if v.c.traits.header != nil {
		out = append(out, v.frame(v.c.traits.header.line(v)+v.headerSide()))
		out = append(out, v.blankRows(cardHeaderGap)...)
	}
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
	if !v.drag.draggingCard() || v.drag.dropCard != v.c.id {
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
	return h.card == v.c.id && (onHeader(h.kind) || onLight(h.kind))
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
			fg, a := t.hoverText(t.dim, v.hover.kind == hitCardAssignee && v.hover.card == v.c.id)
			put(fg, 0, " ")
			put(fg, a, hl.who)
			if hl.chip {
				chipFg, chipAttr := t.hoverText(t.dim, v.hover.kind == hitCardActions && v.hover.card == v.c.id)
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
		{hitCardArchive, archiveGlyph, func(t *theme) color.Color { return t.lightArchive }},
		{hitCardHide, hideGlyph, func(t *theme) color.Color { return t.lightHide }},
		{hitCardMaximize, maximizeGlyph(v.maxed), func(t *theme) color.Color { return t.lightMaximize }},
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
		hovered := v.hover.kind == light.kind && v.hover.card == v.c.id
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

type itemSkin struct {
	bg, fg color.Color
	a      attr
	marker string
	solid  bool
}

func (v *cardView) itemSkin(selected, hovered, lifted bool) itemSkin {
	t := v.t
	if t.noColor() {
		switch {
		case lifted:
			return itemSkin{bg: t.card, fg: t.text, a: attrReverse | attrBold, marker: "≡"}
		case selected && v.focused:
			return itemSkin{bg: t.card, fg: t.text, a: attrReverse | attrBold, marker: "›"}
		case selected:
			return itemSkin{bg: t.card, fg: t.text, a: attrBold, marker: "›"}
		}
		return itemSkin{bg: t.card, fg: t.text, marker: " "}
	}
	switch {
	case (lifted || selected && v.focused) && t.depth == tokens.Color16:
		return itemSkin{bg: t.accent, fg: t.onAccent, a: attrBold, solid: true}
	case lifted, selected && v.focused:
		return itemSkin{bg: t.itemSelected, fg: t.text, a: attrBold}
	case hovered:
		return itemSkin{bg: t.itemHover, fg: t.text}
	}
	return itemSkin{bg: t.itemFill, fg: t.text}
}

func (v *cardView) quietText(skin itemSkin, hovered bool) (color.Color, attr) {
	if skin.solid {
		return skin.fg, 0
	}
	return v.t.hoverText(v.t.dim, hovered)
}

// inset keeps the items a quarter of a row, the gap between two of them, away
// from what is above and below them, however far they are scrolled. A row is
// the smallest margin a terminal has, so the first and last rows of the area
// give up what they show instead. from is the line of the item on the first
// of the room rows left in the area.
func (v *cardView) inset(block []ln, row shownRow, from, room int) {
	t := v.t
	if t.noColor() {
		return
	}
	bg := v.skinOf(row).bg
	if room == v.bodyRows() {
		block[from] = v.itemEdgeRow(firstRowEdge, bg, t.card)
	}
	if last := from + room - 1; last < len(block) {
		block[last] = v.itemEdgeRow(lastRowEdge, t.card, bg)
	}
}

func (v *cardView) skinOf(row shownRow) itemSkin {
	selected := row.item.ID == v.c.cursorID && !row.lifted
	return v.itemSkin(selected, v.rowHovered(row.item), row.lifted)
}

func (v *cardView) captionText(skin itemSkin) (color.Color, attr) {
	switch {
	case skin.solid:
		return skin.fg, 0
	case v.t.noColor():
		return skin.fg, attrFaint
	}
	return v.t.dim, 0
}

func (v *cardView) rowLines(n int) []ln {
	t := v.t
	lines := make([]ln, 0, n)
	shown := v.shownRows()
	if len(shown) == 0 {
		hint := "No items yet."
		if key := v.keys.label(actAddEnd); key != "" && v.c.traits.adds {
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
	offset := v.c.vp.offset
	metrics := v.c.metrics()
	stack := metrics.stack(v.shownItems())
	for i := stack.at(offset); i < stack.count() && len(lines) < n; i++ {
		block := v.itemLines(shown[i], metrics)
		from := max(0, offset-stack.top(i))
		v.inset(block, shown[i], from, n-len(lines))
		lines = append(lines, block[from:]...)
	}
	for len(lines) < n {
		lines = append(lines, v.inner(func(*ln, int) {}))
	}
	return lines[:n]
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
	if h.item != it.ID || h.card != v.c.id {
		return false
	}
	return onRow(h.kind)
}

const (
	actionsGlyph = "⋯"
	chipWidth    = 2
	chipMinSlot  = 4
)

func (v *cardView) shownItems() []domain.Item {
	if v.items == nil {
		v.items = itemsOf(v.shownRows())
	}
	return v.items
}

type rowLayout struct {
	label string
	chip  bool
	mark  savingMark
	geom  rowGeom
}

func (v *cardView) hasActions(assignee string) bool { return v.offers != nil && v.offers(assignee) }

func (v *cardView) layoutRow(it domain.Item, width int) rowLayout {
	hovered := v.rowHovered(it)
	label := v.assigneeLabel(it, hovered)
	chip := it.Assignee != "" && v.hasActions(it.Assignee) && (hovered || v.focused && it.ID == v.c.cursorID)
	mark := savingMark(v.marks.shown(rowMark(it.ID)))
	statusLen := textWidth(v.statuses.get(it.Status).Name)
	if mark {
		statusLen += pendingGap
	}
	extra := 0
	if chip {
		extra = chipWidth
	}
	g := planRow(width, textWidth(label)+extra, statusLen, v.maxed || v.c.traits.showsUpdated)
	if chip && g.assignW < chipMinSlot {
		chip = false
		g = planRow(width, textWidth(label), statusLen, v.maxed || v.c.traits.showsUpdated)
	}
	return rowLayout{label: label, chip: chip, mark: mark, geom: g}
}

func (g rowGeom) tagW(chip bool) int {
	if chip {
		return g.assignW - chipWidth
	}
	return g.assignW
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

const (
	lowerEighthBlock       = "▁"
	lowerSevenEighthsBlock = "▇"
	lowerQuarterBlock      = "▂"
	lowerThreeQuarterBlock = "▆"
)

type itemEdge struct{ left, fill, right, block string }

var (
	itemTopEdge    = itemEdge{"╭", "─", "╮", lowerSevenEighthsBlock}
	itemBottomEdge = itemEdge{"╰", "─", "╯", lowerEighthBlock}
	firstRowEdge   = itemEdge{block: lowerThreeQuarterBlock}
	lastRowEdge    = itemEdge{block: lowerQuarterBlock}
)

func (v *cardView) itemRow(skin itemSkin, build func(l *ln)) ln {
	t := v.t
	width := v.panelWidth() - 2*itemMarginX
	side := " "
	if t.noColor() {
		side = "│"
	}
	var region ln
	if t.noColor() {
		region.put(t, t.line, skin.bg, 0, side)
		region.put(t, t.accentText, skin.bg, 0, skin.marker)
	} else {
		region.pad(t, skin.bg, itemPadX)
	}
	build(&region)
	region.fillTo(t, skin.bg, width-1)
	region.put(t, t.line, skin.bg, 0, side)
	return v.itemMargins(region)
}

func (v *cardView) itemEdgeRow(edge itemEdge, fg, bg color.Color) ln {
	t := v.t
	width := v.panelWidth() - 2*itemMarginX
	var region ln
	if t.noColor() {
		region.put(t, t.line, t.card, 0, edge.left+strings.Repeat(edge.fill, max(0, width-2))+edge.right)
	} else {
		region.put(t, fg, bg, 0, strings.Repeat(edge.block, max(0, width)))
	}
	return v.itemMargins(region)
}

func (v *cardView) itemMargins(region ln) ln {
	var line ln
	line.pad(v.t, v.t.card, itemMarginX)
	line.write(region.String())
	line.w += region.w
	line.pad(v.t, v.t.card, itemMarginX)
	return line
}

func (v *cardView) itemLines(row shownRow, metrics itemMetrics) []ln {
	t := v.t
	it := row.item
	st := v.statuses.get(it.Status)
	hovered := v.rowHovered(it)
	skin := v.skinOf(row)

	titleFg, titleAttr := skin.fg, skin.a
	if st.Closed() && !isCancelled(st) && !skin.solid {
		titleFg = t.dim
	}
	if isCancelled(st) {
		titleAttr |= attrStrike
	}
	if hovered && t.noColor() {
		titleAttr |= attrUnderline
	}
	layout := v.layoutRow(it, metrics.textW)
	title := metrics.titleLines(it.Title)
	lines := make([]ln, 0, metrics.frameRows()+len(title))
	lines = append(lines, v.itemEdgeRow(itemTopEdge, skin.bg, t.card))
	if metrics.captionRows > 0 {
		lines = append(lines, v.itemRow(skin, func(l *ln) {
			fg, a := v.captionText(skin)
			l.put(t, fg, skin.bg, a, fit(v.listName(it.ListID), metrics.textW))
		}))
	}
	for _, text := range title {
		lines = append(lines, v.itemRow(skin, func(l *ln) {
			layout.mark.painter(l, t, skin.bg)(titleFg, titleAttr, text)
		}))
	}
	lines = append(lines, v.itemRow(skin, func(l *ln) { v.itemFooter(l, it, layout, skin) }))
	return append(lines, v.itemEdgeRow(itemBottomEdge, t.card, skin.bg))
}

func (v *cardView) itemFooter(l *ln, it domain.Item, layout rowLayout, skin itemSkin) {
	t, g, h := v.t, layout.geom, v.hover
	bg, start := skin.bg, l.w
	put := layout.mark.painter(l, t, bg)
	st := v.statuses.get(it.Status)
	stFg, sa := t.statusColor(st), attr(0)
	switch {
	case skin.solid:
		stFg = skin.fg
	case h.kind == hitRowStatus && h.item == it.ID:
		stFg, sa = t.hoverText(stFg, true)
	}
	if g.assignW > 0 {
		assignFg, assignAttr := v.quietText(skin, h.kind == hitRowAssignee && h.item == it.ID)
		put(assignFg, assignAttr, fit(layout.label, g.tagW(layout.chip)))
		if layout.chip {
			chipFg, chipAttr := v.quietText(skin, h.kind == hitRowActions && h.item == it.ID)
			put(chipFg, chipAttr, " "+actionsGlyph)
		}
	}
	if g.updatedW > 0 {
		l.pad(t, bg, start+g.updatedX-l.w)
		quiet, _ := v.quietText(skin, false)
		put(quiet, 0, alignRight(updatedAgo(v.now, it.UpdatedAt), g.updatedW))
	}
	l.pad(t, bg, start+g.statusX-l.w)
	nameW := g.statusW
	if layout.mark {
		l.putPending(t, bg, pendingGlyph+" ")
		nameW -= pendingGap
	}
	put(stFg, sa, fit(st.Name, nameW))
}

func (v *cardView) footerLine() ln {
	t := v.t
	return v.inner(func(l *ln, cw int) {
		if v.c.filtering {
			v.filterField(l, cw)
			return
		}
		if v.c.traits.adds {
			hovered := v.hover.kind == hitAdd && v.hover.card == v.c.id
			fg, a := t.hoverText(t.accentText, hovered)
			l.put(t, fg, t.card, attrBold|a, "＋ Add item")
		}
		if v.c.query != "" {
			v.filterSummary(l, cw)
			return
		}
		if v.c.traits.activity {
			v.footerRight(l, cw)
		}
	})
}

func (v *cardView) filterSummary(l *ln, cw int) {
	t := v.t
	count := fmt.Sprintf(" · %d ", len(v.c.rows))
	room := cw - l.w - textWidth("/"+count+"✕") - 1
	matches := "/" + truncateLeft(v.c.query, max(0, room)) + count
	l.pad(t, t.card, cw-l.w-textWidth(matches)-1)
	clear := v.hover.kind == hitFilterClear && v.hover.card == v.c.id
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
		v.emit(rect{v.panelWidth() + 1, 0, v.inspectorW - 1, v.rect.h}, hitTarget{kind: hitInspectorPane, card: v.c.id})
		v.emit(rect{v.panelWidth(), 0, 1, v.rect.h}, hitTarget{kind: hitInspectorDivider, card: v.c.id})
	}
}

func (v *cardView) emitHits() {
	w, id := v.rect.w, v.c.id
	end := v.panelWidth() - cardPadX
	v.emit(rect{0, 0, w, v.rect.h}, hitTarget{kind: hitCardBody, card: id})
	if v.c.traits.header != nil {
		v.c.traits.header.emitHits(v)
	}
	v.emitItemHits()
	fy := v.c.bodyTop() + v.bodyRows()
	if !v.c.filtering && v.c.traits.adds {
		v.emit(rect{cardPadX, fy, textWidth("＋ Add item"), 1}, hitTarget{kind: hitAdd, card: id})
	}
	if v.c.query != "" && !v.c.filtering {
		v.emit(rect{end - 2, fy, 3, 1}, hitTarget{kind: hitFilterClear, card: id})
	}
	v.emitDivider()
	for _, h := range v.late {
		v.emit(h.area, h.target)
	}
}

func (v *cardView) emitHeaderHits() {
	w, id := v.rect.w, v.c.id
	top := cardPadY
	v.emit(rect{0, 0, w, v.c.bodyTop()}, hitTarget{kind: hitCardTop, card: id})
	v.emit(rect{0, top, w, 1}, hitTarget{kind: hitCardHeader, card: id})
	if hl := v.layoutHeader(); hl.who != "" {
		v.emit(rect{hl.whoX, top, textWidth(hl.who), 1}, hitTarget{kind: hitCardAssignee, card: id})
		if hl.chip {
			v.emit(rect{hl.whoX + textWidth(hl.who) + 1, top, 1, 1}, hitTarget{kind: hitCardActions, card: id})
		}
	}
	for i, light := range v.lights() {
		v.emit(rect{cardPadX + i*headerLightPitch, top, headerLightPitch, 1}, hitTarget{kind: light.kind, card: id})
	}
}

func (v *cardView) emitItemHits() {
	id, pw := v.c.id, v.panelWidth()
	offset, rows := v.c.vp.offset, v.bodyRows()
	metrics := v.c.metrics()
	shown := v.shownRows()
	stack := metrics.stack(v.shownItems())
	for i := stack.at(offset); i < stack.count() && stack.top(i) < offset+rows; i++ {
		it := shown[i].item
		first, end := max(stack.top(i), offset), min(stack.bottom(i), offset+rows)
		v.emit(rect{0, v.c.bodyTop() + first - offset, pw, end - first}, hitTarget{kind: hitRow, card: id, item: it.ID, index: i})
		footer := stack.footer(i)
		if footer < offset || footer >= offset+rows {
			continue
		}
		layout := v.layoutRow(it, metrics.textW)
		geom := layout.geom
		x0, y := itemContentX, v.c.bodyTop()+footer-offset
		if geom.statusW > 0 {
			v.emit(rect{x0 + geom.statusX, y, geom.statusW, 1}, hitTarget{kind: hitRowStatus, card: id, item: it.ID, index: i})
		}
		if geom.assignW > 0 {
			v.emit(rect{x0, y, geom.tagW(layout.chip), 1}, hitTarget{kind: hitRowAssignee, card: id, item: it.ID, index: i})
		}
		if layout.chip {
			v.emit(rect{x0 + geom.assignW - 1, y, 1, 1}, hitTarget{kind: hitRowActions, card: id, item: it.ID, index: i})
		}
	}
}
