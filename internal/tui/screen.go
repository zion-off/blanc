package tui

import (
	"github.com/charmbracelet/x/ansi"
	"log/slog"
	"slices"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
)

type screen struct {
	th       *theme
	activity *activityClock
	ws       *workspace
	ov       *overlays
	keys     *keymap
	hits     *hitMap
	toast    *toaster
	hover    hitTarget
	drag     *dragState
	now      func() time.Time
	log      *slog.Logger
	offers   func(assignee string) bool
	w, h     int
}

func (s *screen) usable() bool { return s.w >= minScreenWidth && s.h >= minScreenHeight }

const (
	minScreenWidth  = 40
	minScreenHeight = 10
)

func (s *screen) compose() string {
	s.hits.reset()
	s.ov.editor.beginFrame()
	defer s.ov.editor.endFrame()
	t := s.th
	if !s.usable() {
		return lipgloss.Place(s.w, s.h, lipgloss.Center, lipgloss.Center,
			t.paint(t.text, t.bg, 0, "Terminal too small\n(need at least 40×10)"),
			lipgloss.WithWhitespaceStyle(t.style(nil, t.bg, 0)))
	}
	area := rect{0, 1, s.w, s.h - 1}
	if s.ws.arrange(area, s.ws.liftOf(*s.drag)) {
		s.log.Debug("cards packed into columns", "cards", len(s.ws.grid.cells), "columns", s.ws.grid.cols, "columns_by_card", s.ws.grid.columns, "content_height", s.ws.grid.contentH, "area_height", area.h)
	}
	lines := []string{s.barLine()}
	lines = append(lines, s.areaLines(area)...)
	screen := strings.Join(lines, "\n")
	if p := s.ov.popover; p != nil && !p.follow(s.hits) {
		s.log.Debug("status popover closed; its item left the screen", "card_id", p.card, "item_id", p.itemID)
		s.ov.popover = nil
	}
	s.closeStalePeek()

	if s.ov.popover != nil || s.ov.peek != nil || s.ov.modals.open() {
		screen = t.scrim(screen, s.w, s.h)
	}

	layers := []*lipgloss.Layer{lipgloss.NewLayer(screen)}
	if p := s.ov.popover; p != nil {
		p.place(s.w, s.h)
		p.emit(s.hits)
		rows := p.lines()
		layers = append(layers, lipgloss.NewLayer(strings.Join(rows[:min(len(rows), p.box.h)], "\n")).X(p.box.x).Y(p.box.y).Z(2))
	}
	if pk := s.ov.peek; pk != nil {
		layers = append(layers, s.peekLayer(pk))
	}
	if top := s.ov.modals.top(); top != nil {
		view := clipBlock(top.view(), s.w, s.h)
		r := placeModal(s.ws, top, s.w, s.h, lipgloss.Width(view), lipgloss.Height(view))
		layers = append(layers, lipgloss.NewLayer(view).X(r.x).Y(r.y).Z(3))
	}
	if text, isErr := s.toast.current(); text != "" {
		layers = append(layers, s.toastLayer(text, isErr))
	}
	if len(layers) == 1 {
		return screen
	}
	return lipgloss.NewCompositor(layers...).Render()
}

func clipBlock(block string, w, h int) string {
	lines := strings.Split(block, "\n")
	lines = lines[:min(len(lines), h)]
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, w, "")
	}
	return strings.Join(lines, "\n")
}

func centeredIn(host rect, termW, termH, bw, bh int) rect {
	bw, bh = min(bw, termW), min(bh, termH)
	x := clamp(host.x+(host.w-bw)/2, 0, termW-bw)
	y := clamp(host.y+(host.h-bh)/2, 0, termH-bh)
	return rect{x, y, bw, bh}
}

func (s *screen) closeStalePeek() {
	pk := s.ov.peek
	if pk == nil {
		return
	}
	if _, found := s.ws.findItem(pk.card, pk.itemID); !found || !pk.follow(s.hits) {
		s.log.Debug("item peek closed; its item left the screen", "card_id", pk.card, "item_id", pk.itemID, "item_found", found)
		s.ov.peek = nil
	}
}

func (s *screen) peekLayer(pk *itemPeek) *lipgloss.Layer {
	it, _ := s.ws.findItem(pk.card, pk.itemID)
	list, _ := s.ws.list(it.ListID)
	pk.place(s.w, s.h, peekFacts{item: it, status: s.ws.statuses.get(it.Status), list: list.Name, now: s.now()})
	return lipgloss.NewLayer(strings.Join(pk.lines(), "\n")).X(pk.box.x).Y(pk.box.y).Z(2)
}

