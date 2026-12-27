package tui

import (
	"cmp"
	"slices"

	"github.com/zion-off/blanc/internal/domain"
)

const (
	boardName       = "Board"
	minColumnWidth  = 26
	minBoardColumns = 2
)

var columnTraits = cardTraits{header: columnHeader{}, captionRows: 1, showsUpdated: true}

// boardSettings is what the board keeps while it is closed.
type boardSettings struct {
	hidden map[string]bool
}

func newBoardSettings() boardSettings { return boardSettings{hidden: map[string]bool{}} }

// boardView is the open board: a column for every status holding the items
// of the shown lists, and what was focused and maximized before it opened.
type boardView struct {
	w       *workspace
	columns []*card
	tally   []statusTally
	// ids keeps the card id of a status for as long as the board is open.
	ids          map[string]cardID
	first, span  int
	follow       followedItem
	query        string
	focus, maxed cardID
}

// followedItem is an item the user moved, which the board selects once it
// stands in its new column.
type followedItem struct {
	item   int64
	status string
}

// statusTally is a status of the board, whether or not its column is shown.
type statusTally struct {
	key   string
	items int
	shown bool
}

// openBoard replaces the grid with the board.
func (w *workspace) openBoard() {
	w.board = &boardView{w: w, ids: map[string]cardID{}, focus: w.focus, maxed: w.maxed}
	w.focus, w.maxed = noCard, noCard
}

func (w *workspace) closeBoard() {
	w.focus, w.maxed = w.board.focus, w.board.maxed
	w.board = nil
	w.fixFocus()
}

func (b *boardView) column(id cardID) (*card, bool) {
	if i := b.columnIndex(id); i >= 0 {
		return b.columns[i], true
	}
	return nil, false
}

func (b *boardView) columnIndex(id cardID) int {
	return slices.IndexFunc(b.columns, func(c *card) bool { return c.id == id })
}

func (b *boardView) columnOf(status string) int {
	return slices.IndexFunc(b.columns, func(c *card) bool { return c.status == status })
}

// cardAt finds a column, or the card of a list. An item on a column belongs
// to the list its record names.
func (b *boardView) cardAt(id cardID) (*card, bool) {
	if cd, ok := b.column(id); ok {
		return cd, true
	}
	cd, ok := b.w.cards[id.list()]
	return cd, ok
}

// sync sorts the rows of the lists' cards into the columns. The board is
// loaded once no read it waits for is left: a failed read does not hold it.
// editing is the item being edited, or 0.
func (b *boardView) sync(editing int64) {
	rows := map[string][]domain.Item{}
	loaded := true
	for _, l := range b.w.lists {
		if !b.w.isShown(l.ID) {
			continue
		}
		cd, ok := b.w.cards[l.ID]
		if !ok || !cd.loaded {
			loaded = loaded && ok && !cd.reads.pending()
			continue
		}
		for _, it := range cd.all {
			rows[it.Status] = append(rows[it.Status], it)
		}
	}
	focusAt := b.columnIndex(b.w.focus)
	b.syncColumns(rows, editing)
	for _, col := range b.columns {
		slices.SortFunc(rows[col.status], newestFirst)
		col.gather(rows[col.status], loaded)
	}
	b.keepFocus(focusAt)
	b.selectFollowed()
	b.keepSelected(editing)
}

// keepFocus puts the focus on the column nearest to where it was, when the
// focused one is gone.
func (b *boardView) keepFocus(was int) {
	if b.columnIndex(b.w.focus) >= 0 {
		return
	}
	b.w.focus = noCard
	if n := len(b.columns); n > 0 {
		b.w.focus = b.columns[clamp(was, 0, n-1)].id
		b.w.revealFocus = true
	}
}

var categoryOrder = []domain.Category{domain.CategoryOpen, domain.CategoryActive, domain.CategoryClosed}

// workflowOrder sorts statuses from not started to finished, keeping their own
// order within a category, so a custom status does not land after the finished
// ones.
func workflowOrder(statuses []domain.Status) []domain.Status {
	sorted := slices.Clone(statuses)
	slices.SortStableFunc(sorted, func(a, b domain.Status) int {
		return cmp.Compare(slices.Index(categoryOrder, a.Category), slices.Index(categoryOrder, b.Category))
	})
	return sorted
}

// syncColumns keeps a column for every status that is not hidden, in workflow
// order, and one for each status of an item that has not been read yet. A
// hidden column shows while its item is edited, so the edit is not lost.
func (b *boardView) syncColumns(rows map[string][]domain.Item, editing int64) {
	keys := make([]string, 0, len(b.w.statuses.list))
	for _, s := range workflowOrder(b.w.statuses.list) {
		keys = append(keys, s.Key)
	}
	var unknown []string
	for key := range rows {
		if _, ok := b.w.statuses.byKey[key]; !ok {
			unknown = append(unknown, key)
		}
	}
	slices.Sort(unknown)
	keys = append(keys, unknown...)
	tally := make([]statusTally, len(keys))
	columns := make([]*card, 0, len(keys))
	for i, key := range keys {
		shown := !b.w.boardPrefs.hidden[key] || editing != 0 && rowIndex(rows[key], editing) >= 0
		tally[i] = statusTally{key: key, items: len(rows[key]), shown: shown}
		if shown {
			columns = append(columns, b.columnFor(key))
		}
	}
	b.columns, b.tally = columns, tally
}

func (b *boardView) columnFor(status string) *card {
	if i := b.columnOf(status); i >= 0 {
		return b.columns[i]
	}
	id, ok := b.ids[status]
	if !ok {
		id = cardID(-1 - len(b.ids))
		b.ids[status] = id
	}
	col := newCard(domain.ListSummary{}, b.w.th)
	col.id, col.traits, col.status, col.query = id, columnTraits, status, b.query
	return col
}

