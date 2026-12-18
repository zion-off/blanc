package tui

import tea "charm.land/bubbletea/v2"

type helpModal struct {
	th       *theme
	lines    []string
	rows     int
	vp       viewport
	contentW int
}

func newHelpModal(th *theme, sections []helpSection, maxRows int) *helpModal {
	keyW := 0
	for _, s := range sections {
		for _, e := range s.entries {
			keyW = max(keyW, textWidth(e.keys))
		}
	}
	var lines []string
	contentW := 0
	for i, s := range sections {
		if i > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, th.onCard(th.dim, attrBold|attrUnderline, s.title))
		for _, e := range s.entries {
			lines = append(lines, th.onCard(th.accentText, attrBold, fit(e.keys, keyW))+th.onCard(th.text, 0, "  "+e.desc))
			contentW = max(contentW, keyW+2+textWidth(e.desc))
		}
	}
	lines = append(lines, "", th.onCard(th.dim, 0, "Mouse: click, double-click to edit, drag to reorder or move, wheel to scroll."))
	contentW = max(contentW, 70)
	return &helpModal{th: th, lines: lines, rows: clamp(len(lines), 1, max(1, maxRows)), contentW: contentW}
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
		title += "  (j/k to scroll)"
	}
	return modalBox(m.th, title, body, m.contentW)
}