func (s *screen) toastLayer(text string, isErr bool) *lipgloss.Layer {
	t := s.th
	fg := t.text
	if isErr {
		fg = t.blocked
	}
	text = truncate(text, max(10, s.w-8))
	var l ln
	l.put(t, fg, t.selInactive, attrBold, "  "+text+"  ")
	return lipgloss.NewLayer(l.String()).X(max(0, (s.w-l.w)/2)).Y(s.h - 1).Z(4)
}

func (s *screen) blank(w int) string { return s.th.paint(nil, s.th.bg, 0, spaces(w)) }

func (s *screen) barLine() string {
	bv := &barView{t: s.th, ws: s.ws, width: s.w, hover: s.hover, field: s.ov.field, off: s.ws.chipOff, emit: s.hits.emitter(rect{}, rect{0, 0, s.w, 1})}
	if s.ws.chipReveal {
		bv.reveal(s.ws.focus)
		s.ws.chipReveal = false
	}
	line := bv.line()
	s.ws.chipOff = bv.off
	return line
}

func (s *screen) areaLines(area rect) []string {
	cards := s.ws.visibleCards()
	if len(cards) == 0 {
		return s.emptyArea(area)
	}
	clip := area
	rendered := make([][]string, len(cards))
	lifted := s.ws.liftOf(*s.drag)
	for i, c := range cards {
		cell := s.ws.grid.cell(i)
		origin := rect{area.x + cell.x, area.y + cell.y - s.ws.scrollY, 0, 0}
		view := &cardView{
			t: s.th, c: c, rect: cell, number: s.ws.number(c.list.ID), focused: c.id == s.ws.focus,
			offers: s.offers, listName: s.ws.listName, maxed: s.ws.maxed != 0, inspectorW: s.ws.inspectorWidth(cell.w), hover: s.hover, statuses: s.ws.statuses, marks: s.ws.marks, keys: s.keys, editor: s.ov.editor, activity: s.activity, last: s.ws.lastActivity(c.list.ID), drag: *s.drag, lift: lifted, now: s.now(),
			emit: s.hits.emitter(origin, clip),
		}
		rendered[i] = view.lines()
	}
	return s.window(s.columnLines(rendered), area)
}

// columnLines joins the rendered cards, column by column, into the lines of
// the grid.
func (s *screen) columnLines(rendered [][]string) []string {
	g := s.ws.grid
	columns := make([][]string, g.cols)
	for col, track := range g.tracks {
		columns[col] = slices.Repeat([]string{s.blank(track.w)}, g.contentH)
	}
	for i, lines := range rendered {
		copy(columns[g.columns[i]][g.cell(i).y:], lines)
	}
	content := make([]string, g.contentH)
	margin, gap := s.blank(gridMarginX), s.blank(gridGapX)
	row := make([]string, g.cols)
	for y := range content {
		for col := range columns {
			row[col] = columns[col][y]
		}
		content[y] = margin + strings.Join(row, gap) + margin
	}
	return content
}

func (s *screen) window(content []string, area rect) []string {
	g := s.ws.grid
	out := make([]string, 0, area.h)
	gridW := area.w
	if g.scrollbar {
		gridW--
	}
	for y := range area.h {
		line := s.blank(gridW)
		if idx := s.ws.scrollY + y; idx < len(content) {
			line = content[idx]
		}
		if g.scrollbar {
			line += s.scrollbarCell(y, area.h, g.contentH)
		}
		out = append(out, line)
	}
	if g.scrollbar {
		s.hits.add(rect{area.w - 1, area.y, 1, area.h}, hitTarget{kind: hitScrollbar})
	}
	return out
}

func (s *screen) scrollbarCell(y, areaH, contentH int) string {
	t := s.th
	thumb := max(1, areaH*areaH/contentH)
	maxScroll := max(1, contentH-areaH)
	top := s.ws.scrollY * (areaH - thumb) / maxScroll
	if y >= top && y < top+thumb {
		return t.paint(t.dim, t.bg, 0, "┃")
	}
	return t.paint(t.faint, t.bg, 0, "│")
}

func (s *screen) emptyArea(area rect) []string {
	t := s.th
	msg := "No lists shown."
	if len(s.ws.lists) == 0 {
		msg = "No lists yet."
	}
	hint := msg + " Press " + s.keys.label(actNewList) + " to create a list"
	if len(s.ws.lists) > 0 {
		hint = msg + " Press " + s.keys.label(actChooseLists) + " to choose lists, or " + s.keys.label(actNewList) + " to create one."
	} else {
		hint += "."
	}
	out := make([]string, area.h)
	for i := range out {
		out[i] = s.blank(area.w)
	}
	mid := area.h / 3
	var l ln
	l.pad(t, t.bg, max(0, (area.w-textWidth(hint))/2))
	l.put(t, t.dim, t.bg, 0, truncate(hint, area.w))
	l.fillTo(t, t.bg, area.w)
	out[mid] = l.String()
	return out
}
