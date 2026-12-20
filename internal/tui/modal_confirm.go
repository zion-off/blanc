package tui

import (
	"log/slog"

	tea "charm.land/bubbletea/v2"
)

const confirmContentWidth = 44

type confirmSpec struct {
	title   string
	message string
	confirm string
}

type confirmModal struct {
	th        *theme
	title     string
	message   []string
	save      *saveState
	bar       *buttonBar
	guard     *buttonGuard
	log       *slog.Logger
	onConfirm func(save *saveState) tea.Cmd
}

func newConfirmModal(th *theme, spec confirmSpec, log *slog.Logger, onConfirm func(save *saveState) tea.Cmd) *confirmModal {
	save := &saveState{}
	m := &confirmModal{
		th: th, title: spec.title, message: wrapText(spec.message, confirmContentWidth), save: save,
		bar: newButtonBar(th, save.showing, spec.confirm, "Cancel"), log: log, onConfirm: onConfirm,
	}
	m.guard = newButtonGuard("confirm", m.buttonRow())
	return m
}

func (m *confirmModal) saving() saveGuard { return m.save }

func (m *confirmModal) buttonRow() int {
	return 2 + len(m.message) + m.save.noteRows()
}

func (m *confirmModal) update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch key := msg.String(); {
		case isCancelKey(msg), key == "n", key == "N", key == "q":
			return nil, true
		case key == "y", key == "Y", key == "enter":
			return m.confirm()
		}
	case modalMouse:
		return m.mouse(msg)
	}
	return nil, false
}

func (m *confirmModal) confirm() (tea.Cmd, bool) {
	return m.save.submit(func() tea.Cmd { return m.onConfirm(m.save) })
}

func (m *confirmModal) mouse(msg modalMouse) (tea.Cmd, bool) {
	m.bar.hover = noHover
	m.guard.observe(m.buttonRow())
	if msg.y != m.buttonRow() {
		return nil, false
	}
	msg = m.guard.filter(msg, m.log)
	idx := m.bar.at(msg.x)
	if msg.kind == mousePress {
		switch idx {
		case 0:
			return m.confirm()
		case 1:
			return nil, true
		}
	}
	m.bar.hover = idx
	return nil, false
}

func (m *confirmModal) view() string {
	body := make([]string, 0, len(m.message)+4)
	for _, line := range m.message {
		body = append(body, m.th.onCard(m.th.text, 0, line))
	}
	body = append(append(body, m.save.noteBlock(m.th, confirmContentWidth)...), m.bar.render(confirmContentWidth))
	return modalBox(m.th, m.title, body, confirmContentWidth)
}
