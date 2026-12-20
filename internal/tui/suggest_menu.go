package tui

import (
	"image/color"
	"log/slog"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

const (
	suggestMaxRows = 6
	noSelection    = -1
	suggestPadX    = 1
	scrollThumb    = "▐"
)

type menuOutcome int

const (
	menuPass menuOutcome = iota
	menuMoved
	menuComplete
	menuPick
)

type menuPointer struct {
	index    int
	assignee string
	seen     int
}

func (p menuPointer) allows(assignee string, version int) bool {
	return p.seen == version || p.assignee == assignee
}

type suggestionMenu struct {
	th       *theme
	all      []app.Suggestion
	matches  []app.Suggestion
	loading  bool
	progress string
	typed    string
	selected int
	maxRows  int
	vp       viewport
	padX     int
	version  int
	pointer  menuPointer
}

func newSuggestionMenu(th *theme, typed string) *suggestionMenu {
	return &suggestionMenu{th: th, typed: typed, selected: noSelection, maxRows: suggestMaxRows, padX: suggestPadX, pointer: menuPointer{index: noHover}}
}

func (m *suggestionMenu) rows() int { return min(len(m.all)+m.loadingRows(), m.maxRows) }

func (m *suggestionMenu) loadingRows() int {
	if m.loading {
		return 1
	}
	return 0
}

func (m *suggestionMenu) matchRows() int { return max(0, m.rows()-m.loadingRows()) }

func (m *suggestionMenu) visibleMatches() int {
	return clamp(len(m.matches)-m.vp.offset, 0, m.matchRows())
}

func (m *suggestionMenu) update(u app.SuggestionUpdate) {
	kept := m.selectedAssignee()
	if u.Loading != m.loading || !slices.Equal(u.All, m.all) {
		m.version++
	}
	m.all, m.loading, m.progress = u.All, u.Loading, sourcedProgress(u.Progress)
	m.matches = app.MatchSuggestions(m.all, m.typed)
	m.selected = m.indexOf(kept)
	m.keepInView()
}

func (m *suggestionMenu) filter(text string) {
	if text != m.typed {
		m.typed = text
		m.matches = app.MatchSuggestions(m.all, m.typed)
		m.selected, m.vp = noSelection, viewport{}
	}
}

func (m *suggestionMenu) selectedAssignee() string {
	if m.selected == noSelection {
		return ""
	}
	return m.matches[m.selected].Assignee
}

func (m *suggestionMenu) indexOf(assignee string) int {
	if assignee == "" {
		return noSelection
	}
	key := domain.FoldCase(assignee)
	for i, s := range m.matches {
		if domain.FoldCase(s.Assignee) == key {
			return i
		}
	}
	return noSelection
}

func (m *suggestionMenu) limit(rows int) {
	m.maxRows = clamp(rows, 0, suggestMaxRows)
	if m.matchRows() == 0 {
		m.selected = noSelection
	}
	m.keepInView()
}

func (m *suggestionMenu) keepInView() {
	m.vp.clamp(m.matchRows(), len(m.matches))
	if m.selected != noSelection {
		m.vp.reveal(m.selected, m.matchRows(), len(m.matches))
	}
}

func (m *suggestionMenu) key(msg tea.KeyPressMsg) (menuOutcome, string) {
	if m.matchRows() == 0 || len(m.matches) == 0 {
		return menuPass, ""
	}
	switch msg.String() {
	case "down", "ctrl+n":
		m.move(1)
		return menuMoved, ""
	case "up", "ctrl+p":
		m.move(-1)
		return menuMoved, ""
	case "tab":
		return menuComplete, m.matches[max(m.selected, 0)].Assignee
	case "enter":
		if m.selected != noSelection {
			return menuPick, m.matches[m.selected].Assignee
		}
	}
	return menuPass, ""
}

func (m *suggestionMenu) move(delta int) {
	n := len(m.matches)
	switch {
	case delta > 0:
		m.selected = min(m.selected+1, n-1)
	case m.selected == noSelection:
		m.selected = n - 1
	default:
		m.selected--
	}
	if m.selected != noSelection {
		m.vp.reveal(m.selected, m.matchRows(), len(m.matches))
	}
}

func (m *suggestionMenu) scroll(delta int) bool {
	before := m.vp.offset
	m.vp.scroll(delta, m.matchRows(), len(m.matches))
	return m.vp.offset != before
}

func (m *suggestionMenu) surface() color.Color { return m.th.menuSurface() }

func (m *suggestionMenu) scrolls() bool { return m.matchRows() > 0 && len(m.matches) > m.matchRows() }

func (m *suggestionMenu) thumb(row int) bool {
	top, size := scrollThumbSpan(m.matchRows(), len(m.matches), m.vp.offset)
	return row >= top && row < top+size
}

func scrollThumbSpan(rows, total, offset int) (top, size int) {
	size = max(1, rows*rows/total)
	return offset * (rows - size) / max(1, total-rows), size
}

func (m *suggestionMenu) at(row int) (int, bool) {
	idx := m.vp.offset + row
	return idx, row >= 0 && row < m.visibleMatches()
}

func (m *suggestionMenu) pick(idx int) string { return m.matches[idx].Assignee }

func (m *suggestionMenu) pointAt(idx int) {
	m.pointer = menuPointer{index: idx, seen: m.version}
	if idx >= 0 && idx < len(m.matches) {
		m.pointer.assignee = m.pick(idx)
	}
}

func (m *suggestionMenu) pointed() int { return m.pointer.index }

func (m *suggestionMenu) pickAt(idx int) (string, bool) {
	assignee := m.pick(idx)
	return assignee, m.pointer.allows(assignee, m.version)
}

func (m *suggestionMenu) refusePick(log *slog.Logger, idx int, attrs ...any) {
	attrs = append(attrs, "row", idx, "assignee", m.pick(idx), "pointed", m.pointer.assignee)
	log.Debug("suggestion click only pointed; the menu changed under the pointer", attrs...)
	m.pointAt(idx)
}

func (m *suggestionMenu) lines(width, hover int) []string {
	rows := make([]string, m.rows())
	bar := 0
	if m.scrolls() {
		bar = 1
	}
	visible := m.visibleMatches()
	for i := range rows {
		switch {
		case i < visible:
			rows[i] = m.row(m.vp.offset+i, width-bar, hover)
		case i == visible && m.loading:
			rows[i] = paintLoading(m.th, m.surface(), m.padX, width-bar, m.progress)
		case i == 0 && !m.loading:
			rows[i] = m.th.paint(m.th.dim, m.surface(), 0, fit(spaces(m.padX)+"No matches", width))
		default:
			rows[i] = m.th.paint(nil, m.surface(), 0, spaces(width-bar))
		}
		if bar > 0 {
			rows[i] += m.scrollbarCell(i)
		}
	}
	return rows
}

func sourcedProgress(r app.Report) string {
	if r.Text == "" {
		return ""
	}
	return r.String()
}

func (m *suggestionMenu) scrollbarCell(row int) string {
	t := m.th
	if m.thumb(row) {
		return t.paint(t.dim, m.surface(), 0, scrollThumb)
	}
	return t.paint(nil, m.surface(), 0, " ")
}

func (m *suggestionMenu) row(idx, width, hover int) string {
	t := m.th
	s := m.matches[idx]
	label := s.Label
	if label == "" {
		label = s.Assignee
	}
	meta := suggestionMeta(s, label)
	bg, fg, metaFg, a := m.surface(), t.text, t.dim, attr(0)
	switch {
	case idx == m.selected && !t.noColor():
		bg, fg, metaFg = t.accent, t.onAccent, t.onAccent
	case idx == m.selected:
		a = attrReverse
	case idx == hover:
		bg = t.hoverOn(m.surface())
	}
	labelW, metaW := splitWidths(textWidth(label), textWidth(meta), width-m.padX-1)
	var l ln
	l.put(t, fg, bg, a, spaces(m.padX)+fit(label, labelW))
	if metaW > 0 {
		l.put(t, metaFg, bg, a, "  "+alignRight(meta, metaW))
	}
	l.fillTo(t, bg, width)
	return l.String()
}

func suggestionMeta(s app.Suggestion, label string) string {
	var parts []string
	if s.Assignee != label {
		parts = append(parts, s.Assignee)
	}
	if s.Detail != "" {
		parts = append(parts, s.Detail)
	}
	return strings.Join(parts, " · ")
}

func splitWidths(labelW, metaW, avail int) (int, int) {
	const gap, minMeta = 2, 4
	metaW = min(metaW, avail-gap-min(labelW, avail*2/3))
	if metaW < minMeta {
		return avail, 0
	}
	return avail - gap - metaW, metaW
}
