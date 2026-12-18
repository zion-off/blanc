package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

type helpModal struct {
	th       *theme
	lines    []string
	rows     int
	vp       viewport
	contentW int
}

const (
	helpKeyGap   = 1
	helpDescGap  = 3
	helpMouse    = "Mouse: click, double-click to edit, drag to reorder or move, wheel to scroll."
	helpUnbound  = "(unbound)"
	helpMinWidth = 30
)

func newHelpModal(th *theme, sections []helpSection, maxRows, maxWidth int) *helpModal {
	keyW := 0
	for _, s := range sections {
		for _, e := range s.entries {
			keyW = max(keyW, keyChipsWidth(e.keys))
		}
	}
	natural := textWidth(helpMouse)
	for _, s := range sections {
		for _, e := range s.entries {
			natural = max(natural, keyW+helpDescGap+textWidth(e.desc))
		}
	}
	contentW := clamp(natural, min(natural, helpMinWidth), max(helpMinWidth, maxWidth-boxChromeW))
	var lines []string
	for i, s := range sections {
		if i > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, th.onCard(th.accentText, attrBold, s.title))
		for _, e := range s.entries {
			var l ln
			paintKeyChips(&l, th, e.keys)
			l.pad(th, th.card, keyW-l.w+helpDescGap)
			l.put(th, th.text, th.card, 0, truncate(e.desc, max(1, contentW-l.w)))
			lines = append(lines, l.String())
		}
	}
	lines = append(lines, "", th.onCard(th.dim, 0, truncate(helpMouse, contentW)))
	return &helpModal{th: th, lines: lines, rows: clamp(len(lines), 1, max(1, maxRows)), contentW: contentW}
}

func splitKeys(keys string) []string { return strings.Split(keys, " / ") }

func keyChipsWidth(keys string) int {
	if keys == helpUnbound {
		return textWidth(keys)
	}
	parts := splitKeys(keys)
	w := helpKeyGap * (len(parts) - 1)
	for _, k := range parts {
		w += textWidth(k) + 2
	}
	return w
}

func paintKeyChips(l *ln, th *theme, keys string) {
	if keys == helpUnbound {
		l.put(th, th.faint, th.card, 0, keys)
		return
	}
	for i, k := range splitKeys(keys) {
		if i > 0 {
			l.pad(th, th.card, helpKeyGap)
		}
		l.put(th, th.text, th.fillOnCard, attrBold, " "+k+" ")
	}
}

func (m *helpModal) update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "j", "down":
			m.vp.scroll(1, m.rows, len(m.lines))
		case "k", "up":
			m.vp.scroll(-1, m.rows, len(m.lines))
		case "ctrl+d", "pgdown":
			m.vp.scroll(m.rows/2, m.rows, len(m.lines))
		case "ctrl+u", "pgup":
			m.vp.scroll(-m.rows/2, m.rows, len(m.lines))
		case "g", "home":
			m.vp.offset = 0
		case "G", "end":
			m.vp.scroll(len(m.lines), m.rows, len(m.lines))
		case "q", "?", "enter":
			return nil, true
		default:
			return nil, isCancelKey(msg)
		}
	case modalMouse:
		switch msg.kind {
		case mouseWheelUp:
			m.vp.scroll(-wheelStep, m.rows, len(m.lines))
		case mouseWheelDown:
			m.vp.scroll(wheelStep, m.rows, len(m.lines))
		}
	}
	return nil, false
}

func (m *helpModal) view() string {
	end := min(len(m.lines), m.vp.offset+m.rows)
	body := append([]string(nil), m.lines[m.vp.offset:end]...)
	title := "Keyboard shortcuts"
	if len(m.lines) > m.rows {
		title += "  ·  j/k to scroll, esc to close"
	} else {
		title += "  ·  esc to close"
	}
	return modalBox(m.th, title, body, m.contentW)
}
