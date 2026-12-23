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
	barNarrowBelow  = 72
	barCompactBelow = 56
	barCompactLead  = 1
	barCompactNew   = "＋"
	barArchivedIcon = "↧"
	barFeedIcon     = "≡"
	barScrollMark   = 3
	barScrollRoomX  = 4
	barTrackMin     = 12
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

type barFit struct {
	compact  bool
	summary  bool
	archived bool
	feed     bool
	feedWord bool
}

var barDegrades = []func(*barFit){
	func(f *barFit) { f.compact = true },
	func(f *barFit) { f.summary = false },
	func(f *barFit) { f.feed = false },
	func(f *barFit) { f.archived = false },
}

type chipPlan struct {
	list   domain.ListSummary
	x, w   int
	counts bool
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

func (b *barView) fit() barFit {
	_, total := b.plan()
	need := min(barTrackMin, total)
	f := barFit{compact: b.width < barCompactBelow, summary: b.width >= barNarrowBelow, archived: true, feed: true, feedWord: true}
	if b.trackRoom(f) < total {
		f.feedWord = false
	}
	for _, degrade := range barDegrades {
		if b.trackRoom(f) >= need {
			break
		}
		degrade(&f)
	}
	return f
}

func (b *barView) rightGroup(f barFit) (sum, show, hide string, w int) {
	shown, total := b.ws.counts()
	sum = fmt.Sprintf("%d of %d shown", shown, total)
	show, hide = "Show all", "Hide all"
	w = textWidth(show) + 2 + textWidth(hide) + 1
	if f.summary {
		w += textWidth(sum) + 2
	} else {
		sum = ""
	}
	return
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

func (b *barView) archivedSlot(f barFit) int {
	if !f.archived {
		return 0
	}
	return textWidth(b.archivedLabel(f)) + 5
}

func (b *barView) feedLabel(f barFit) string {
	if f.compact || !f.feedWord {
		return barFeedIcon
	}
	return barFeedIcon + " " + feedName
}

func (b *barView) feedSlot(f barFit) int {
	if !f.feed {
		return 0
	}
	return textWidth(b.feedLabel(f)) + 5
}

func (b *barView) editing() bool { return b.field != nil && b.field.active }

func (b *barView) addWidth(f barFit) int {
	if b.editing() {
		room := b.width - b.leadWidth() - b.rightWidth(f) - b.archivedSlot(f) - b.feedSlot(f) - 3
		return clamp(newListFieldWidth+4, newListFieldMin+2, room)
	}
	return textWidth(b.newLabel(f)) + 4
}

func (b *barView) trackRoom(f barFit) int {
	return b.width - b.leadWidth() - b.addWidth(f) - 1 - b.archivedSlot(f) - b.feedSlot(f) - b.rightWidth(f) - 2
}

func (b *barView) trackBounds() (x, w int) {
	if b.ws.maxed != 0 {
		x = 1 + b.feedSlot(b.maxedFit()) + textWidth(barBackLabel) + 2
		return x, max(0, b.width-x-1)
	}
	f := b.fit()
	return b.leadWidth() + b.feedSlot(f), max(0, b.trackRoom(f))
}

func (b *barView) plan() (chips []chipPlan, total int) {
	x := 0
	lists := b.ws.lists
	if b.ws.maxed != 0 {
		lists = lists[:0:0]
		for _, id := range b.ws.shown {
			if l, ok := b.ws.list(id); ok {
				lists = append(lists, l)
			}
		}
	}
	for _, l := range lists {
		counts := b.counts(l)
		w := 4 + textWidth(chipText(l.Name, counts))
		chips = append(chips, chipPlan{list: l, x: x, w: w, counts: counts != ""})
		x += w + 1
	}
	return chips, max(0, x-1)
}

func (b *barView) chipStyle(l domain.ListSummary, hovered bool) (fill, fg color.Color, a attr) {
	t := b.t
	on := b.ws.isShown(l.ID)
	switch {
	case !on:
		fill, fg = nil, t.faint
		if t.noColor() {
			a = attrFaint
		}
		if hovered {
			fill, fg = t.hoverOnBg, t.dim
		}
	default:
		fill, fg = t.chipFill, t.text
		if t.noColor() {
			a = attrBold
		}
		if hovered {
			fill = t.chipHover
		}
	}
	if hovered && t.noColor() {
		a |= attrUnderline
	}
	return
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
	var fill, fg color.Color
	var a attr
	if b.ws.maxed != 0 {
		fill, fg = nil, t.dim
		switch {
		case cardOf(c.list.ID) == b.ws.maxed:
			fill, fg, a = t.accent, t.onAccent, attrBold
		case b.hover.kind == hitTab && b.hover.card == cardOf(c.list.ID):
			fill, fg = t.hoverOnBg, t.text
			if t.noColor() {
				a = attrUnderline
			}
		}
	} else {
		fill, fg, a = b.chipStyle(c.list, b.hover.kind == hitChip && b.hover.card == cardOf(c.list.ID))
	}
	name := truncate(c.list.Name, barChipName)
	l.putChipStart(t, fill)
	l.put(t, fg, fillOrBg(t, fill), a, " "+name)
	if counts := b.counts(c.list); counts != "" {
		cfg := t.dim
		if fill == t.accent {
			cfg = t.onAccent
		}
		l.put(t, cfg, fillOrBg(t, fill), 0, " "+counts)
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

func (b *barView) line() string {
	t := b.t
	var l ln
	if b.ws.feedOpen() {
		l.pad(t, t.bg, b.leadWidth())
		b.paintFeed(&l, b.maxedFit())
		l.fillTo(t, t.bg, b.width)
		return l.String()
	}
	if b.ws.maxed != 0 {
		l.pad(t, t.bg, 1)
		b.paintLeadingFeed(&l, b.maxedFit())
		hovered := b.hover.kind == hitBack
		fg, a := t.hoverText(t.accentText, hovered)
		b.emit(rect{l.w, 0, textWidth(barBackLabel), 1}, hitTarget{kind: hitBack})
		l.put(t, fg, t.bg, a|attrBold, barBackLabel)
		l.pad(t, t.bg, 2)
	} else {
		l.pad(t, t.bg, b.leadWidth())
		b.paintLeadingFeed(&l, b.fit())
	}
	trackX, trackW := b.trackBounds()
	chips, total := b.plan()
	b.off = clamp(b.off, 0, max(0, total-trackW))
	b.paintTrack(&l, chips, total, trackX, trackW)
	if b.ws.maxed != 0 {
		l.fillTo(t, t.bg, b.width)
		return l.String()
	}
	f := b.fit()
	l.pad(t, t.bg, 1)
	b.paintAdd(&l, f)
	if f.archived {
		l.pad(t, t.bg, 1)
		b.paintArchived(&l, f)
	}
	l.pad(t, t.bg, max(1, b.width-l.w-b.rightWidth(f)))
	b.paintRight(&l, f)
	l.fillTo(t, t.bg, b.width)
	return l.String()
}

func (b *barView) rightWidth(f barFit) int {
	_, _, _, w := b.rightGroup(f)
	return w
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
		kind := hitChip
		if b.ws.maxed != 0 {
			kind = hitTab
		}
		b.emit(rect{x, 0, c.w, 1}.intersect(visible), hitTarget{kind: kind, card: cardOf(c.list.ID)})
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

// maxedFit is the fit of the bar beside a maximized card, which has no
// buttons to make room for.
func (b *barView) maxedFit() barFit {
	return barFit{compact: b.width < barCompactBelow, feed: true, feedWord: true}
}

func (b *barView) paintLeadingFeed(l *ln, f barFit) {
	if f.feed {
		b.paintFeed(l, f)
		l.pad(b.t, b.t.bg, 1)
	}
}

func (b *barView) paintFeed(l *ln, f barFit) {
	t := b.t
	x := l.w
	var fill color.Color
	fg := t.dim
	var a attr
	hovered := b.hover.kind == hitFeed
	switch {
	case b.ws.feedOpen():
		fill, fg, a = t.accent, t.onAccent, attrBold
		if t.noColor() {
			a |= attrReverse
		}
	case hovered:
		fill, fg = t.hoverOnBg, t.text
	}
	if hovered && t.noColor() {
		a |= attrUnderline
	}
	l.putChipStart(t, fill)
	l.put(t, fg, fillOrBg(t, fill), a, " "+b.feedLabel(f)+" ")
	l.putChipEnd(t, fill)
	b.emit(rect{x, 0, l.w - x, 1}, hitTarget{kind: hitFeed})
}

func (b *barView) paintRight(l *ln, f barFit) {
	t := b.t
	sum, show, hide, _ := b.rightGroup(f)
	if sum != "" {
		l.put(t, t.dim, t.bg, 0, sum+"  ")
	}
	shown, total := b.ws.counts()
	control := func(label string, enabled bool, kind hitKind) {
		x := l.w
		fg, a := t.faint, attr(0)
		if t.noColor() && !enabled {
			a = attrFaint
		}
		if enabled {
			fg, a = t.hoverText(t.accentText, b.hover.kind == kind)
		}
		l.put(t, fg, t.bg, a, label)
		if enabled {
			b.emit(rect{x, 0, textWidth(label), 1}, hitTarget{kind: kind})
		}
	}
	control(show, shown < total, hitShowAll)
	l.pad(t, t.bg, 2)
	control(hide, shown > 0, hitHideAll)
	l.pad(t, t.bg, 1)
}

func (b *barView) reveal(id cardID) {
	_, trackW := b.trackBounds()
	mark := scrollMarkWidth(trackW)
	chips, _ := b.plan()
	for _, c := range chips {
		if cardOf(c.list.ID) != id {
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
