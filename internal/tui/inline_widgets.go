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
	view(width int, limits rowLimits) widgetView
	blurred() fieldWidget
}

type widgetView struct {
	lines  []string
	cursor int
}

type rowLimits struct{ ceiling, room int }

type scrollable interface {
	scroll(dir int) bool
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

func (w *lineWidget) blurred() fieldWidget {
	c := *w
	c.input.Blur()
	return &c
}

func (w *lineWidget) view(width int, _ rowLimits) widgetView {
	w.input.SetWidth(max(1, width-1))
	w.input.SetCursor(w.input.Position())
	row := ansi.Truncate(w.input.View(), width, "")
	return widgetView{lines: []string{row + w.th.paint(nil, w.th.fillOnCard, 0, spaces(width-textWidth(row)))}}
}

var lineBreaks = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ")

type areaWidget struct {
	th      *theme
	single  bool
	area    textarea.Model
	minRows int
	top     int
	seen    cursorSpot
	hasSee  bool
	rows    int
	total   int
}

type cursorSpot struct{ row, line, column int }

// newWrappedWidget makes an area that wraps and grows while it holds one
// line of text: enter saves it, and pasted line breaks become spaces.
func newWrappedWidget(th *theme, initial string, minRows int) (*areaWidget, tea.Cmd) {
	w, cmd := newAreaWidget(th, initial, minRows)
	w.single = true
	w.area.KeyMap.InsertNewline.SetEnabled(false)
	return w, cmd
}

func newAreaWidget(th *theme, initial string, minRows int) (*areaWidget, tea.Cmd) {
	area := newNotesArea(th, th.fillOnCard)
	area.DynamicHeight = true
	area.MaxHeight = domain.MaxNotesLen
	area.MaxContentHeight = domain.MaxNotesLen
	area.SetValue(initial)
	area.MoveToEnd()
	cmd := area.Focus()
	area, _ = area.Update(nil)
	return &areaWidget{th: th, area: area, minRows: minRows}, cmd
}

func (w *areaWidget) update(msg tea.Msg) tea.Cmd {
	if paste, ok := msg.(tea.PasteMsg); ok && w.single {
		paste.Content = lineBreaks.Replace(paste.Content)
		msg = paste
	}
	var cmd tea.Cmd
	w.area, cmd = w.area.Update(msg)
	return cmd
}

func (w *areaWidget) value() string { return w.area.Value() }

func (w *areaWidget) commits(msg tea.KeyPressMsg) bool {
	return msg.String() == "ctrl+s" || w.single && msg.String() == "enter"
}

func (w *areaWidget) blurred() fieldWidget {
	c := *w
	c.area.Blur()
	return &c
}

func (w *areaWidget) scroll(dir int) bool {
	if w.total <= w.rows {
		return false
	}
	w.top = clamp(w.top+dir*wheelStep, 0, w.total-w.rows)
	return true
}

func (w *areaWidget) cursorLine() int {
	probe := w.area
	probe.SetVirtualCursor(false)
	if c := probe.Cursor(); c != nil {
		return c.Position.Y
	}
	return 0
}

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

func (w *areaWidget) view(width int, limits rowLimits) widgetView {
	text := max(1, width-1)
	w.area.SetWidth(text)
	all := strings.Split(w.area.View(), "\n")
	rows := max(1, min(limits.ceiling, clamp(len(all), w.minRows, max(w.minRows, limits.room))))
	spot := w.spot()
	w.follow(spot, rows, len(all))
	w.rows, w.total = rows, len(all)
	thumbTop, thumbSize := 0, 0
	if len(all) > rows {
		thumbTop, thumbSize = scrollThumbSpan(rows, len(all), w.top)
	}
	out := make([]string, rows)
	for i := range out {
		row := ""
		if idx := w.top + i; idx < len(all) {
			row = all[idx]
		}
		bar := w.th.paint(nil, w.th.fillOnCard, 0, " ")
		if i >= thumbTop && i < thumbTop+thumbSize {
			bar = w.th.paint(w.th.dim, w.th.fillOnCard, 0, scrollThumb)
		}
		out[i] = row + w.th.paint(nil, w.th.fillOnCard, 0, spaces(text-textWidth(row))) + bar
	}
	return widgetView{lines: out, cursor: spot.row - w.top}
}
