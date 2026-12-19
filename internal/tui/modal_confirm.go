package tui

import tea "charm.land/bubbletea/v2"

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
	bar       *buttonBar
	buttonRow int
	onConfirm func() tea.Cmd
}

func newConfirmModal(th *theme, spec confirmSpec, onConfirm func() tea.Cmd) *confirmModal {
	lines := wrapText(spec.message, confirmContentWidth)
	return &confirmModal{
		th: th, title: spec.title, message: lines,
		bar:       newButtonBar(th, never, spec.confirm, "Cancel"),
		buttonRow: 2 + len(lines) + 1,
		onConfirm: onConfirm,
	}
}

func (m *confirmModal) update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "y", "Y", "enter":
			return m.onConfirm(), true
		case "n", "N", "q":
			return nil, true
		}
		return nil, isCancelKey(msg)
	case modalMouse:
		m.bar.hover = noHover
		if msg.y != m.buttonRow {
			return nil, false
		}
		idx := m.bar.at(msg.x)
		if msg.kind == mousePress {
			switch idx {
			case 0:
				return m.onConfirm(), true
			case 1:
				return nil, true
			}
		}
		m.bar.hover = idx
	}
	return nil, false
}

func (m *confirmModal) view() string {
	body := make([]string, 0, len(m.message)+2)
	for _, line := range m.message {
		body = append(body, m.th.onCard(m.th.text, 0, line))
	}
	body = append(body, "", m.bar.render())
	return modalBox(m.th, m.title, body, confirmContentWidth)
}
