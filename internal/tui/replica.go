package tui

import (
	"cmp"
	"slices"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

// replica is the data side of the workspace: the statuses, what the view
// has learned of each record, and the guards that keep reads from undoing
// newer edits. The rows of each list live on its card.
type replica struct {
	statuses    *statusBook
	reads       loadGuard[[]domain.ListSummary]
	statusReads loadGuard[[]domain.Status]
	gone        tombstones
	// newest is the updated_at of the newest record seen of each item.
	newest map[int64]time.Time
}

func newReplica() replica {
	return replica{statuses: newStatusBook(nil), gone: newTombstones(), newest: map[int64]time.Time{}}
}

// tombstones remember what was deleted, so a change that was on its way
// before the delete cannot bring it back. Ids are never used again.
type tombstones struct {
	items map[int64]bool
	lists map[int64]bool
}

func newTombstones() tombstones {
	return tombstones{items: map[int64]bool{}, lists: map[int64]bool{}}
}

// anyList finds a list whether or not it is archived.
func (w *workspace) anyList(id int64) (domain.ListSummary, bool) {
	if l, ok := w.list(id); ok {
		return l, true
	}
	for _, l := range w.archived {
		if l.ID == id {
			return l, true
		}
	}
	return domain.ListSummary{}, false
}

// summaries returns every list, archived or not, ordered by id.
func (w *workspace) summaries() []domain.ListSummary {
	all := slices.Concat(w.lists, w.archived)
	slices.SortFunc(all, func(a, b domain.ListSummary) int { return cmp.Compare(a.ID, b.ID) })
	return all
}

// editLists changes the lists. While a read of the summaries is on its way,
// the edit is replayed on its answer.
func (w *workspace) editLists(edit func([]domain.ListSummary) []domain.ListSummary) summaryDiff {
	w.reads.note(edit)
	return w.setSummaries(edit(w.summaries()))
}

// receiveSummaries takes the answer to read seq of the summaries, unless a
// newer read was asked for.
func (w *workspace) receiveSummaries(seq int, summaries []domain.ListSummary) (summaryDiff, bool) {
	summaries, ok := w.reads.receive(seq, summaries)
	if !ok {
		return summaryDiff{}, false
	}
	summaries = slices.DeleteFunc(summaries, func(l domain.ListSummary) bool { return w.gone.lists[l.ID] })
	return w.setSummaries(summaries), true
}

// putList stores a list as the store returned or reported it, unless the
// view holds the same or a newer one. A new list starts with no items.
func (w *workspace) putList(l domain.List) summaryDiff {
	if w.gone.lists[l.ID] {
		return summaryDiff{}
	}
	return w.editLists(func(lists []domain.ListSummary) []domain.ListSummary { return putSummary(lists, l) })
}

func putSummary(lists []domain.ListSummary, l domain.List) []domain.ListSummary {
	i, found := slices.BinarySearchFunc(lists, l.ID, func(s domain.ListSummary, id int64) int { return cmp.Compare(s.ID, id) })
	lists = slices.Clone(lists)
	switch {
	case !found:
		return slices.Insert(lists, i, domain.ListSummary{List: l})
	case l.UpdatedAt.After(lists[i].UpdatedAt):
		lists[i].List = l
	}
	return lists
}

func (w *workspace) dropList(id int64) summaryDiff {
	w.gone.lists[id] = true
	return w.editLists(func(lists []domain.ListSummary) []domain.ListSummary {
		return slices.DeleteFunc(slices.Clone(lists), func(l domain.ListSummary) bool { return l.ID == id })
	})
}

// keeps returns the card of a list whose rows the view keeps current: the
// card is shown, and its rows are loaded or a read of them is on its way.
func (w *workspace) keeps(id int64) (*card, bool) {
	cd, ok := w.cards[id]
	return cd, ok && w.isShown(id) && (cd.loaded || cd.reads.pending())
}

// recount works out the counts of a shown, loaded list from its rows.
func (w *workspace) recount(id int64) {
	cd, ok := w.cards[id]
	if !ok || !cd.loaded || !w.isShown(id) {
		return
	}
	n := tally(cd.all, w.statuses)
	cd.list = n.into(cd.list)
	if i := slices.IndexFunc(w.lists, func(l domain.ListSummary) bool { return l.ID == id }); i >= 0 {
		w.lists[i] = n.into(w.lists[i])
	}
}

func (w *workspace) recountAll() {
	for id := range w.cards {
		w.recount(id)
	}
}

// needs says what to read after an item of a list changed and the view
// could not patch the list's rows: the rows of a shown card that has none,
// or the counts of a list the view keeps no rows of. A deleted list needs
// nothing.
func (w *workspace) needs(id int64) reloadPlan {
	cd, ok := w.cards[id]
	switch {
	case w.gone.lists[id]:
		return reloadPlan{}
	case ok && w.isShown(id) && !cd.loaded && !cd.reads.pending():
		return plan(false, id)
	case ok && w.isShown(id):
		return reloadPlan{}
	}
	return plan(true)
}

// putItem stores the record of an item: it takes the item out of any other
// list it was in and puts it into its list. A record older than one the
// view has had changes nothing, whatever list it names. It returns what
// still has to be read.
func (w *workspace) putItem(it domain.Item, from int64) reloadPlan {
	if w.gone.items[it.ID] || w.outdated(it) {
		return reloadPlan{}
	}
	w.newest[it.ID] = it.UpdatedAt
	for id := range w.cards {
		if cd, ok := w.keeps(id); ok && id != it.ListID {
			cd.edit(func(rows []domain.Item) []domain.Item { return dropRow(rows, it.ID, it.UpdatedAt) })
			w.recount(id)
		}
	}
	if cd, ok := w.keeps(it.ListID); ok {
		cd.put(it)
		w.recount(it.ListID)
	}
	p := w.needs(it.ListID)
	if from != 0 && from != it.ListID {
		p.merge(w.needs(from))
	}
	return p
}

// outdated reports whether the view has had a newer record of an item, in
// any list.
func (w *workspace) outdated(it domain.Item) bool {
	if it.UpdatedAt.Before(w.newest[it.ID]) {
		return true
	}
	for _, cd := range w.cards {
		if held, ok := cd.holds(it.ID); ok && held.UpdatedAt.After(it.UpdatedAt) {
			return true
		}
	}
	return false
}

// dropItem removes a deleted item for good and returns what still has to
// be read.
func (w *workspace) dropItem(listID, id int64) reloadPlan {
	w.gone.items[id] = true
	for cid := range w.cards {
		if cd, ok := w.keeps(cid); ok {
			cd.edit(func(rows []domain.Item) []domain.Item { return dropRow(rows, id, time.Time{}) })
			w.recount(cid)
		}
	}
	return w.needs(listID)
}

// putStored stores what a write stored: a status, the records it returned
// and the items it deleted. It returns what still has to be read.
func (w *workspace) putStored(status *domain.Status, written domain.ItemsWritten, deleted []domain.Item) reloadPlan {
	if status != nil {
		w.putStatus(*status)
	}
	p := w.putWritten(written)
	for _, it := range deleted {
		p.merge(w.dropItem(it.ListID, it.ID))
	}
	return p
}

// receiveRows takes the answer to read seq of a card's rows.
func (w *workspace) receiveRows(cd *card, seq int, items []domain.Item) {
	if cd.receive(seq, items) {
		w.recount(cd.list.ID)
	}
}

// startEmpty shows the card of a list that has just been created without
// reading it: the list has no items yet.
func (w *workspace) startEmpty(id int64) {
	if cd, ok := w.cards[id]; ok && !cd.loaded && !cd.reads.pending() {
		cd.set(nil)
	}
}

// putWritten stores the records a write returned and returns what still
// has to be read.
func (w *workspace) putWritten(written domain.ItemsWritten) reloadPlan {
	var p reloadPlan
	for _, it := range slices.Concat(written.Items, written.Respaced) {
		p.merge(w.putItem(it, 0))
	}
	return p
}

func (w *workspace) setStatuses(statuses []domain.Status) {
	w.statuses = newStatusBook(statuses)
	w.recountAll()
}

// editStatuses changes the statuses. While a read of them is on its way,
// the edit is replayed on its answer.
func (w *workspace) editStatuses(edit func([]domain.Status) []domain.Status) {
	w.statusReads.note(edit)
	w.setStatuses(edit(w.statuses.list))
}

func (w *workspace) receiveStatuses(seq int, statuses []domain.Status) {
	if statuses, ok := w.statusReads.receive(seq, statuses); ok {
		w.setStatuses(statuses)
	}
}

func (w *workspace) putStatus(s domain.Status) {
	w.editStatuses(func(statuses []domain.Status) []domain.Status {
		statuses = slices.DeleteFunc(slices.Clone(statuses), func(x domain.Status) bool { return x.Key == s.Key })
		statuses = append(statuses, s)
		slices.SortFunc(statuses, func(a, b domain.Status) int {
			return cmp.Or(cmp.Compare(a.Position, b.Position), cmp.Compare(a.Key, b.Key))
		})
		return statuses
	})
}

func (w *workspace) dropStatus(key string) {
	w.editStatuses(func(statuses []domain.Status) []domain.Status {
		return slices.DeleteFunc(slices.Clone(statuses), func(x domain.Status) bool { return x.Key == key })
	})
}

// workspaceItems finds the records the view holds.
type workspaceItems struct{ ws *workspace }

func (s workspaceItems) item(list, id int64) (domain.Item, bool) {
	cd, ok := s.ws.cards[list]
	if !ok {
		return domain.Item{}, false
	}
	return cd.holds(id)
}

func (s workspaceItems) list(id int64) (domain.List, bool) {
	l, ok := s.ws.anyList(id)
	return l.List, ok
}
