package tui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/domain"
)

const (
	chooserWidth    = 52
	chooserMaxRows  = 12
	chooserFirstRow = 2
)

type chooserHost interface {
	showAll() tea.Cmd
	hideAll() tea.Cmd
	counts() (shown, total int)
}

// chooserEntry is a thing that can be shown or hidden.
type chooserEntry struct {
	name, meta string
	// assignee is shown before meta, and shares the row with the name.
	assignee string
	shown    func() bool
	toggle   func() tea.Cmd
}

func listEntry(list domain.ListSummary) chooserEntry {
	entry := chooserEntry{name: list.Name, meta: fmt.Sprintf("%d/%d", list.Closed, list.Total())}
	if list.Assignee != "" {
		entry.assignee = "@" + list.Assignee
	}
	return entry
}

// columns fits the name and what follows it into width cells. When the name
// and the assignee do not both fit, the longer one is cut, and neither gets
// less than half of the room while it needs it.
func (e chooserEntry) columns(width int) (name, meta string) {
	room, sep := width-textWidth(e.meta), " · "
	if e.assignee == "" {
		return fit(e.name, room), e.meta
	}
	room -= textWidth(sep)
	nameW := max(room-textWidth(e.assignee), min(textWidth(e.name), room/2))
	assignee := truncate(e.assignee, room-nameW)
	return fit(e.name, room-textWidth(assignee)), assignee + sep + e.meta
}

type chooserModal struct {
	th      *theme
	host    chooserHost
	title   string
	entries []chooserEntry
	cursor  int
	hover   int
	vp      viewport
	footer  []span
}

func newChooserModal(th *theme, title string, host chooserHost, entries []chooserEntry) *chooserModal {
	return &chooserModal{th: th, title: title, host: host, entries: entries, hover: noHover}
}

// A chooser is about the whole view, not the focused card.
func (*chooserModal) centeredOnWindow() {}

func (m *chooserModal) rows() int { return min(len(m.entries), chooserMaxRows) }

func (m *chooserModal) update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		return m.key(msg)
	case modalMouse:
		return m.mouse(msg)
	}
	return nil, false
}

func (m *chooserModal) key(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if len(m.entries) == 0 {
		return nil, true
	}
	switch msg.String() {
	case "j", "down":
		m.cursor = clamp(m.cursor+1, 0, len(m.entries)-1)
	case "k", "up":
		m.cursor = clamp(m.cursor-1, 0, len(m.entries)-1)
	case "space":
		return m.entries[m.cursor].toggle(), false
	case "a":
		return m.host.showAll(), false
	case "n":
		return m.host.hideAll(), false
	case "enter", "v", "esc", "ctrl+c", "q":
		return nil, true
	}
	m.vp.reveal(m.cursor, m.rows(), len(m.entries))
	return nil, false
}

func (m *chooserModal) mouse(msg modalMouse) (tea.Cmd, bool) {
	switch msg.kind {
	case mouseWheelUp:
		m.vp.scroll(-1, m.rows(), len(m.entries))
		return nil, false
	case mouseWheelDown:
		m.vp.scroll(1, m.rows(), len(m.entries))
		return nil, false
	}
	m.hover = noHover
	idx := m.vp.offset + msg.y - chooserFirstRow
	if msg.y >= chooserFirstRow && msg.y < chooserFirstRow+m.rows() && idx < len(m.entries) {
		m.hover = idx
		if msg.kind == mousePress {
			m.cursor = idx
			return m.entries[idx].toggle(), false
		}
		return nil, false
	}
	if msg.y == chooserFirstRow+m.rows()+1 && msg.kind == mousePress {
		switch {
		case within(m.footer, 0, msg.x):
			return m.host.showAll(), false
		case within(m.footer, 1, msg.x):
			return m.host.hideAll(), false
		case within(m.footer, 2, msg.x):
			return nil, true
		}
	}
	return nil, false
}

func within(spans []span, i, x int) bool {
	return i < len(spans) && x >= spans[i].start && x < spans[i].end
}

func (m *chooserModal) view() string {
	t := m.th
	shown, total := m.host.counts()
	body := make([]string, 0, m.rows()+3)
	for i := range m.rows() {
		body = append(body, m.row(m.vp.offset+i))
	}
	body = append(body, "")
	var f ln
	m.footer = m.footer[:0]
	for _, hint := range []struct{ key, label string }{{"a", "show all"}, {"n", "hide all"}, {"esc", "done"}} {
		start := f.w
		f.put(t, t.accentText, t.card, attrBold, hint.key)
		f.put(t, t.dim, t.card, 0, " "+hint.label)
		m.footer = append(m.footer, span{start, f.w})
		f.pad(t, t.card, 3)
	}
	body = append(body, f.String())
	title := fmt.Sprintf("%s   %d/%d", m.title, shown, total)
	return modalBox(t, title, body, chooserWidth)
}

func (m *chooserModal) row(idx int) string {
	t := m.th
	entry := m.entries[idx]
	on := entry.shown()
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
	if !on && idx != m.cursor {
		fg = t.faint
		if t.noColor() {
			a |= attrFaint
		}
	}
	name, meta := entry.columns(chooserWidth - 3)
	var l ln
	l.put(t, fg, bg, a, " "+name+" ")
	l.put(t, metaFg, bg, 0, meta+" ")
	l.fillTo(t, bg, chooserWidth)
	return l.String()
}
