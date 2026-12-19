package tui

import (
	"strings"

	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/zion-off/blanc/internal/domain"
)

type fieldWidget interface {
	update(msg tea.Msg) tea.Cmd
	value() string
	commits(msg tea.KeyPressMsg) bool
	view(width, maxRows int) []string
	cursorRow() int
	blurred() fieldWidget
}

type lineWidget struct {
	th    *theme
	input textinput.Model
}

func newLineWidget(th *theme, initial, placeholder string) (*lineWidget, tea.Cmd) {
	input := newLineInput(th, initial)
	input.Placeholder = placeholder
	return &lineWidget{th: th, input: input}, input.Focus()
}

func (w *lineWidget) update(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	w.input, cmd = w.input.Update(msg)
	return cmd
}

func (w *lineWidget) value() string { return w.input.Value() }

func (w *lineWidget) commits(msg tea.KeyPressMsg) bool { return msg.String() == "enter" }

func (w *lineWidget) cursorRow() int { return 0 }

func (w *lineWidget) blurred() fieldWidget {
	c := *w
	c.input.Blur()
	return &c
}

func (w *lineWidget) view(width, _ int) []string {
	w.input.SetWidth(max(1, width-1))
	w.input.SetCursor(w.input.Position())
	row := ansi.Truncate(w.input.View(), width, "")
	return []string{row + w.th.paint(nil, w.th.fillOnCard, 0, spaces(width-textWidth(row)))}
}

type areaWidget struct {
	th   *theme
	area textarea.Model
}

func newAreaWidget(th *theme, initial string) (*areaWidget, tea.Cmd) {
	area := newNotesArea(th, th.fillOnCard)
	area.DynamicHeight = true
	area.MaxContentHeight = domain.MaxNotesLen
	area.SetValue(initial)
	area.MoveToEnd()
	cmd := area.Focus()
	area, _ = area.Update(nil)
	return &areaWidget{th: th, area: area}, cmd
}

func (w *areaWidget) update(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	w.area, cmd = w.area.Update(msg)
	return cmd
}

func (w *areaWidget) value() string { return w.area.Value() }

func (w *areaWidget) commits(msg tea.KeyPressMsg) bool { return msg.String() == "ctrl+s" }

func (w *areaWidget) blurred() fieldWidget {
	c := *w
	c.area.Blur()
	return &c
}

func (w *areaWidget) cursorRow() int {
	probe := w.area
	probe.SetVirtualCursor(false)
	if c := probe.Cursor(); c != nil {
		return c.Position.Y
	}
	return 0
}

func (w *areaWidget) view(width, maxRows int) []string {
	w.area.MaxHeight = maxRows
	w.area.SetWidth(width)
	rows := strings.Split(w.area.View(), "\n")
	for i, row := range rows {
		rows[i] = row + w.th.paint(nil, w.th.fillOnCard, 0, spaces(width-textWidth(row)))
	}
	return rows
}
