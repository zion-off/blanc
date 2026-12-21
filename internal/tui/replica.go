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
