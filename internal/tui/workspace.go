package tui

import (
	"slices"

	"github.com/zion-off/blanc/internal/domain"
)

// hideEntry is something hidden by hand: a list and where its card was, or
// the column of a status.
type hideEntry struct {
	list   int64
	index  int
	status string
}

type workspace struct {
	th       *theme
	lists    []domain.ListSummary
	archived []domain.ListSummary
	cards    map[int64]*card
	shown    []int64
	focus    cardID
	maxed    cardID
	split    inspectorSplit
	board    *boardView
	// inspectorHidden closes the inspector beside the cards, in both layouts.
	inspectorHidden bool
	// boardPrefs outlives the board.
	boardPrefs boardSettings
	follow     bool
	// viewLists are the lists a view with an explicit set of lists names.
	viewLists []int64
	seen      map[int64]bool
	undo      []hideEntry
	scrollY   int
	grid      gridSpec
	area      rect
	chipOff   int
	replica
	marks       *markBoard
	scroller    *autoScroller
	revealFocus bool
	chipReveal  bool
}

func newWorkspace(th *theme) *workspace {
	return &workspace{th: th, cards: map[int64]*card{}, seen: map[int64]bool{}, boardPrefs: newBoardSettings(), replica: newReplica(), marks: newMarkBoard()}
}

func (w *workspace) init(summaries []domain.ListSummary, ids []int64, maxID int64, follow bool) {
	lists, archived := domain.PartitionArchived(summaries)
	w.lists, w.archived = lists, archived
	w.follow, w.viewLists = follow, ids
	w.seen = make(map[int64]bool, len(lists))
	for _, l := range lists {
		w.seen[l.ID] = true
	}
	w.shown = nil
	for _, id := range ids {
		if _, ok := w.list(id); ok && !slices.Contains(w.shown, id) {
			w.shown = append(w.shown, id)
		}
	}
	w.syncCards()
	w.recountAll()
	w.maxed = 0
	if maxID != 0 && slices.Contains(w.shown, maxID) {
		w.maxed = cardOf(maxID)
	}
	w.focus = 0
	if len(w.shown) > 0 {
		w.focus = cardOf(w.shown[0])
	}
	if w.maxed != 0 {
		w.focus = w.maxed
	}
}

// inView reports whether a list belongs to the view: a change to it shows
// it again when it is hidden.
func (w *workspace) inView(id int64) bool {
	return w.follow || slices.Contains(w.viewLists, id)
}

// listensTo reports whether the view follows changes to a list, so its
// counts stay right: a list of the view, or one it shows.
func (w *workspace) listensTo(id int64) bool {
	return w.inView(id) || w.isShown(id)
}

func (w *workspace) findItem(id cardID, item int64) (domain.Item, bool) {
	cd, ok := w.cardAt(id)
	if !ok {
		return domain.Item{}, false
	}
	return cd.find(item)
}

func (w *workspace) list(id int64) (domain.ListSummary, bool) {
	for _, l := range w.lists {
		if l.ID == id {
			return l, true
		}
	}
	return domain.ListSummary{}, false
}

func (w *workspace) listName(id int64) string {
	l, _ := w.list(id)
	return l.Name
}

func (w *workspace) syncCards() {
	for _, id := range w.wanted() {
		l, ok := w.list(id)
		if !ok {
			continue
		}
		if c, exists := w.cards[id]; exists {
			c.list = l
			continue
		}
		w.cards[id] = newCard(l, w.th)
	}
}

type summaryDiff struct {
	added   []int64
	removed []int64
}

func (w *workspace) setSummaries(summaries []domain.ListSummary) summaryDiff {
	rows, archived := domain.PartitionArchived(summaries)
	w.archived = archived
	var diff summaryDiff
	present := make(map[int64]bool, len(rows))
	for _, r := range rows {
		present[r.ID] = true
		if !w.seen[r.ID] {
			w.seen[r.ID] = true
			diff.added = append(diff.added, r.ID)
		}
	}
	for _, old := range w.lists {
		if !present[old.ID] {
			diff.removed = append(diff.removed, old.ID)
		}
	}
	w.lists = rows
	for _, id := range diff.removed {
		w.forget(id)
	}
	if w.follow {
		for _, id := range diff.added {
			w.show(id)
		}
	}
	w.syncCards()
	w.recountAll()
	w.fixFocus()
	return diff
}

func (w *workspace) forget(id int64) {
	if cd, ok := w.cards[id]; ok {
		cd.moves.drop()
	}
	w.shown = slices.DeleteFunc(w.shown, func(x int64) bool { return x == id })
	delete(w.cards, id)
	delete(w.seen, id)
	w.undo = slices.DeleteFunc(w.undo, func(e hideEntry) bool { return e.list == id })
}

// gridMaxed is the maximized card of the grid, which the board holds while it
// is open.
func (w *workspace) gridMaxed() cardID {
	if w.board != nil {
		return w.board.maxed
	}
	return w.maxed
}

func (w *workspace) isShown(id int64) bool { return slices.Contains(w.shown, id) }

func (w *workspace) number(id int64) int { return slices.Index(w.shown, id) + 1 }

