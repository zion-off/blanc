package tui

import (
	"image/color"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
)

type helpModal struct {
	th       *theme
	surface  color.Color
	sections []helpSection
	colW     int
	lines    []string
	rows     int
	vp       viewport
	contentW int
	query    []rune
	typing   bool
}

const (
	helpKeyGap    = 1
	helpChipPad   = 2
	helpDescGap   = 3
	helpMinDesc   = 16
	helpMouse     = "Mouse: click, double-click to edit, drag to reorder or move, wheel to scroll."
	helpUnbound   = "(unbound)"
	helpMinWidth  = 30
	helpSearchRow = 2
	helpSearchPad = 2
	helpListInset = 4
)

func helpSurface(th *theme) color.Color {
	if th.noColor() {
		return th.card
	}
	return th.fillOnCard
}

func newHelpModal(th *theme, sections []helpSection, maxRows, maxWidth int) *helpModal {
	m := &helpModal{th: th, surface: helpSurface(th), sections: sections}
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
	m.contentW = clamp(natural, min(natural, helpMinWidth), max(helpMinWidth, maxWidth-boxChromeW))
	m.colW = min(keyW, max(textWidth(helpUnbound), m.contentW-helpDescGap-helpMinDesc))
	m.lines = m.render("")
	m.rows = clamp(len(m.lines), 1, max(1, maxRows-helpListInset))
	return m
}

func (*helpModal) centeredOnWindow() {}

func (m *helpModal) render(query string) []string {
	th, surface := m.th, m.surface
	var lines []string
	for _, s := range m.sections {
		entries := matchingEntries(s, query)
		if len(entries) == 0 {
			continue
		}
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, th.paint(th.accentText, surface, attrBold, s.title))
		for _, e := range entries {
			lines = append(lines, m.entryLines(e)...)
		}
	}
	if query != "" {
		if len(lines) == 0 {
			lines = append(lines, th.paint(th.dim, surface, 0, truncate("No shortcuts match “"+query+"”.", m.contentW)))
		}
		return lines
	}
	return append(lines, "", th.paint(th.dim, surface, 0, truncate(helpMouse, m.contentW)))
}

func (m *helpModal) entryLines(e helpEntry) []string {
	th, surface := m.th, m.surface
	rows := chipRows(e.keys, m.colW)
	out := make([]string, 0, len(rows))
	for i, keys := range rows {
		var l ln
		paintKeyChips(&l, th, surface, keys)
		if i == 0 {
			l.pad(th, surface, m.colW-l.w+helpDescGap)
			l.put(th, th.text, surface, 0, truncate(e.desc, max(1, m.contentW-l.w)))
		}
		out = append(out, l.String())
	}
	return out
}

func chipRows(keys []string, width int) [][]string {
	var rows [][]string
	var row []string
	w := 0
	for _, k := range keys {
		k = truncate(k, max(1, width-helpChipPad))
		kw := textWidth(k) + helpChipPad
		if len(row) > 0 && w+helpKeyGap+kw > width {
			rows, row, w = append(rows, row), nil, 0
		}
		if len(row) > 0 {
			w += helpKeyGap
		}
		row, w = append(row, k), w+kw
	}
	return append(rows, row)
}

func matchingEntries(s helpSection, query string) []helpEntry {
	if query == "" || strings.Contains(strings.ToLower(s.title), query) {
		return s.entries
	}
	var out []helpEntry
	for _, e := range s.entries {
		if e.keyMatches(query) || strings.Contains(strings.ToLower(e.desc), query) {
			out = append(out, e)
		}
	}
	return out
}

func (m *helpModal) search() {
	m.lines = m.render(strings.ToLower(strings.TrimSpace(string(m.query))))
	m.vp.offset = 0
}

func (e helpEntry) keyMatches(query string) bool {
	return slices.ContainsFunc(e.keys, func(k string) bool { return strings.Contains(strings.ToLower(k), query) })
}

func keyChipsWidth(keys []string) int {
	if len(keys) == 0 {
		return textWidth(helpUnbound)
	}
	w := helpKeyGap * (len(keys) - 1)
	for _, k := range keys {
		w += textWidth(k) + helpChipPad
	}
	return w
}

func paintKeyChips(l *ln, th *theme, surface color.Color, keys []string) {
	if len(keys) == 0 {
		l.put(th, th.faint, surface, 0, helpUnbound)
		return
	}
	chip := th.card
	if th.noColor() {
		chip = surface
	}
	for i, k := range keys {
		if i > 0 {
			l.pad(th, surface, helpKeyGap)
		}
		l.put(th, th.text, chip, attrBold, " "+k+" ")
	}
}

func (m *helpModal) update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if m.typing {
			m.typeKey(msg)
			return nil, false
		}
		return m.browseKey(msg)
	case modalMouse:
		switch {
		case msg.kind == mouseWheelUp:
			m.vp.scroll(-wheelStep, m.rows, len(m.lines))
		case msg.kind == mouseWheelDown:
			m.vp.scroll(wheelStep, m.rows, len(m.lines))
		case msg.kind == mousePress && msg.y >= helpSearchRow && msg.y < helpSearchRow+3:
			m.typing = true
		}
	}
	return nil, false
}

func (m *helpModal) browseKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	switch msg.String() {
	case "/":
		m.typing = true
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
	case "esc":
		if len(m.query) == 0 {
			return nil, true
		}
		m.query = nil
		m.search()
	case "q", "?", "enter", "ctrl+c":
		return nil, true
	}
	return nil, false
}

func (m *helpModal) typeKey(msg tea.KeyPressMsg) {
	switch msg.String() {
	case "enter":
		m.typing = false
	case "esc", "ctrl+c":
		m.typing = false
		if len(m.query) > 0 {
			m.query = nil
			m.search()
		}
	case "backspace":
		if len(m.query) > 0 {
			m.query = m.query[:len(m.query)-1]
			m.search()
		}
	case "ctrl+u":
		m.query = nil
		m.search()
	default:
		if msg.Text != "" {
			m.query = append(m.query, []rune(msg.Text)...)
			m.search()
		}
	}
}

func (m *helpModal) searchRows() []string {
	th := m.th
	field := th.card
	var l ln
	l.pad(th, field, helpSearchPad)
	l.put(th, th.accentText, field, attrBold, "/")
	switch {
	case len(m.query) == 0 && !m.typing:
		l.put(th, th.dim, field, 0, " Search shortcuts")
	default:
		l.put(th, th.text, field, 0, " "+string(m.query))
		if m.typing {
			l.put(th, th.accentText, field, 0, "▏")
		}
	}
	l.fillTo(th, field, m.contentW)
	return []string{
		th.halfPadRow(field, m.surface, lowerHalfBlock, m.contentW),
		l.String(),
		th.halfPadRow(field, m.surface, upperHalfBlock, m.contentW),
	}
}

func (m *helpModal) view() string {
	end := min(len(m.lines), m.vp.offset+m.rows)
	list := append([]string(nil), m.lines[m.vp.offset:end]...)
	for len(list) < m.rows {
		list = append(list, "")
	}
	body := append(m.searchRows(), "")
	body = append(body, list...)
	title := "Keyboard shortcuts"
	switch {
	case m.typing:
		title += "  ·  enter to keep, esc to clear"
	case len(m.lines) > m.rows:
		title += "  ·  / to search, j/k to scroll, esc to close"
	default:
		title += "  ·  / to search, esc to close"
	}
	if m.th.noColor() {
		return modalBox(m.th, title, body, m.contentW)
	}
	return strings.Join(m.th.panelLines(title, body, m.contentW, m.surface), "\n")
}
