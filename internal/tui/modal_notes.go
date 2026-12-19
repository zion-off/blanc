package tui

import (
	"image/color"
	"strings"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/zion-off/blanc/internal/domain"
)

const (
	notesContentWidth = 62
	notesRows         = 10
	notesChromeRows   = boxChromeH + 3
	notesMinRows      = minScreenHeight - notesChromeRows
)

type notesModal struct {
	th         *theme
	title      string
	area       textarea.Model
	initial    string
	bar        *buttonBar
	save       func(string) tea.Cmd
	askDiscard func(self modal)
	width      int
	rows       int
}

func newNotesModal(th *theme, title, initial string, save func(string) tea.Cmd, askDiscard func(self modal)) *notesModal {
	area := newNotesArea(th, th.card)
	area.CharLimit = domain.MaxNotesLen
	m := &notesModal{
		th: th, title: title, area: area, initial: initial,
		bar: newButtonBar(th, never, "Save", "Cancel"), save: save, askDiscard: askDiscard,
	}
	m.setSize(notesContentWidth, notesRows)
	m.area.SetValue(initial)
	m.area.MoveToEnd()
	m.area.Focus()
	m.area, _ = m.area.Update(nil)
	return m
}

func (m *notesModal) resize(termW, termH int) {
	m.setSize(dialogWidth(termW, notesContentWidth), clamp(termH-notesChromeRows, notesMinRows, notesRows))
}

func (m *notesModal) setSize(width, rows int) {
	m.width, m.rows = width, rows
	m.area.SetWidth(width)
	m.area.SetHeight(rows)
}

func (m *notesModal) buttonRow() int { return 4 + m.rows }

func newNotesArea(th *theme, bg color.Color) textarea.Model {
	area := textarea.New()
	area.Prompt = ""
	area.ShowLineNumbers = false
	area.SetVirtualCursor(true)
	styleAreaOn(&area, th, bg)
	return area
}

func styleAreaOn(area *textarea.Model, th *theme, bg color.Color) {
	styles := area.Styles()
	styles.Cursor.Blink = false
	styles.Cursor.Color = th.accentText
	for _, state := range []*textarea.StyleState{&styles.Focused, &styles.Blurred} {
		base := lipgloss.NewStyle().Background(bg)
		state.Base = base
		state.Text = base.Foreground(th.text)
		state.CursorLine = base.Foreground(th.text)
		state.Placeholder = base.Foreground(th.dim)
		state.EndOfBuffer = base.Foreground(th.faint)
	}
	area.SetStyles(styles)
}

func (m *notesModal) changed() bool { return m.area.Value() != m.initial }

func (m *notesModal) update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "ctrl+s":
			return m.save(m.area.Value()), true
		case "esc", "ctrl+c":
			return m.cancel()
		}
		var cmd tea.Cmd
		m.area, cmd = m.area.Update(msg)
		return cmd, false
	case tea.PasteMsg:
		var cmd tea.Cmd
		m.area, cmd = m.area.Update(msg)
		return cmd, false
	case modalMouse:
		return m.mouse(msg)
	}
	return nil, false
}

func (m *notesModal) cancel() (tea.Cmd, bool) {
	if !m.changed() {
		return nil, true
	}
	m.askDiscard(m)
	return nil, false
}

func (m *notesModal) mouse(msg modalMouse) (tea.Cmd, bool) {
	switch msg.kind {
	case mouseWheelUp:
		for range wheelStep {
			m.area.CursorUp()
		}
		return nil, false
	case mouseWheelDown:
		for range wheelStep {
			m.area.CursorDown()
		}
		return nil, false
	}
	m.bar.hover = noHover
	if msg.y != m.buttonRow() {
		return nil, false
	}
	idx := m.bar.at(msg.x)
	if msg.kind == mousePress {
		switch idx {
		case 0:
			return m.save(m.area.Value()), true
		case 1:
			return m.cancel()
		}
	}
	m.bar.hover = idx
	return nil, false
}

func (m *notesModal) view() string {
	hint := m.th.onCard(m.th.dim, 0, fit("ctrl+s save · esc cancel · enter adds a line", m.width))
	body := strings.Split(m.area.View(), "\n")
	for len(body) < m.rows {
		body = append(body, "")
	}
	body = append(body[:m.rows], hint, "", m.bar.render())
	return modalBox(m.th, m.title, body, m.width)
}