func (w *workspace) focused() *card {
	cd, _ := w.cardAt(w.focus)
	return cd
}

func (w *workspace) show(id int64) bool {
	if _, ok := w.list(id); !ok || w.isShown(id) {
		return false
	}
	at := 0
	for _, l := range w.lists {
		if l.ID == id {
			break
		}
		if p := slices.Index(w.shown, l.ID); p >= 0 {
			at = p + 1
		}
	}
	w.shown = slices.Insert(w.shown, at, id)
	w.syncCards()
	return true
}

// hide takes a card off the screen and remembers it for undoHide.
func (w *workspace) hide(id int64) bool {
	i := slices.Index(w.shown, id)
	if !w.conceal(id) {
		return false
	}
	w.undo = append(w.undo, hideEntry{list: id, index: i})
	return true
}

// conceal takes a card off the screen.
func (w *workspace) conceal(id int64) bool {
	i := slices.Index(w.shown, id)
	if i < 0 {
		return false
	}
	w.shown = slices.Delete(w.shown, i, i+1)
	if w.maxed == cardOf(id) {
		w.maxed = noCard
	}
	if w.focus == cardOf(id) {
		w.focus = 0
		if len(w.shown) > 0 {
			w.focus = cardOf(w.shown[min(i, len(w.shown)-1)])
		}
	}
	return true
}

// takeHidden removes and returns what was hidden last and is still hidden.
// Columns are skipped, and kept, unless the caller can show them.
func (w *workspace) takeHidden(columns bool) (hideEntry, bool) {
	for i := len(w.undo) - 1; i >= 0; i-- {
		e := w.undo[i]
		if e.status != "" && !columns {
			continue
		}
		w.undo = slices.Delete(w.undo, i, i+1)
		if w.stillHidden(e) {
			return e, true
		}
	}
	return hideEntry{}, false
}

func (w *workspace) stillHidden(e hideEntry) bool {
	if e.status != "" {
		return w.boardPrefs.hidden[e.status]
	}
	_, ok := w.list(e.list)
	return ok && !w.isShown(e.list)
}

// restore shows a hidden list again where its card was. The layout decides
// what is focused.
func (w *workspace) restore(e hideEntry) {
	w.shown = slices.Insert(w.shown, min(e.index, len(w.shown)), e.list)
	w.syncCards()
}

func (w *workspace) showAll() []int64 {
	var added []int64
	for _, l := range w.lists {
		if w.show(l.ID) {
			added = append(added, l.ID)
		}
	}
	return added
}

func (w *workspace) hideAll() {
	w.shown = nil
	w.fixFocus()
}

func (w *workspace) setShown(id int64, on bool) bool {
	if on {
		return w.show(id)
	}
	return w.hide(id)
}

func (w *workspace) moveCard(id int64, delta int) bool {
	i := slices.Index(w.shown, id)
	j := i + delta
	if i < 0 || j < 0 || j >= len(w.shown) {
		return false
	}
	w.shown[i], w.shown[j] = w.shown[j], w.shown[i]
	return true
}

func (w *workspace) reorder(id, target int64, after bool) bool {
	if id == target || !w.isShown(id) || !w.isShown(target) {
		return false
	}
	w.shown = slices.DeleteFunc(w.shown, func(x int64) bool { return x == id })
	at := slices.Index(w.shown, target)
	if after {
		at++
	}
	w.shown = slices.Insert(w.shown, at, id)
	return true
}

func (w *workspace) maximize(id cardID) {
	if !w.isShown(id.list()) {
		return
	}
	w.focus = id
	if w.maxed == id {
		w.maxed = noCard
		return
	}
	w.maxed = id
}

func (w *workspace) arrange(area rect, reveal bool) {
	w.area = area
	view := w.view()
	w.grid = view.arrange(area, reveal || w.revealFocus)
	for i, c := range view.visibleCards() {
		cell := w.grid.cell(i)
		resized := c.setBody(cell.h-c.chrome(), itemTextWidth(cell.w-view.inspectorWidth(cell.w)))
		w.scroller.apply(c, w.statuses, resized)
		if view.scrollsToFocus() && (reveal || w.revealFocus) && c.id == w.focus {
			w.scrollY = scrollToShow(w.scrollY, cell, area.h)
		}
	}
	w.scrollY = clampScroll(w.scrollY, w.grid.contentH, area.h)
	w.chipReveal = w.chipReveal || w.revealFocus
	w.revealFocus = false
}

func (w *workspace) cellFor(id cardID) (rect, bool) {
	cards := w.visibleCards()
	for i, c := range cards {
		if c.id == id {
			return w.grid.cell(i), true
		}
	}
	return rect{}, false
}

func (w *workspace) modalRect(termW, termH, boxW, boxH int) rect {
	host := rect{0, 0, termW, termH}
	if cell, ok := w.view().dialogHost(); ok {
		visible := cell.shift(w.area.x, w.area.y-w.scrollY).intersect(w.area)
		if !visible.empty() && boxW <= visible.w && boxH <= visible.h {
			host = visible
		}
	}
	return centeredIn(host, termW, termH, boxW, boxH)
}

func (w *workspace) counts() (shown, total int) { return len(w.shown), len(w.lists) }
