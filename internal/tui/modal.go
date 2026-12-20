package tui

import (
	"image/color"
	"log/slog"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
)

const (
	boxInsetX        = 2
	boxInsetY        = 1
	boxChromeW       = 4
	boxChromeH       = 4
	dialogMinContent = minScreenWidth - boxChromeW
)

type modal interface {
	update(msg tea.Msg) (tea.Cmd, bool)
	view() string
}

type resizable interface {
	resize(termW, termH int)
}

type closable interface {
	closed()
}

type closeHook func()

func (h closeHook) closed() {
	if h != nil {
		h()
	}
}

type windowCentered interface {
	centeredOnWindow()
}

func placeModal(ws *workspace, m modal, termW, termH, boxW, boxH int) rect {
	if _, ok := m.(windowCentered); ok {
		return centeredIn(rect{0, 0, termW, termH}, termW, termH, boxW, boxH)
	}
	return ws.modalRect(termW, termH, boxW, boxH)
}

type modalStack struct {
	stack []modal
	w, h  int
}

func (s *modalStack) open() bool { return len(s.stack) > 0 }

func (s *modalStack) has(m modal) bool { return slices.Contains(s.stack, m) }

func (s *modalStack) push(m modal) {
	s.fit(m)
	if sv, ok := m.(saver); ok {
		sv.saving().whenSaved(func() { s.remove(m) })
	}
	s.stack = append(s.stack, m)
}

func (s *modalStack) setSize(w, h int) {
	s.w, s.h = w, h
	for _, m := range s.stack {
		s.fit(m)
	}
}

func (s *modalStack) fit(m modal) {
	if r, ok := m.(resizable); ok && s.w > 0 && s.h > 0 {
		r.resize(s.w, s.h)
	}
}

func dialogWidth(termW, natural int) int {
	return clamp(termW-boxChromeW, min(natural, dialogMinContent), natural)
}

func (s *modalStack) top() modal {
	if len(s.stack) == 0 {
		return nil
	}
	return s.stack[len(s.stack)-1]
}

func (s *modalStack) update(msg tea.Msg) tea.Cmd {
	target := s.top()
	if target == nil {
		return nil
	}
	if sv, ok := target.(saver); ok && !admitted(sv.saving(), msg, func() { s.remove(target) }) {
		return nil
	}
	cmd, done := target.update(msg)
	if done {
		s.remove(target)
	}
	return cmd
}

func (s *modalStack) remove(target modal) {
	for i, m := range s.stack {
		if m == target {
			s.stack = append(s.stack[:i], s.stack[i+1:]...)
			if sv, ok := m.(saver); ok {
				sv.saving().cancel()
			}
			if c, ok := m.(closable); ok {
				c.closed()
			}
			return
		}
	}
}

func (s *modalStack) cancelTop() {
	if top := s.top(); top != nil {
		s.remove(top)
	}
}

func (t *theme) onCard(fg color.Color, a attr, s string) string { return t.paint(fg, t.card, a, s) }

func (t *theme) cardPad(n int) string { return t.paint(nil, t.card, 0, spaces(n)) }

func (t *theme) boxLines(title string, body []string, cw int) []string {
	border := t.faint
	side := t.paint(border, t.card, 0, t.corners.v)
	row := func(content string) string {
		return side + t.cardPad(1) + content + t.cardPad(cw-textWidth(content)) + t.cardPad(1) + side
	}
	lines := []string{t.paint(border, t.card, 0, t.corners.top(cw+4))}
	lines = append(lines, row(t.onCard(t.text, attrBold, fit(title, cw))), row(""))
	for _, b := range body {
		lines = append(lines, row(b))
	}
	return append(lines, t.paint(border, t.card, 0, t.corners.bottom(cw+4)))
}

func (t *theme) panelLines(title string, body []string, cw int, surface color.Color) []string {
	blank := t.paint(nil, surface, 0, spaces(cw+boxChromeW))
	edge := t.paint(nil, surface, 0, spaces(boxInsetX))
	row := func(content string) string {
		return edge + content + t.paint(nil, surface, 0, spaces(cw-textWidth(content))) + edge
	}
	lines := []string{blank, row(t.paint(t.text, surface, attrBold, fit(title, cw))), row("")}
	for _, b := range body {
		lines = append(lines, row(b))
	}
	return append(lines, blank)
}

func (t *theme) halfPadRow(fill, surface color.Color, block string, width int) string {
	if t.noColor() {
		return t.paint(nil, surface, 0, spaces(width))
	}
	return t.paint(fill, surface, 0, strings.Repeat(block, width))
}

func modalBox(t *theme, title string, body []string, cw int) string {
	if t.noColor() {
		return strings.Join(t.boxLines(title, body, cw), "\n")
	}
	return strings.Join(t.panelLines(title, body, cw, t.card), "\n")
}

func (l *ln) chip(t *theme, surface, fill, fg color.Color, a attr, label string) {
	if fill == nil {
		l.put(t, fg, surface, a, "  "+label+"  ")
		return
	}
	if t.corners.rounded() {
		l.put(t, fill, surface, 0, t.corners.capL)
		l.put(t, fg, fill, a, " "+label+" ")
		l.put(t, fill, surface, 0, t.corners.capR)
		return
	}
	l.put(t, fg, fill, a, "  "+label+"  ")
}

type buttonBar struct {
	th     *theme
	dimmed func() bool
	labels []string
	hover  int
	spans  []span
}

func newButtonBar(th *theme, dimmed func() bool, labels ...string) *buttonBar {
	return &buttonBar{th: th, dimmed: dimmed, labels: labels, hover: noHover}
}

func (b *buttonBar) render(width int) string {
	t := b.th
	var l ln
	b.spans = b.spans[:0]
	for i, label := range b.labels {
		if i > 0 {
			l.pad(t, t.card, 1)
		}
		start := l.w
		fill, fg := t.fillOnCard, t.text
		var a attr = attrBold
		switch {
		case b.dimmed():
			fg, a = t.dim, 0
		case i == 0:
			fill, fg = t.accent, t.onAccent
		}
		if i == b.hover {
			if t.noColor() {
				a |= attrUnderline
			} else {
				fill = t.glow(fill)
			}
		}
		l.chip(t, t.card, fill, fg, a, label)
		b.spans = append(b.spans, span{start, l.w})
	}
	lead := max(0, width-l.w)
	for i := range b.spans {
		b.spans[i].start += lead
		b.spans[i].end += lead
	}
	return t.cardPad(lead) + l.String()
}

func (b *buttonBar) at(x int) int {
	for i, s := range b.spans {
		if x >= s.start && x < s.end {
			return i
		}
	}
	return noHover
}

func isCancelKey(msg tea.KeyPressMsg) bool {
	switch msg.String() {
	case "esc", "ctrl+c":
		return true
	}
	return false
}

type buttonGuard struct {
	dialog string
	row    int
	seen   int
}

func newButtonGuard(dialog string, row int) *buttonGuard {
	return &buttonGuard{dialog: dialog, row: row, seen: row}
}

func (g *buttonGuard) observe(row int) { g.seen, g.row = g.row, row }

func (g *buttonGuard) filter(msg modalMouse, log *slog.Logger) modalMouse {
	if msg.kind == mousePress && g.seen != g.row {
		log.Debug("dialog button press only pointed; the buttons may have moved under the pointer", "dialog", g.dialog, "button_row", g.row, "seen_row", g.seen)
		msg.kind = mouseMotion
	}
	return msg
}
