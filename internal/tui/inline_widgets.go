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

type scrollable interface {
	scroll(dir int)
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
	th     *theme
	area   textarea.Model
	top    int
	seen   cursorSpot
	hasSee bool
}

type cursorSpot struct{ row, line, column int }

func newAreaWidget(th *theme, initial string) (*areaWidget, tea.Cmd) {
	area := newNotesArea(th, th.fillOnCard)
	area.DynamicHeight = true
	area.MaxHeight = domain.MaxNotesLen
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

func (w *areaWidget) scroll(dir int) { w.top += dir * wheelStep }

func (w *areaWidget) cursorLine() int {
	probe := w.area
	probe.SetVirtualCursor(false)
	if c := probe.Cursor(); c != nil {
		return c.Position.Y
	}
	return 0
}

func (w *areaWidget) cursorRow() int { return w.cursorLine() - w.top }

func (w *areaWidget) spot() cursorSpot {
	return cursorSpot{row: w.cursorLine(), line: w.area.Line(), column: w.area.Column()}
}

func (w *areaWidget) follow(spot cursorSpot, rows, total int) {
	cursor := spot.row
	if !w.hasSee || spot != w.seen {
		if cursor < w.top {
			w.top = cursor
		}
		if cursor >= w.top+rows {
			w.top = cursor - rows + 1
		}
	}
	w.seen, w.hasSee = spot, true
	w.top = clamp(w.top, 0, max(0, total-rows))
}

func (w *areaWidget) view(width, maxRows int) []string {
	text := max(1, width-1)
	w.area.SetWidth(text)
	all := strings.Split(w.area.View(), "\n")
	rows := min(max(1, maxRows), len(all))
	w.follow(w.spot(), rows, len(all))
	size, top := 0, 0
	if len(all) > rows {
		size = max(1, rows*rows/len(all))
		top = w.top * (rows - size) / max(1, len(all)-rows)
	}
	out := make([]string, rows)
	for i := range out {
		row := all[w.top+i]
		bar := w.th.paint(nil, w.th.fillOnCard, 0, " ")
		if i >= top && i < top+size {
			bar = w.th.paint(w.th.dim, w.th.fillOnCard, 0, scrollThumb)
		}
		out[i] = row + w.th.paint(nil, w.th.fillOnCard, 0, spaces(text-textWidth(row))) + bar
	}
	return out
}
