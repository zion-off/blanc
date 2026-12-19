package tui

import (
	"log/slog"

	tea "charm.land/bubbletea/v2"
)

const (
	assignFieldRows    = 2*inputFieldPadRows + 1
	assignMenuFirstRow = 2 + assignFieldRows
	assignBodyRows     = assignFieldRows + 2
	assignBaseHeight   = boxChromeH + assignBodyRows
)

type assignModal struct {
	closeHook
	prompt      *inputModal
	menu        *suggestionMenu
	seenButtons int
	log         *slog.Logger
}

func newAssignModal(th *theme, title, current string, submit func(string) tea.Cmd, log *slog.Logger) *assignModal {
	menu := newSuggestionMenu(th, current)
	menu.padX = inputFieldPad
	m := &assignModal{
		prompt: newInputModal(th, inputSpec{title: title, initial: current, allowEmpty: true}, func(_ *saveState, value string) tea.Cmd { return submit(value) }),
		menu:   menu,
		log:    log,
	}
	m.seenButtons = m.buttonRow()
	return m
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
		return m.prompt.submit(m.prompt.save, value), true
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
	m.prompt.bar.hover = noHover
	seen := m.seenButtons
	m.seenButtons = m.buttonRow()
	if row := msg.y - assignMenuFirstRow; row >= 0 && row < m.menu.rows() {
		return m.menuMouse(msg, row)
	}
	m.menu.pointAt(noHover)
	if msg.y != m.buttonRow() {
		return nil, false
	}
	if msg.kind == mousePress && seen != m.buttonRow() {
		m.log.Debug("assign dialog button press only pointed; the buttons may have moved under the pointer", "button_row", m.buttonRow(), "seen_row", seen)
		msg.kind = mouseMotion
	}
	msg.y = inputButtonRow
	return m.prompt.update(msg)
}

func (m *assignModal) menuMouse(msg modalMouse, row int) (tea.Cmd, bool) {
	idx, ok := m.menu.at(row)
	switch {
	case !ok:
		m.menu.pointAt(noHover)
	case msg.kind != mousePress:
		m.menu.pointAt(idx)
	default:
		assignee, picked := m.menu.pickAt(idx)
		if picked {
			return m.prompt.submit(m.prompt.save, assignee), true
		}
		m.menu.refusePick(m.log, idx)
	}
	return nil, false
}

func (m *assignModal) view() string {
	body := m.prompt.field(m.menu.rows() > 0)
	body = append(body, m.menu.lines(m.prompt.width, m.menu.pointed())...)
	body = append(body, "", m.prompt.bar.render())
	return modalBox(m.prompt.th, m.prompt.spec.title, body, m.prompt.width)
}
