package tui

import (
	"fmt"
	"image/color"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/domain"
)

const (
	archivedWidth      = 56
	archivedMinWidth   = 24
	archivedMarginX    = 2
	archivedNameMin    = 10
	archivedMaxRows    = 12
	archivedChromeH    = 8
	archivedFirstRow   = 2
	restoreLabel       = " Restore "
	deleteLabel        = " Delete "
	archivedHints      = "enter restore  ·  d delete  ·  esc close"
	archivedHintsShort = "enter restore · d delete · esc"
)

type archivedHost interface {
	archived() []domain.ListSummary
	restore(list domain.ListSummary) tea.Cmd
	remove(list domain.ListSummary)
	marked(list domain.ListSummary) bool
}

type archivedButton int

const (
	buttonNone archivedButton = iota
	buttonRestore
	buttonDelete
)

type archivedModal struct {
	th     *theme
	host   archivedHost
	size   func() (w, h int)
	cursor int
	hover  int
	button archivedButton
	vp     viewport
}

func newArchivedModal(th *theme, host archivedHost, size func() (w, h int)) *archivedModal {
	return &archivedModal{th: th, host: host, size: size, hover: noHover}
}

func (m *archivedModal) width() int {
	w, _ := m.size()
	return clamp(w-boxChromeW-archivedMarginX, archivedMinWidth, archivedWidth)
}

func (m *archivedModal) rows() int {
	_, h := m.size()
	return min(len(m.host.archived()), clamp(h-archivedChromeH, 1, archivedMaxRows))
}

func (m *archivedModal) sync() []domain.ListSummary {
	lists := m.host.archived()
	m.cursor = clamp(m.cursor, 0, max(0, len(lists)-1))
	m.vp.clamp(m.rows(), len(lists))
	return lists
}

func (m *archivedModal) update(msg tea.Msg) (tea.Cmd, bool) {
	lists := m.sync()
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		return m.key(msg, lists)
	case modalMouse:
		return m.mouse(msg, lists)
	}
	return nil, false
}

func (m *archivedModal) key(msg tea.KeyPressMsg, lists []domain.ListSummary) (tea.Cmd, bool) {
	switch msg.String() {
	case "esc", "ctrl+c", "q", "V":
		return nil, true
	}
	if len(lists) == 0 {
		return nil, false
	}
	switch msg.String() {
	case "j", "down":
		m.cursor = clamp(m.cursor+1, 0, len(lists)-1)
	case "k", "up":
		m.cursor = clamp(m.cursor-1, 0, len(lists)-1)
	case "enter", "u":
		if !m.host.marked(lists[m.cursor]) {
			return m.host.restore(lists[m.cursor]), false
		}
	case "d", "x", "X":
		if !m.host.marked(lists[m.cursor]) {
			m.host.remove(lists[m.cursor])
		}
	}
	m.vp.reveal(m.cursor, m.rows(), len(lists))
	return nil, false
}

func (m *archivedModal) buttonAt(x int) archivedButton {
	deleteStart := m.width() - 1 - textWidth(deleteLabel)
	restoreStart := deleteStart - 1 - textWidth(restoreLabel)
	switch {
	case x >= deleteStart && x < deleteStart+textWidth(deleteLabel):
		return buttonDelete
	case x >= restoreStart && x < restoreStart+textWidth(restoreLabel):
		return buttonRestore
	}
	return buttonNone
}

func (m *archivedModal) mouse(msg modalMouse, lists []domain.ListSummary) (tea.Cmd, bool) {
	switch msg.kind {
	case mouseWheelUp:
		m.vp.scroll(-1, m.rows(), len(lists))
		return nil, false
	case mouseWheelDown:
		m.vp.scroll(1, m.rows(), len(lists))
		return nil, false
	}
	m.hover, m.button = noHover, buttonNone
	idx := m.vp.offset + msg.y - archivedFirstRow
	if msg.y < archivedFirstRow || msg.y >= archivedFirstRow+m.rows() || idx >= len(lists) {
		return nil, false
	}
	m.hover = idx
	if !m.host.marked(lists[idx]) {
		m.button = m.buttonAt(msg.x)
	}
	if msg.kind != mousePress {
		return nil, false
	}
	m.cursor = idx
	switch m.button {
	case buttonRestore:
		return m.host.restore(lists[idx]), false
	case buttonDelete:
		m.host.remove(lists[idx])
	}
	return nil, false
}

func (m *archivedModal) view() string {
	t := m.th
	lists := m.sync()
	body := make([]string, 0, m.rows()+3)
	for i := range m.rows() {
		body = append(body, m.row(lists[m.vp.offset+i], m.vp.offset+i))
	}
	if len(lists) == 0 {
		body = append(body, t.onCard(t.dim, 0, "No archived lists."))
	}
	cw := m.width()
	body = append(body, "", t.onCard(t.dim, 0, fit(m.hints(len(lists) == 0, cw), cw)))
	return modalBox(t, fmt.Sprintf("Archived lists   %d", len(lists)), body, cw)
}

func (m *archivedModal) hints(empty bool, cw int) string {
	switch {
	case empty:
		return "esc close"
	case textWidth(archivedHints) > cw:
		return archivedHintsShort
	}
	return archivedHints
}

func (m *archivedModal) row(list domain.ListSummary, idx int) string {
	t := m.th
	bg, fg, a := t.card, t.text, attr(0)
	metaFg := t.dim
	switch {
	case idx == m.cursor && !t.noColor():
		bg, fg, metaFg = t.accent, t.onAccent, t.onAccent
	case idx == m.cursor:
		a = attrReverse
	case idx == m.hover:
		bg = t.hover
	}
	cw := m.width()
	meta := "  " + itemCount(list.Total())
	buttonsW := textWidth(restoreLabel) + 1 + textWidth(deleteLabel)
	nameW := cw - buttonsW - textWidth(meta) - 4
	if nameW < archivedNameMin {
		meta, nameW = "", cw-buttonsW-4
	}
	mark := savingMark(m.host.marked(list))
	var l ln
	put := mark.painter(&l, t, bg)
	put(fg, a, " "+fit(list.Name, nameW))
	put(metaFg, 0, meta)
	l.pad(t, bg, cw-1-buttonsW-l.w)
	if mark {
		l.putPending(t, bg, " "+pendingGlyph)
		l.fillTo(t, bg, cw)
		return l.String()
	}
	m.paintButton(&l, restoreLabel, idx, buttonRestore, bg, fg, a)
	l.pad(t, bg, 1)
	m.paintButton(&l, deleteLabel, idx, buttonDelete, bg, fg, a)
	l.fillTo(t, bg, cw)
	return l.String()
}

func (m *archivedModal) paintButton(l *ln, label string, idx int, which archivedButton, rowBg, rowFg color.Color, rowAttr attr) {
	t := m.th
	fg, bg, a := t.dim, rowBg, rowAttr
	if which == buttonRestore {
		fg = t.accentText
	}
	if idx == m.cursor && !t.noColor() {
		fg = rowFg
	}
	if idx == m.hover && m.button == which {
		fg, bg = t.text, t.fillOnCard
		if t.noColor() {
			a |= attrUnderline
		}
	}
	l.put(t, fg, bg, a, label)
}

func itemCount(n int) string {
	if n == 1 {
		return "1 item"
	}
	return fmt.Sprintf("%d items", n)
}
