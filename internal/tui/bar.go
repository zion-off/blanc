package tui

import (
	"fmt"
	"image/color"

	"github.com/charmbracelet/x/ansi"

	"github.com/zion-off/blanc/internal/domain"
)

const (
	barLead         = 2
	barChipName     = 22
	barBackLabel    = "‹ All lists"
	barNewLabel     = "＋ New list"
	barCompactBelow = 56
	barCompactLead  = 1
	barCompactNew   = "＋"
	barArchivedIcon = "↧"
	barBoardIcon    = "▥"
	menuGlyph       = "❯"
	barScrollMark   = 3
	barScrollRoomX  = 4
)

type barView struct {
	t     *theme
	ws    *workspace
	width int
	hover hitTarget
	field *newListField
	off   int
	emit  emitter
}

// barFit is how much of the labels of the bar there is room for.
type barFit struct {
	compact   bool
	boardWord bool
	// noBoard drops the board button, while a new list's name needs the room.
	noBoard bool
	// inspector is whether there is room for the pane, and so for its button.
	inspector bool
}

type chipPlan struct {
	x, w         int
	name, counts string
	target       hitTarget
}

func chipText(name, counts string) string {
	text := truncate(name, barChipName)
	if counts != "" {
		text += " " + counts
	}
	return text
}

func (b *barView) counts(l domain.ListSummary) string {
	if !b.ws.listensTo(l.ID) {
		return ""
	}
	return fmt.Sprintf("%d/%d", l.Closed, l.Total())
}

const inspectorToggleLabel = "Inspector"

func (b *barView) paintInspectorToggle(l *ln) {
	b.paintToggle(l, inspectorToggleLabel, !b.ws.inspectorHidden, b.openStyle, hitTarget{kind: hitInspectorToggle})
}

// menuLabel names a button that opens a chooser and says how many are chosen.
func menuLabel(name string, chosen, total int) string {
	return fmt.Sprintf("%s %d/%d %s", name, chosen, total, menuGlyph)
}

// listsMenu is the button that picks the lists shown, with how many are.
func (b *barView) listsMenu(short bool) barControl {
	name := "Lists"
	if short {
		name = "L"
	}
	shown, total := b.ws.counts()
	return barControl{menuLabel(name, shown, total), hitTarget{kind: hitListsMenu}}
}

// fit shortens the labels of the grid's bar until its buttons fit.
func (b *barView) fit() barFit {
	f := barFit{compact: b.width < barCompactBelow, boardWord: true, inspector: b.ws.view().paneFits()}
	for _, degrade := range []func(*barFit){
		func(f *barFit) { f.compact = true },
		func(f *barFit) { f.boardWord = false },
		func(f *barFit) { f.noBoard = b.editing() },
	} {
		if b.buttonsWidth(f) <= b.width {
			break
		}
		degrade(&f)
	}
	return f
}

func (b *barView) buttonsWidth(f barFit) int {
	return b.leadWidth() + b.boardSlot(f) + b.inspectorSlot(f) + toggleSlot(b.listsMenu(f.compact).label) + b.addWidth(f) + 1 + b.archivedSlot(f)
}

func (b *barView) leadWidth() int {
	if b.width < barCompactBelow {
		return barCompactLead
	}
	return barLead
}

func (b *barView) newLabel(f barFit) string {
	if f.compact {
		return barCompactNew
	}
	return barNewLabel
}

func (b *barView) archivedLabel(f barFit) string {
	n := len(b.ws.archived)
	if f.compact {
		return fmt.Sprintf("%s%d", barArchivedIcon, n)
	}
	return fmt.Sprintf("Archived (%d)", n)
}

func (b *barView) archivedSlot(f barFit) int { return textWidth(b.archivedLabel(f)) + 5 }

func (b *barView) boardLabel(f barFit) string {
	if f.compact || !f.boardWord {
		return barBoardIcon
	}
	return barBoardIcon + " " + boardName
}

func (b *barView) boardSlot(f barFit) int {
	if f.noBoard {
		return 0
	}
	return toggleSlot(b.boardLabel(f))
}

func (b *barView) inspectorSlot(f barFit) int {
	if !f.inspector {
		return 0
	}
	return toggleSlot(inspectorToggleLabel)
}