func (b *boardView) selectFollowed() {
	f := b.follow
	if f.item == 0 {
		return
	}
	if i := b.columnOf(f.status); i >= 0 && b.columns[i].selectID(f.item) {
		b.w.focus, b.w.revealFocus = b.columns[i].id, true
		b.follow = followedItem{}
	}
}

// keepSelected keeps the item being edited in the inspector selected when its
// status changes elsewhere, so the edit is not lost.
func (b *boardView) keepSelected(item int64) {
	if item == 0 {
		return
	}
	for _, col := range b.columns {
		if _, ok := col.find(item); ok {
			if col.selectID(item) && col.id != b.w.focus {
				b.w.focus, b.w.revealFocus = col.id, true
			}
			return
		}
	}
}

// shareSearch narrows every column to the search of one of them.
func (b *boardView) shareSearch(from *card) {
	if b.columnIndex(from.id) < 0 {
		return
	}
	b.query = from.query
	for _, col := range b.columns {
		if col == from {
			continue
		}
		col.query = from.query
		col.filter.SetValue(from.query)
		col.refilter()
	}
}

func (b *boardView) focusColumn(i int) bool {
	if i < 0 || i >= len(b.columns) || b.columns[i].id == b.w.focus {
		return false
	}
	b.w.focus = b.columns[i].id
	b.follow = followedItem{}
	return true
}

func (b *boardView) setFocus(id cardID) { b.focusColumn(b.columnIndex(id)) }

func (b *boardView) focusStep(delta int) bool {
	return b.focusColumn(b.columnIndex(b.w.focus) + delta)
}

func (b *boardView) focusNumber(n int) bool { return b.focusColumn(n - 1) }

func (b *boardView) fixFocus() {}

// visibleCards returns the columns on screen.
func (b *boardView) visibleCards() []*card {
	first := clamp(b.first, 0, len(b.columns))
	return b.columns[first:min(first+max(1, b.span), len(b.columns))]
}

// hiddenColumns counts the columns off each side of the screen.
func (b *boardView) hiddenColumns() (left, right int) {
	left = clamp(b.first, 0, len(b.columns))
	return left, len(b.columns) - left - len(b.visibleCards())
}

// arrange fits as many columns beside the inspector as there is room for, and
// moves them so the focused one is on screen when the focus or the width
// changed.
func (b *boardView) arrange(area rect, reveal bool) gridSpec {
	width := b.w.cardArea(area).w
	span := columnSpan(width, len(b.columns))
	if focus := b.columnIndex(b.w.focus); focus >= 0 && (reveal || span != b.span) {
		b.first = min(max(b.first, focus-span+1), focus)
	}
	b.span = span
	b.first = clamp(b.first, 0, max(0, len(b.columns)-span))
	return columnGrid(width, area.h, len(b.visibleCards()))
}

func (b *boardView) scrollsToFocus() bool { return false }

func (b *boardView) settle(editing int64) { b.sync(editing) }

// revealColumn brings the next hidden column of a side on screen.
func (b *boardView) revealColumn(dir int) bool {
	left, right := b.hiddenColumns()
	switch {
	case dir < 0 && left > 0:
		b.focusColumn(left - 1)
	case dir > 0 && right > 0:
		b.focusColumn(left + len(b.visibleCards()))
	default:
		return false
	}
	b.w.revealFocus = true
	return true
}

// dialogHost is none: a column is too narrow to be where a dialog belongs.
func (b *boardView) dialogHost() (rect, bool) { return rect{}, false }

// inspectorWidth is 0: a column has no inspector inside it.
func (b *boardView) inspectorWidth(int) int { return 0 }

func (b *boardView) inspectorShown(id cardID) bool {
	_, ok := b.sidePane(b.w.area)
	return ok && id == b.w.focus
}

func (b *boardView) paneFits() bool { return b.w.split.widthFor(b.w.area.w-2*gridMarginX) > 0 }

func (b *boardView) sidePane(area rect) (rect, bool) { return b.w.sidePaneIn(area, b.keeps()) }

// keeps is the width a wide inspector leaves for the columns.
func (b *boardView) keeps() int {
	return minBoardColumns*minColumnWidth + (minBoardColumns-1)*gridGapX
}

func (b *boardView) paneWidthOf(id cardID) int {
	pane, ok := b.sidePane(b.w.area)
	if !ok || id != b.w.focus {
		return 0
	}
	return pane.w
}

func (b *boardView) resizeInspector(id cardID, x int) {
	if b.inspectorShown(id) {
		b.w.resizeSidePane(x, b.keeps())
	}
}

func (b *boardView) emptyHint(keys *keymap) string {
	return "No columns shown. Press " + keys.label(actChooseStatuses) + " to choose columns."
}

func newestFirst(a, b domain.Item) int {
	return cmp.Or(b.UpdatedAt.Compare(a.UpdatedAt), cmp.Compare(b.ID, a.ID))
}

func sameRecord(a, b domain.Item) bool {
	return a.ID == b.ID && a.ListID == b.ListID && a.UpdatedAt.Equal(b.UpdatedAt)
}

// gather takes rows collected from other cards. Unchanged rows are left
// alone, so a frame does not scroll the card back to its cursor. While the
// lists are first read, a cursor nobody moved stays on the newest item.
func (c *card) gather(rows []domain.Item, loaded bool) {
	loaded = loaded || c.loaded
	if loaded == c.loaded && slices.EqualFunc(c.all, rows, sameRecord) {
		return
	}
	if !c.loaded && c.index() == 0 && c.vp.offset == 0 {
		c.cursorID = 0
	}
	c.all, c.loaded = rows, loaded
	c.refilter()
}
