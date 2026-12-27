package tui

import (
	"slices"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/domain"
)

// rowsState is the data of a card: every item of its list in (rank, id)
// order, whether it has been read, the guard on reads of it, and the moves
// that wait to save.
type rowsState struct {
	all    []domain.Item
	loaded bool
	reads  loadGuard[[]domain.Item]
	moves  moveQueue
}

// cardTraits is what a card draws around its items.
type cardTraits struct {
	header       cardHeader
	adds         bool
	activity     bool
	captionRows  int
	autoScrolls  bool
	showsUpdated bool
}

var listTraits = cardTraits{header: listHeader{}, adds: true, activity: true, autoScrolls: true}

type card struct {
	id     cardID
	list   domain.ListSummary
	traits cardTraits
	// status is the status a column of the board holds.
	status string
	rowsState
	// rows holds the items on screen, narrowed by the search.
	rows      []domain.Item
	cursorID  int64
	vp        viewport
	bodyRows  int
	textW     int
	titles    titleCache
	query     string
	filter    textinput.Model
	filtering bool
	inspector inspectorScroll
	anchor    scrollAnchor
}

func newCard(list domain.ListSummary, th *theme) *card {
	input := textinput.New()
	input.Prompt = ""
	styleInput(&input, th)
	input.CharLimit = 80
	return &card{id: cardOf(list.ID), list: list, traits: listTraits, filter: input}
}

// ownList is the list a card is of. A column of the board is of no list, so
// nothing that acts on a list can be given one.
func (c *card) ownList() (domain.ListSummary, bool) { return c.list, c.status == "" }

// bodyTop is the line of the card its items start on.
func (c *card) bodyTop() int {
	if c.traits.header == nil {
		return cardPadY
	}
	return cardPadY + 1 + cardHeaderGap
}

// chrome is how many lines of the card are not for items: what is above
// them, the footer and the bottom padding.
func (c *card) chrome() int { return c.bodyTop() + 1 + cardPadY }

func (c *card) setBody(rows, textW int) (resized bool) {
	rows = max(0, rows)
	resized = rows != c.bodyRows || textW != c.textW
	c.bodyRows, c.textW = rows, textW
	c.clampView(c.rows)
	if resized {
		c.reveal(c.index())
	}
	return resized
}

func (c *card) metrics() itemMetrics {
	return itemMetrics{textW: c.textW, bodyRows: c.bodyRows, captionRows: c.traits.captionRows, items: len(c.all), titles: &c.titles}
}

func (c *card) reveal(index int) { c.revealWithin(index, 0) }

// revealWithin scrolls to an item and keeps up to margin lines of its
// neighbours in view, when the card has room for them beside it.
func (c *card) revealWithin(index, margin int) {
	if index < 0 || index >= len(c.rows) {
		return
	}
	s := c.metrics().stack(c.rows)
	top, bottom := s.top(index), s.bottom(index)
	margin = clamp((c.bodyRows-(bottom-top))/2, 0, margin)
	c.vp.revealSpan(top-margin, bottom+margin, c.bodyRows, s.lines())
}

// pinToTop scrolls an item to the top, below up to margin lines of the one
// before it.
func (c *card) pinToTop(index, margin int) {
	s := c.metrics().stack(c.rows)
	margin = clamp((c.bodyRows-(s.bottom(index)-s.top(index)))/2, 0, margin)
	c.vp.offset = s.top(index) - margin
	c.vp.clamp(c.bodyRows, s.lines())
}

func (c *card) index() int {
	for i, it := range c.rows {
		if it.ID == c.cursorID {
			return i
		}
	}
	return 0
}

func (c *card) indexOf(id int64) int {
	for i, it := range c.rows {
		if it.ID == id {
			return i
		}
	}
	return -1
}

// edit changes the rows. While a read of them is on its way, the edit is
// replayed on its answer.
func (c *card) edit(e rowEdit) {
	c.reads.note(e)
	c.setRows(e(c.all))
}

// setRows changes the rows without replaying the change on a read on its way.
func (c *card) setRows(all []domain.Item) {
	c.all = all
	c.refilter()
}

// put stores the record of an item, unless the card holds the same or a
// newer one. While a move waits to save, the rows the view ranked itself
// keep the places the view gave them. A read on its way is answered once the moves have saved, so it
// takes the record as the store has it.
func (c *card) put(it domain.Item) {
	kept := c.moves.keepPlace(it, c.all)
	c.reads.note(func(rows []domain.Item) []domain.Item { return putRow(rows, it) })
	c.setRows(putRow(c.all, kept))
}

// move puts an item where the placement says while its move is on its way.
// It is not replayed on a read on its way: the card keeps that read's
// answer until the move has saved or failed, and the answer or the move's
// result has the item's place by then.
// The siblings it respaces go back with the item if the move fails.
func (c *card) move(id int64, at domain.Placement) {
	placed, respaced := placeRow(c.all, id, at)
	c.moves.hold(respaced...)
	c.setRows(placed)
}

// restore puts items back at the ranks the store holds for them. It is not
// replayed on a read on its way: that read has the store's ranks.
func (c *card) restore(stored map[int64]string) {
	all := slices.Clone(c.all)
	for i, it := range all {
		if rank, ok := stored[it.ID]; ok {
			all[i].Rank = rank
		}
	}
	slices.SortStableFunc(all, domain.CompareItems)
	c.setRows(all)
}

