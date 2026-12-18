package tui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/domain"
)

const (
	popoverMinWidth = 30
	popoverMaxKeys  = 8
)

type statusPopover struct {
	th       *theme
	listID   int64
	itemID   int64
	title    string
	current  string
	statuses []domain.Status
	cursor   int
	hover    int
	anchor   rect
	box      rect
}

func newStatusPopover(th *theme, listID int64, item domain.Item, statuses []domain.Status, anchor rect) *statusPopover {
	p := &statusPopover{th: th, listID: listID, itemID: item.ID, title: item.Title, current: item.Status, statuses: statuses, hover: noHover, anchor: anchor}
	for i, s := range statuses {
		if s.Key == item.Status {
			p.cursor = i
		}
	}
	return p
}

func (p *statusPopover) optionCount() int { return len(p.statuses) + 1 }

func (p *statusPopover) width() int {
	w := popoverMinWidth
	for _, s := range p.statuses {
		w = max(w, textWidth(s.Name)+8)
	}
	return w
}

func (p *statusPopover) height() int { return 1 + 1 + len(p.statuses) + 1 + 1 + 1 }

func (p *statusPopover) place(screenW, screenH int) {
	w, h := p.width(), p.height()
	x := clamp(p.anchor.x+p.anchor.w-w, 0, max(0, screenW-w))
	y := p.anchor.y + 1
	if y+h > screenH-1 {
		y = p.anchor.y - h
	}
	y = clamp(y, 0, max(0, screenH-h))
	p.box = rect{x, y, w, min(h, screenH)}
}

func (p *statusPopover) optionRect(i int) rect {
	y := p.box.y + 2 + i
	if i == len(p.statuses) {
		y++
	}
	return rect{p.box.x + 1, y, p.box.w - 2, 1}
}

func (p *statusPopover) emit(hits *hitMap) {
	hits.add(rect{0, 0, 1 << 16, 1 << 16}, hitTarget{kind: hitBlocker, index: 1})
	hits.add(p.box, hitTarget{kind: hitBlocker})
	for i := range p.optionCount() {
		hits.add(p.optionRect(i), hitTarget{kind: hitPopoverOption, index: i})
	}
}

type popoverResult int

const (
	popoverOpen popoverResult = iota
	popoverClosed
	popoverPicked
)

func (p *statusPopover) key(msg tea.KeyPressMsg) (popoverResult, int) {
	switch k := msg.String(); k {
	case "esc", "ctrl+c", "s", "q":
		return popoverClosed, 0
	case "j", "down", "ctrl+n":
		p.cursor = min(p.optionCount()-1, p.cursor+1)
	case "k", "up", "ctrl+p":
		p.cursor = max(0, p.cursor-1)
	case "enter", "space":
		return popoverPicked, p.cursor
	default:
		if len(k) == 1 && k[0] >= '1' && k[0] <= '0'+popoverMaxKeys {
			if n := int(k[0] - '1'); n < len(p.statuses) {
				return popoverPicked, n
			}
		}
	}
	return popoverOpen, 0
}

func (p *statusPopover) lines() []string {
	t := p.th
	cw := p.box.w - 4
	row := func(content string) string {
		side := t.paint(t.accent, t.card, 0, t.corners.v)
		return side + t.cardPad(1) + content + t.cardPad(cw-textWidth(content)) + t.cardPad(1) + side
	}
	out := []string{t.paint(t.accent, t.card, 0, t.corners.top(p.box.w))}
	out = append(out, row(t.onCard(t.dim, 0, fit("Status · "+p.title, cw))))
	for i, s := range p.statuses {
		out = append(out, row(p.option(i, s, cw)))
	}
	out = append(out, row(t.onCard(t.line, 0, repeat("─", cw))))
	out = append(out, row(p.newStatusRow(cw)))
	return append(out, t.paint(t.accent, t.card, 0, t.corners.bottom(p.box.w)))
}

func repeat(s string, n int) string {
	var b []byte
	for range max(0, n) {
		b = append(b, s...)
	}
	return string(b)
}

func (p *statusPopover) option(i int, s domain.Status, cw int) string {
	t := p.th
	bg, fg, a := t.card, t.statusColor(s), attr(0)
	switch {
	case i == p.cursor && !t.noColor():
		bg, fg = t.accent, t.onAccent
	case i == p.cursor:
		a = attrReverse
	case i == p.hover:
		bg = t.hover
	}
	mark := "  "
	if s.Key == p.current {
		mark = "✓ "
	}
	number := " "
	if i < popoverMaxKeys {
		number = fmt.Sprint(i + 1)
	}
	var l ln
	l.put(t, t.dim, bg, a, number+" ")
	if i == p.cursor && !t.noColor() {
		l.put(t, t.onAccent, bg, a, mark)
	} else {
		l.put(t, t.text, bg, a, mark)
	}
	l.put(t, fg, bg, a, fit(s.Name, cw-4))
	l.fillTo(t, bg, cw)
	return l.String()
}

func (p *statusPopover) newStatusRow(cw int) string {
	t := p.th
	i := len(p.statuses)
	bg, fg, a := t.card, t.text, attr(0)
	switch {
	case i == p.cursor && !t.noColor():
		bg, fg = t.accent, t.onAccent
	case i == p.cursor:
		a = attrReverse
	case i == p.hover:
		bg = t.hover
	}
	var l ln
	l.put(t, fg, bg, a, "  ＋ New status…")
	l.fillTo(t, bg, cw)
	return l.String()
}
