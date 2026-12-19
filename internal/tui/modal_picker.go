package tui

import (
	"image/color"
	"slices"

	tea "charm.land/bubbletea/v2"
)

const (
	pickerContentWidth = 36
	pickerMaxRows      = 10
	pickerFirstRow     = 2
	pickerPadX         = 1
)

type pickerOption struct {
	label string
	glyph string
	color color.Color
}

type pickerModal struct {
	closeHook
	th            *theme
	title         string
	options       []pickerOption
	loading       bool
	loadingReport string
	cursor        int
	hover         int
	maxRows       int
	glyphs        bool
	vp            viewport
	save          *noticeSave
	onPick        func(save *noticeSave, index int) tea.Cmd
}

func newPickerModal(th *theme, title string, options []pickerOption, cursor int, onPick func(save *noticeSave, index int) tea.Cmd) *pickerModal {
	m := &pickerModal{th: th, title: title, maxRows: pickerMaxRows, save: &noticeSave{}}
	m.fill(options, cursor, onPick)
	return m
}

func newLoadingPickerModal(th *theme, title string, onClose func()) *pickerModal {
	return &pickerModal{closeHook: closeHook(onClose), th: th, title: title, loading: true, hover: noHover, maxRows: pickerMaxRows, save: &noticeSave{}}
}

func (m *pickerModal) saving() saveGuard { return m.save }

func (m *pickerModal) fill(options []pickerOption, cursor int, onPick func(save *noticeSave, index int) tea.Cmd) {
	m.options, m.onPick, m.loading, m.closeHook = options, onPick, false, nil
	m.cursor, m.hover, m.vp = clamp(cursor, 0, len(options)-1), noHover, viewport{}
	m.glyphs = slices.ContainsFunc(options, func(o pickerOption) bool { return o.glyph != "" })
	m.vp.reveal(m.cursor, m.rows(), len(options))
}

func (m *pickerModal) showLoadingReport(report string) { m.loadingReport = report }

func (m *pickerModal) resize(_, termH int) {
	m.maxRows = clamp(termH-boxChromeH, 1, pickerMaxRows)
	m.vp.reveal(m.cursor, m.rows(), len(m.options))
}

func (m *pickerModal) rows() int {
	if m.loading {
		return 1
	}
	return min(len(m.options), m.maxRows)
}

func (m *pickerModal) update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		return m.key(msg)
	case modalMouse:
		return m.mouse(msg)
	}
	return nil, false
}

func (m *pickerModal) key(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	closing := msg.String() == "q" || isCancelKey(msg)
	if m.loading || closing {
		return nil, closing
	}
	switch msg.String() {
	case "j", "down", "ctrl+n":
		m.cursor = clamp(m.cursor+1, 0, len(m.options)-1)
	case "k", "up", "ctrl+p":
		m.cursor = clamp(m.cursor-1, 0, len(m.options)-1)
	case "g", "home":
		m.cursor = 0
	case "G", "end":
		m.cursor = len(m.options) - 1
	case "enter", "space":
		return m.pick()
	default:
		return nil, false
	}
	m.vp.reveal(m.cursor, m.rows(), len(m.options))
	return nil, false
}

func (m *pickerModal) pick() (tea.Cmd, bool) {
	return m.save.submit(func() tea.Cmd { return m.onPick(m.save, m.cursor) })
}

func (m *pickerModal) mouse(msg modalMouse) (tea.Cmd, bool) {
	if m.loading {
		return nil, false
	}
	switch msg.kind {
	case mouseWheelUp:
		m.vp.scroll(-1, m.rows(), len(m.options))
		return nil, false
	case mouseWheelDown:
		m.vp.scroll(1, m.rows(), len(m.options))
		return nil, false
	}
	idx := m.vp.offset + msg.y - pickerFirstRow
	inside := msg.y >= pickerFirstRow && msg.y < pickerFirstRow+m.rows() && idx < len(m.options)
	m.hover = noHover
	if !inside {
		return nil, false
	}
	if msg.kind == mousePress {
		m.cursor = idx
		return m.pick()
	}
	m.hover = idx
	return nil, false
}

func (m *pickerModal) view() string {
	if m.loading {
		return modalBox(m.th, m.title, []string{paintLoading(m.th, m.th.card, pickerPadX, pickerContentWidth, m.loadingReport)}, pickerContentWidth)
	}
	body := make([]string, 0, m.rows())
	for i := range m.rows() {
		body = append(body, m.row(m.vp.offset+i))
	}
	return modalBox(m.th, m.title, body, pickerContentWidth)
}

func (m *pickerModal) row(idx int) string {
	t := m.th
	opt := m.options[idx]
	bg, fg, a := t.card, t.text, attr(0)
	switch {
	case idx == m.cursor && !t.noColor():
		bg, fg = t.accent, t.onAccent
	case idx == m.cursor:
		a = attrReverse
	case idx == m.hover:
		bg = t.hover
	}
	color := opt.color
	if color == nil || idx == m.cursor && !t.noColor() {
		color = fg
	}
	var l ln
	l.put(t, fg, bg, a, spaces(pickerPadX))
	labelW := pickerContentWidth - pickerPadX
	if m.glyphs {
		glyph := opt.glyph
		if glyph == "" {
			glyph = " "
		}
		l.put(t, color, bg, a, glyph+" ")
		labelW -= 2
	}
	label := truncate(opt.label, labelW)
	l.put(t, fg, bg, a, label)
	if progress := m.save.progress(); progress != "" && idx == m.cursor && textWidth(label) < labelW {
		dimFg, dimAttr := t.dim, a
		if t.noColor() {
			dimAttr |= attrFaint
		}
		l.put(t, dimFg, bg, dimAttr, truncate(progressGap+progress, labelW-textWidth(label)))
	}
	l.fillTo(t, bg, pickerContentWidth)
	return l.String()
}