// toggleSlot is the width paintToggle and the space after it take.
func toggleSlot(label string) int { return textWidth(label) + 5 }

func (b *barView) editing() bool { return b.field != nil && b.field.active }

func (b *barView) addWidth(f barFit) int {
	if b.editing() {
		room := b.width - b.leadWidth() - b.boardSlot(f) - b.inspectorSlot(f) - toggleSlot(b.listsMenu(f.compact).label) - b.archivedSlot(f) - 3
		return clamp(newListFieldWidth+4, newListFieldMin+2, room)
	}
	return textWidth(b.newLabel(f)) + 4
}

// trackBounds are where the tabs of a maximized card go.
func (b *barView) trackBounds() (x, w int) {
	x = 1 + b.boardSlot(b.maxedFit()) + textWidth(barBackLabel) + 2
	return x, max(0, b.width-x-1)
}

// barLayout is what the bar holds in a layout of the workspace.
type barLayout interface {
	line(b *barView) string
	// reveal scrolls the bar to what stands for a card.
	reveal(b *barView, id cardID)
}

func (b *barView) layout() barLayout {
	if b.ws.board != nil {
		return boardBar{b.ws.board}
	}
	return listsBar{}
}

type listsBar struct{}

func (listsBar) line(b *barView) string { return b.listsLine() }

func (listsBar) reveal(b *barView, id cardID) {
	if b.ws.maxed != noCard {
		b.revealChip(id)
	}
}

func (b *barView) line() string { return b.layout().line(b) }

func (b *barView) reveal(id cardID) { b.layout().reveal(b, id) }

// plan places a tab for every shown list.
func (b *barView) plan() (chips []chipPlan, total int) {
	x := 0
	for _, id := range b.ws.shown {
		l, ok := b.ws.list(id)
		if !ok {
			continue
		}
		counts := b.counts(l)
		w := 4 + textWidth(chipText(l.Name, counts))
		chips = append(chips, chipPlan{x: x, w: w, name: l.Name, counts: counts, target: hitTarget{kind: hitTab, card: cardOf(l.ID)}})
		x += w + 1
	}
	return chips, max(0, x-1)
}

func (b *barView) track(chips []chipPlan) ln {
	t := b.t
	var l ln
	for i, c := range chips {
		if i > 0 {
			l.pad(t, t.bg, 1)
		}
		b.paintChip(&l, c)
	}
	return l
}

func (b *barView) paintChip(l *ln, c chipPlan) {
	t := b.t
	var fill color.Color
	fg := t.dim
	var a attr
	switch {
	case c.target.card == b.ws.maxed:
		fill, fg, a = t.accent, t.onAccent, attrBold
	case b.hover == c.target:
		fill, fg = t.hoverOnBg, t.text
		if t.noColor() {
			a = attrUnderline
		}
	}
	l.putChipStart(t, fill)
	l.put(t, fg, fillOrBg(t, fill), a, " "+truncate(c.name, barChipName))
	if c.counts != "" {
		countFg := t.dim
		if fill == t.accent {
			countFg = t.onAccent
		}
		l.put(t, countFg, fillOrBg(t, fill), 0, " "+c.counts)
	}
	l.put(t, fg, fillOrBg(t, fill), a, " ")
	l.putChipEnd(t, fill)
}

func fillOrBg(t *theme, fill color.Color) color.Color {
	if fill == nil {
		return t.bg
	}
	return fill
}

func (l *ln) putChipStart(t *theme, fill color.Color) {
	switch {
	case fill == nil || !t.corners.rounded():
		l.put(t, nil, fillOrBg(t, fill), 0, " ")
	default:
		l.put(t, fill, t.bg, 0, t.corners.capL)
	}
}

func (l *ln) putChipEnd(t *theme, fill color.Color) {
	switch {
	case fill == nil || !t.corners.rounded():
		l.put(t, nil, fillOrBg(t, fill), 0, " ")
	default:
		l.put(t, fill, t.bg, 0, t.corners.capR)
	}
}

