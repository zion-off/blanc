package tui

import (
	"image/color"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const (
	inputContentWidth = 40
	inputCharLimit    = 500
	lowerHalfBlock    = "▄"
	upperHalfBlock    = "▀"
	inputFieldPad     = 2
	inputFieldPadRows = 1
	inputButtonRow    = 5 + 2*inputFieldPadRows
)

type inputSpec struct {
	title      string
	hint       string
	initial    string
	allowEmpty bool
}

type inputModal struct {
	th     *theme
	spec   inputSpec
	input  textinput.Model
	save   *saveState
	bar    *buttonBar
	submit func(save *saveState, value string) tea.Cmd
	width  int
}

func newInputModal(th *theme, spec inputSpec, submit func(save *saveState, value string) tea.Cmd) *inputModal {
	input := newLineInput(th, spec.initial)
	input.CharLimit = inputCharLimit
	input.Focus()
	save := &saveState{}
	m := &inputModal{
		th: th, spec: spec, input: input, save: save,
		bar: newButtonBar(th, save.showing, "OK", "Cancel"), submit: submit,
	}
	m.setWidth(inputContentWidth)
	return m
}

func (m *inputModal) saving() saveGuard { return m.save }

func newLineInput(th *theme, initial string) textinput.Model {
	input := textinput.New()
	input.Prompt = ""
	styleInputOn(&input, th, th.fillOnCard)
	input.SetValue(initial)
	input.CursorEnd()
	return input
}

func (m *inputModal) resize(termW, _ int) { m.setWidth(dialogWidth(termW, inputContentWidth)) }

func (m *inputModal) setWidth(w int) {
	m.width = w
	sizeInput(&m.input, w-2*inputFieldPad-1)
}

func sizeInput(in *textinput.Model, width int) {
	in.SetWidth(width)
	pos := in.Position()
	in.CursorEnd()
	in.SetCursor(pos)
}

func (m *inputModal) update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case isCancelKey(msg):
			return nil, true
		case msg.String() == "enter":
			return m.accept()
		}
		return m.edit(msg), false
	case tea.PasteMsg:
		return m.edit(msg), false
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

func (m *inputModal) edit(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return cmd
}

func (m *inputModal) accept() (tea.Cmd, bool) {
	value := strings.TrimSpace(m.input.Value())
	if value == "" && !m.spec.allowEmpty {
		m.save.reject("This cannot be empty.")
		return nil, false
	}
	return m.save.submit(func() tea.Cmd { return m.submit(m.save, value) })
}

func (m *inputModal) view() string {
	body := append(m.field(false), m.save.noteLine(m.th, m.spec.hint, m.width), "", m.bar.render(m.width))
	return modalBox(m.th, m.spec.title, body, m.width)
}

func (m *inputModal) field(attached bool) []string {
	fill := m.th.fillOnCard
	edge := m.th.paint(nil, fill, 0, spaces(inputFieldPad))
	rows := make([]string, 0, 1+2*inputFieldPadRows)
	for range inputFieldPadRows {
		rows = append(rows, m.halfPadRow(fill, lowerHalfBlock))
	}
	input := m.input
	if m.save.busy() {
		input.Blur()
	}
	rows = append(rows, edge+input.View()+edge)
	for range inputFieldPadRows {
		if attached {
			rows = append(rows, m.th.paint(nil, fill, 0, spaces(m.width)))
			continue
		}
		rows = append(rows, m.halfPadRow(fill, upperHalfBlock))
	}
	return rows
}

func (m *inputModal) halfPadRow(fill color.Color, block string) string {
	return m.th.halfPadRow(fill, m.th.card, block, m.width)
}

func styleInput(input *textinput.Model, th *theme) { styleInputOn(input, th, th.card) }

func styleInputOn(input *textinput.Model, th *theme, bg color.Color) {
	styles := input.Styles()
	styles.Cursor.Blink = false
	styles.Cursor.Color = th.accentText
	prompt := lipgloss.NewStyle().Foreground(th.accentText).Background(bg)
	text := lipgloss.NewStyle().Foreground(th.text).Background(bg)
	placeholder := lipgloss.NewStyle().Foreground(th.dim).Background(bg)
	for _, state := range []*textinput.StyleState{&styles.Focused, &styles.Blurred} {
		state.Prompt, state.Text, state.Placeholder = prompt, text, placeholder
	}
	input.SetStyles(styles)
}
