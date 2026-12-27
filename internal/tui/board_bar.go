package tui

import "fmt"

// boardBar is the bar of the board: its buttons, the menus of what is shown,
// and the columns off screen.
type boardBar struct{ board *boardView }

type barControl struct {
	label  string
	target hitTarget
}

// boardFit is how much of the board's bar there is room for.
type boardFit struct {
	bar                    barFit
	shortLinks, shortMenus bool
}

// reveal does nothing: the bar of the board has no chips to bring on screen.
func (boardBar) reveal(*barView, cardID) {}

// links count the columns off each side; a click brings the next one on screen.
func (bb boardBar) links(short bool) (links []barControl, width int) {
	left, right := bb.board.hiddenColumns()
	leftLabel, rightLabel := "‹ %d more", "%d more ›"
	if short {
		leftLabel, rightLabel = "‹%d", "%d›"
	}
	if left > 0 {
		links = append(links, barControl{fmt.Sprintf(leftLabel, left), hitTarget{kind: hitBoardScroll, index: -1}})
	}
	if right > 0 {
		links = append(links, barControl{fmt.Sprintf(rightLabel, right), hitTarget{kind: hitBoardScroll, index: 1}})
	}
	for _, c := range links {
		width += textWidth(c.label) + 2
	}
	return links, width
}

// menus are the buttons that open what is shown, each with how many are.
func (bb boardBar) menus(b *barView, short bool) []barControl {
	statusesName := "Statuses"
	if short {
		statusesName = "S"
	}
	statuses, allStatuses := bb.board.shownStatuses()
	return []barControl{
		b.listsMenu(short),
		{menuLabel(statusesName, statuses, allStatuses), hitTarget{kind: hitStatusesMenu}},
	}
}

func (bb boardBar) width(b *barView, f boardFit) int {
	_, links := bb.links(f.shortLinks)
	width := b.leadWidth() + b.boardSlot(f.bar) + links
	if f.bar.inspector {
		width += toggleSlot(inspectorToggleLabel)
	}
	for _, m := range bb.menus(b, f.shortMenus) {
		width += toggleSlot(m.label)
	}
	return width
}

// fit drops labels, smallest loss first, until the bar fits.
func (bb boardBar) fit(b *barView) boardFit {
	f := boardFit{bar: barFit{boardWord: true, inspector: b.ws.view().paneFits()}}
	for _, degrade := range []func(*boardFit){
		func(f *boardFit) { f.shortLinks = true },
		func(f *boardFit) { f.bar.boardWord = false },
		func(f *boardFit) { f.shortMenus = true },
		func(f *boardFit) { f.bar.inspector = false },
	} {
		if bb.width(b, f) <= b.width {
			break
		}
		degrade(&f)
	}
	return f
}

func (bb boardBar) line(b *barView) string {
	t := b.t
	f := bb.fit(b)
	var l ln
	l.pad(t, t.bg, b.leadWidth())
	b.paintBoard(&l, f.bar, true)
	l.pad(t, t.bg, 1)
	if f.bar.inspector {
		b.paintInspectorToggle(&l)
		l.pad(t, t.bg, 1)
	}
	for _, m := range bb.menus(b, f.shortMenus) {
		b.paintToggle(&l, m.label, false, b.openStyle, m.target)
		l.pad(t, t.bg, 1)
	}
	links, width := bb.links(f.shortLinks)
	l.pad(t, t.bg, b.width-l.w-width)
	for _, c := range links {
		x := l.w
		fg, a := t.hoverText(t.accentText, b.hover == c.target)
		b.emit(rect{x, 0, textWidth(c.label), 1}, c.target)
		l.put(t, fg, t.bg, a, c.label)
		l.pad(t, t.bg, 2)
	}
	l.fillTo(t, t.bg, b.width)
	return l.String()
}
