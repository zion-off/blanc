package tui

import (
	"image/color"
	"strings"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

const (
	peekMaxWidth = 72
	peekMaxNotes = 8
)

type peekFacts struct {
	item   domain.Item
	status domain.Status
	list   string
	now    time.Time
}

type itemPeek struct {
	anchoredBox
	th    *theme
	facts peekFacts
	rows  []string
}

func newItemPeek(th *theme, listID, itemID int64, anchor rect) *itemPeek {
	return &itemPeek{anchoredBox: anchoredBox{listID: listID, itemID: itemID, on: hitRow, anchor: anchor}, th: th}
}

func (p *itemPeek) place(screenW, screenH int, facts peekFacts) {
	p.facts = facts
	width := min(peekMaxWidth, max(p.anchor.w, overlayMinWidth), screenW)
	p.rows = p.build(width-2*overlayPadX, screenH-2*overlayPadY)
	p.placeNear(width, len(p.rows)+2*overlayPadY, screenW, screenH, false)
}

func (p *itemPeek) build(cw, room int) []string {
	it, t := p.facts.item, p.th
	var rows []string
	add := func(fg color.Color, a attr, text string) {
		rows = append(rows, p.row(cw, func(l *ln) { l.put(t, fg, t.fillOnCard, a, text) }))
	}
	field := func(label string, fg color.Color, value string) {
		rows = append(rows, p.row(cw, func(l *ln) {
			l.put(t, t.dim, t.fillOnCard, 0, labelCell(label))
			l.put(t, fg, t.fillOnCard, 0, fit(value, cw-inspectorLabelW))
		}))
	}
	for _, line := range capLines(wrapText(it.Title, cw), inspectorMaxTitle, cw) {
		add(t.text, attrBold, line)
	}
	rows = append(rows, p.row(cw, func(*ln) {}))
	field("status", t.statusColor(p.facts.status), p.facts.status.Name)
	field("assignee", t.text, assigneeText(it))
	for _, r := range detailRows(it, p.facts.list, p.facts.now) {
		field(r.label, t.text, r.value)
	}
	add(t.line, 0, repeat("─", cw))
	if strings.TrimSpace(it.Notes) == "" {
		add(t.dim, 0, noNotesLabel)
		return rows
	}
	for _, line := range capLines(wrapText(it.Notes, cw), min(peekMaxNotes, max(1, room-len(rows))), cw) {
		add(t.text, 0, line)
	}
	return rows
}

func capLines(lines []string, limit, width int) []string {
	if len(lines) <= limit {
		return lines
	}
	lines = lines[:limit]
	lines[limit-1] = truncate(lines[limit-1]+"…", width)
	return lines
}

func (p *itemPeek) row(cw int, paint func(l *ln)) string {
	t := p.th
	edge := t.paint(nil, t.fillOnCard, 0, spaces(overlayPadX))
	var l ln
	paint(&l)
	l.fillTo(t, t.fillOnCard, cw)
	return edge + l.String() + edge
}

func (p *itemPeek) lines() []string {
	blank := p.th.paint(nil, p.th.fillOnCard, 0, spaces(p.box.w))
	out := make([]string, 0, len(p.rows)+2*overlayPadY)
	for range overlayPadY {
		out = append(out, blank)
	}
	out = append(out, p.rows...)
	for range overlayPadY {
		out = append(out, blank)
	}
	return out[:min(len(out), p.box.h)]
}
