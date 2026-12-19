package tui

import (
	tea "charm.land/bubbletea/v2"
)

const (
	assignFieldRows    = 2*inputFieldPadRows + 1
	assignMenuFirstRow = 2 + assignFieldRows
	assignBodyRows     = assignFieldRows + 2
	assignBaseHeight   = boxChromeH + assignBodyRows
)

type assignModal struct {
	prompt *inputModal
	menu   *suggestionMenu
	hover  int
}

func newAssignModal(th *theme, title, current string, submit func(string) tea.Cmd) *assignModal {
	menu := newSuggestionMenu(th, current)
	menu.padX = inputFieldPad
	return &assignModal{
		prompt: newInputModal(th, title, "", current, true, submit),
		menu:   menu,
		hover:  noHover,
	}
}

func (m *assignModal) resize(termW, termH int) {
	m.prompt.resize(termW, termH)
	m.menu.limit(termH - assignBaseHeight)
}

func (m *assignModal) buttonRow() int { return assignMenuFirstRow + m.menu.rows() + 1 }

func (m *assignModal) update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		return m.key(msg)
	case tea.PasteMsg:
		return m.edit(msg)
	case modalMouse:
		return m.mouse(msg)
	}
	return nil, false
}

func (m *assignModal) key(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	outcome, value := m.menu.key(msg)
	switch outcome {
	case menuMoved:
		return nil, false
	case menuComplete:
		m.prompt.input.SetValue(value)
		m.prompt.input.CursorEnd()
		m.menu.filter(value)
		return nil, false
	case menuPick:
		return m.prompt.submit(value), true
	}
	return m.edit(msg)
}

func (m *assignModal) edit(msg tea.Msg) (tea.Cmd, bool) {
	cmd, done := m.prompt.update(msg)
	m.menu.filter(m.prompt.input.Value())
	return cmd, done
}

func (m *assignModal) mouse(msg modalMouse) (tea.Cmd, bool) {
	switch msg.kind {
	case mouseWheelUp:
		m.menu.scroll(-1)
		return nil, false
	case mouseWheelDown:
		m.menu.scroll(1)
		return nil, false
	}
	m.hover, m.prompt.bar.hover = noHover, noHover
	if row := msg.y - assignMenuFirstRow; row >= 0 && row < m.menu.rows() {
		idx, ok := m.menu.at(row)
		switch {
		case ok && msg.kind == mousePress:
			return m.prompt.submit(m.menu.pick(idx)), true
		case ok:
			m.hover = idx
		}
		return nil, false
	}
	if msg.y != m.buttonRow() {
		return nil, false
	}
	msg.y = inputButtonRow
	return m.prompt.update(msg)
}

func (m *assignModal) view() string {
	body := m.prompt.field(m.menu.rows() > 0)
	body = append(body, m.menu.lines(m.prompt.width, m.hover)...)
	body = append(body, "", m.prompt.bar.render())
	return modalBox(m.prompt.th, m.prompt.title, body, m.prompt.width)
}