// receive takes the answer to read seq, unless a newer read was asked for.
// An answer that arrives while the card's moves save waits for them.
func (c *card) receive(seq int, items []domain.Item) bool {
	if c.moves.saving() {
		c.moves.park(seq, items)
		return false
	}
	items, ok := c.reads.receive(seq, items)
	if !ok {
		return false
	}
	c.all, c.loaded = items, true
	c.refilter()
	return true
}

// set takes rows no read was asked for: those of the first load, or none
// for a list just created.
func (c *card) set(items []domain.Item) {
	c.all, c.loaded = items, true
	c.refilter()
}

func (c *card) holds(id int64) (domain.Item, bool) {
	if i := rowIndex(c.all, id); i >= 0 {
		return c.all[i], true
	}
	return domain.Item{}, false
}

// refilter narrows the rows to the search, keeping the cursor on its item,
// or near where it was if the item left.
func (c *card) refilter() {
	previous := c.index()
	filter := domain.ItemFilter{Text: c.query}
	if c.query == "" {
		c.rows = c.all
	} else {
		c.rows = make([]domain.Item, 0, len(c.all))
		for _, it := range c.all {
			if filter.Matches(it) {
				c.rows = append(c.rows, it)
			}
		}
	}
	if len(c.rows) == 0 {
		c.cursorID = 0
		c.vp.offset = 0
		return
	}
	if c.indexOf(c.cursorID) < 0 {
		c.cursorID = c.rows[clamp(previous, 0, len(c.rows)-1)].ID
	}
	c.clampView(c.rows)
	c.reveal(c.index())
}

func (c *card) selected() (domain.Item, bool) {
	if len(c.rows) == 0 {
		return domain.Item{}, false
	}
	return c.rows[c.index()], true
}

func (c *card) find(id int64) (domain.Item, bool) {
	if i := c.indexOf(id); i >= 0 {
		return c.rows[i], true
	}
	return domain.Item{}, false
}

func (c *card) selectID(id int64) bool {
	i := c.indexOf(id)
	if i < 0 {
		return false
	}
	c.cursorID = id
	c.anchor.picked(id)
	c.reveal(i)
	return true
}

// reselect puts the cursor back on an item after a write. It is not a choice
// of the user's, so it neither ends following nor overrides it.
func (c *card) reselect(id int64) bool {
	i := c.indexOf(id)
	if i < 0 {
		return false
	}
	if !c.anchor.following {
		c.cursorID = id
		c.reveal(i)
	}
	return true
}

func (c *card) navigate(a action) {
	if len(c.rows) == 0 {
		return
	}
	next := moveCursor(a, c.index(), len(c.rows), c.metrics().pageSize())
	c.cursorID = c.rows[next].ID
	c.anchor.picked(c.cursorID)
	c.revealWithin(next, scrollMargin)
}

func (c *card) scroll(delta int, shown []domain.Item) {
	before := c.vp.offset
	c.vp.scroll(delta, c.bodyRows, c.metrics().stack(shown).lines())
	if c.vp.offset != before {
		c.anchor.stop()
	}
}

func (c *card) clampView(shown []domain.Item) {
	c.vp.clamp(c.bodyRows, c.metrics().stack(shown).lines())
}

func (c *card) hiddenBelow(shown []domain.Item) int {
	return c.metrics().stack(shown).below(c.vp.offset + c.bodyRows)
}

func (c *card) neighbourAfterRemoval(id int64) int64 {
	idx := c.indexOf(id)
	switch {
	case idx < 0:
		return 0
	case idx+1 < len(c.rows):
		return c.rows[idx+1].ID
	case idx > 0:
		return c.rows[idx-1].ID
	}
	return 0
}

func (c *card) moveTarget(down bool, count int) (domain.Placement, bool) {
	if len(c.rows) == 0 {
		return domain.Placement{}, false
	}
	idx := c.index()
	if down {
		target := min(idx+max(1, count), len(c.rows)-1)
		if target == idx {
			return domain.Placement{}, false
		}
		return domain.PlaceAfter(c.rows[target].ID), true
	}
	target := max(idx-max(1, count), 0)
	if target == idx {
		return domain.Placement{}, false
	}
	return domain.PlaceBefore(c.rows[target].ID), true
}

func (c *card) startFilter() tea.Cmd {
	c.filtering = true
	c.filter.SetValue(c.query)
	c.filter.CursorEnd()
	return c.filter.Focus()
}

func (c *card) draft() string { return strings.TrimSpace(c.filter.Value()) }

func (c *card) editFilter(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	c.filter, cmd = c.filter.Update(msg)
	return cmd
}

func (c *card) stopFilterEdit() {
	c.filtering = false
	c.filter.Blur()
}

func (c *card) commitFilter() bool {
	changed := c.query != c.draft()
	c.query = c.draft()
	c.refilter()
	return changed
}

func (c *card) clearFilter() bool {
	changed := c.query != "" || c.filter.Value() != ""
	c.stopFilterEdit()
	c.filter.SetValue("")
	c.query = ""
	c.refilter()
	return changed
}

func (c *card) filterActive() bool { return c.query != "" || c.filtering }