func (b *barView) listsLine() string {
	if b.ws.maxed != noCard {
		return b.tabsLine()
	}
	t := b.t
	f := b.fit()
	var l ln
	l.pad(t, t.bg, b.leadWidth())
	if !f.noBoard {
		b.paintBoard(&l, f, false)
		l.pad(t, t.bg, 1)
	}
	if f.inspector {
		b.paintInspectorToggle(&l)
		l.pad(t, t.bg, 1)
	}
	menu := b.listsMenu(f.compact)
	b.paintToggle(&l, menu.label, false, b.openStyle, menu.target)
	l.pad(t, t.bg, 1)
	b.paintAdd(&l, f)
	l.pad(t, t.bg, 1)
	b.paintArchived(&l, f)
	l.fillTo(t, t.bg, b.width)
	return l.String()
}

// tabsLine is the bar above a maximized card: the way back and a tab for every
// shown list.
func (b *barView) tabsLine() string {
	t := b.t
	var l ln
	l.pad(t, t.bg, 1)
	b.paintBoard(&l, b.maxedFit(), false)
	l.pad(t, t.bg, 1)
	fg, a := t.hoverText(t.accentText, b.hover.kind == hitBack)
	b.emit(rect{l.w, 0, textWidth(barBackLabel), 1}, hitTarget{kind: hitBack})
	l.put(t, fg, t.bg, a|attrBold, barBackLabel)
	l.pad(t, t.bg, 2)
	trackX, trackW := b.trackBounds()
	chips, total := b.plan()
	b.off = clamp(b.off, 0, max(0, total-trackW))
	b.paintTrack(&l, chips, total, trackX, trackW)
	l.fillTo(t, t.bg, b.width)
	return l.String()
}

func (b *barView) paintTrack(l *ln, chips []chipPlan, total, trackX, trackW int) {
	t := b.t
	full := b.track(chips)
	left, right := b.off > 0, b.off+trackW < total
	mark := scrollMarkWidth(trackW)
	if mark*(boolInt(left)+boolInt(right)) > trackW {
		left, right = false, false
	}
	start, end := b.off, b.off+trackW
	if left {
		start += mark
	}
	if right {
		end -= mark
	}
	region := ansi.Cut(full.String(), start, end)
	got := textWidth(region)
	if left {
		b.emit(rect{trackX, 0, mark, 1}, hitTarget{kind: hitChipScroll, index: -1})
		b.paintScrollMark(l, "‹", -1, mark)
	}
	l.write(region)
	l.w += got
	l.pad(t, t.bg, trackW-got-mark*(boolInt(left)+boolInt(right)))
	if right {
		b.emit(rect{trackX + trackW - mark, 0, mark, 1}, hitTarget{kind: hitChipScroll, index: 1})
		b.paintScrollMark(l, "›", 1, mark)
	}
	visible := rect{trackX + mark*boolInt(left), 0, trackW - mark*(boolInt(left)+boolInt(right)), 1}
	for _, c := range chips {
		x := trackX + c.x - b.off
		b.emit(rect{x, 0, c.w, 1}.intersect(visible), c.target)
	}
}

func scrollMarkWidth(trackW int) int {
	if trackW < barScrollRoomX*barScrollMark {
		return 1
	}
	return barScrollMark
}

