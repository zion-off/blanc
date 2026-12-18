package tui

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const (
	inputContentWidth = 44
	inputButtonRow    = 5
)

type inputModal struct {
	th         *theme
	title      string
	hintText   string
	input      textinput.Model
	allowEmpty bool
	errText    string
	bar        *buttonBar
	submit     func(string) tea.Cmd
}

func newInputModal(th *theme, title, hintText, initial string, allowEmpty bool, submit func(string) tea.Cmd) *inputModal {
	input := textinput.New()
	input.Prompt = "› "
	styleInput(&input, th)
	input.CharLimit = 500
	input.SetWidth(inputContentWidth - 3)
	input.SetValue(initial)
	input.CursorEnd()
	input.Focus()
	return &inputModal{
		th: th, title: title, hintText: hintText, input: input, allowEmpty: allowEmpty,
		bar: newButtonBar(th, "OK", "Cancel"), submit: submit,
	}
}

func (m *inputModal) update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case msg.String() == "enter":
			return m.accept()
		case isCancelKey(msg):
			return nil, true
		}
		m.errText = ""
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return cmd, false
	case tea.PasteMsg:
		m.errText = ""
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return cmd, false
	case modalMouse:
		m.bar.hover = noHover
		if msg.y != inputButtonRow {
			return nil, false
		}
		idx := m.bar.at(msg.x)
		if msg.kind == mousePress {
			switch idx {
			case 0:
				return m.accept()
			case 1:
				return nil, true
			}
		}
		m.bar.hover = idx
	}
	return nil, false
}

func (m *inputModal) accept() (tea.Cmd, bool) {
	value := strings.TrimSpace(m.input.Value())
	if value == "" && !m.allowEmpty {
		m.errText = "This cannot be empty."
		return nil, false
	}
	return m.submit(value), true
}

func (m *inputModal) view() string {
	t := m.th
	note, noteFg := m.hintText, t.dim
	if m.errText != "" {
		note, noteFg = m.errText, t.blocked
	}
	body := []string{m.input.View(), t.onCard(noteFg, 0, fit(note, inputContentWidth)), "", m.bar.render()}
	return modalBox(t, m.title, body, inputContentWidth)
}

func styleInput(input *textinput.Model, th *theme) {
	styles := input.Styles()
	styles.Cursor.Blink = false
	styles.Cursor.Color = th.accentText
	prompt := lipgloss.NewStyle().Foreground(th.accentText).Background(th.card)
	text := lipgloss.NewStyle().Foreground(th.text).Background(th.card)
	placeholder := lipgloss.NewStyle().Foreground(th.dim).Background(th.card)
	for _, state := range []*textinput.StyleState{&styles.Focused, &styles.Blurred} {
		state.Prompt, state.Text, state.Placeholder = prompt, text, placeholder
	}
	input.SetStyles(styles)
}