func (b *barView) paintScrollMark(l *ln, glyph string, dir, width int) {
	t := b.t
	fg, bg, a := t.accentText, t.bg, attrBold
	if b.hover.kind == hitChipScroll && b.hover.index == dir {
		fg, bg = t.glow(t.accentText), t.hoverOnBg
		if t.noColor() {
			a |= attrUnderline
		}
	}
	if width == 1 {
		l.put(t, fg, bg, a, glyph)
		return
	}
	l.put(t, fg, bg, a, " "+glyph+" ")
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func (b *barView) paintAdd(l *ln, f barFit) {
	t := b.t
	x := l.w
	if b.editing() {
		before, after := b.field.text()
		open, closer := "[", "]"
		if t.corners.rounded() {
			open, closer = "(", ")"
		}
		l.put(t, t.accentText, t.bg, attrBold, open)
		inner := b.addWidth(f) - 2
		body := ln{}
		switch progress := b.field.progress(); {
		case progress != "":
			body.put(t, t.dim, t.card, 0, fit(before+after+progressGap+progress, inner-1))
		case before == "" && after == "":
			body.put(t, t.dim, t.card, 0, "List name")
			body.put(t, t.accentText, t.card, 0, "▏")
		default:
			body.put(t, t.text, t.card, 0, before)
			body.put(t, t.accentText, t.card, 0, "▏")
			body.put(t, t.text, t.card, 0, after)
		}
		if body.w > inner {
			cut := ansi.TruncateLeft(body.String(), body.w-inner, "")
			l.write(cut)
			l.w += inner
		} else {
			l.put(t, nil, t.card, 0, " ")
			l.write(body.String())
			l.w += body.w
			l.pad(t, t.card, inner-body.w-1)
		}
		l.put(t, t.accentText, t.bg, attrBold, closer)
		return
	}
	var fill color.Color
	var a attr
	if b.hover.kind == hitNewList {
		fill = t.hoverOnBg
		if t.noColor() {
			a = attrUnderline
		}
	}
	l.putChipStart(t, fill)
	l.put(t, t.accentText, fillOrBg(t, fill), a, " "+b.newLabel(f)+" ")
	l.putChipEnd(t, fill)
	b.emit(rect{x, 0, l.w - x, 1}, hitTarget{kind: hitNewList})
}

func (b *barView) paintArchived(l *ln, f barFit) {
	t := b.t
	x := l.w
	var fill color.Color
	fg := t.dim
	var a attr
	if len(b.ws.archived) == 0 {
		fg = t.faint
		if t.noColor() {
			a = attrFaint
		}
	}
	if b.hover.kind == hitArchived {
		fill, fg = t.hoverOnBg, t.text
		if t.noColor() {
			a |= attrUnderline
		}
	}
	l.putChipStart(t, fill)
	l.put(t, fg, fillOrBg(t, fill), a, " "+b.archivedLabel(f)+" ")
	l.putChipEnd(t, fill)
	b.emit(rect{x, 0, l.w - x, 1}, hitTarget{kind: hitArchived})
}

// maxedFit is the fit of the bar above a maximized card.
func (b *barView) maxedFit() barFit {
	return barFit{compact: b.width < barCompactBelow, boardWord: true}
}

func (b *barView) paintBoard(l *ln, f barFit, lit bool) {
	b.paintToggle(l, b.boardLabel(f), lit, b.activeStyle, hitTarget{kind: hitBoard})
}

// toggleStyle is how a button looks while what it opens is open.
type toggleStyle func(hovered bool) (fill, fg color.Color, a attr)

func (b *barView) activeStyle(bool) (fill, fg color.Color, a attr) {
	t := b.t
	if t.noColor() {
		a = attrReverse
	}
	return t.accent, t.onAccent, a | attrBold
}

func (b *barView) openStyle(hovered bool) (fill, fg color.Color, a attr) {
	t := b.t
	fill, fg = t.chipFill, t.text
	if hovered {
		fill = t.chipHover
	}
	if t.noColor() {
		a = attrBold
	}
	return fill, fg, a
}

func (b *barView) paintToggle(l *ln, label string, lit bool, litStyle toggleStyle, target hitTarget) {
	t := b.t
	x := l.w
	var fill color.Color
	fg := t.dim
	var a attr
	hovered := b.hover.kind == target.kind
	switch {
	case lit:
		fill, fg, a = litStyle(hovered)
	case hovered:
		fill, fg = t.hoverOnBg, t.text
	}
	if hovered && t.noColor() {
		a |= attrUnderline
	}
	l.putChipStart(t, fill)
	l.put(t, fg, fillOrBg(t, fill), a, " "+label+" ")
	l.putChipEnd(t, fill)
	b.emit(rect{x, 0, l.w - x, 1}, target)
}

func (b *barView) revealChip(id cardID) {
	_, trackW := b.trackBounds()
	mark := scrollMarkWidth(trackW)
	chips, _ := b.plan()
	for _, c := range chips {
		if c.target.card != id {
			continue
		}
		switch {
		case c.x < b.off+mark:
			b.off = max(0, c.x-mark)
		case c.x+c.w > b.off+trackW-mark:
			b.off = c.x + c.w - trackW + mark
		}
	}
}
