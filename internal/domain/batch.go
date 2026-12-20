package domain

import "time"

// ListScope names the lists a read covers: the lists in ListIDs, or with
// AllLists every list that is not archived, and archived ones too with
// IncludeArchived.
type ListScope struct {
	ListIDs         []int64
	AllLists        bool
	IncludeArchived bool
}

// ListsOf is the scope of the lists with the given ids.
func ListsOf(ids ...int64) ListScope { return ListScope{ListIDs: ids} }

// Validate reports a scope that names both explicit lists and every list,
// or neither.
func (s ListScope) Validate() error {
	switch {
	case s.AllLists && len(s.ListIDs) > 0:
		return Invalid("a scope takes list_ids or all_lists, not both")
	case !s.AllLists && len(s.ListIDs) == 0:
		return Invalid("a scope needs list_ids or all_lists")
	}
	return nil
}

// ListItems is the items of one list that a read returned, in (rank, id)
// order.
type ListItems struct {
	ListID int64
	Items  []Item
}

// ItemUpdate is one entry of a batch update. Item replaces the stored
// record if its updated_at, as it stood before the batch, still equals
// ReadAt. An Item.ListID of 0 or the stored list keeps the list; any other
// id moves the item to that list, at Placement or the bottom. A Placement
// alone moves it within its list; neither keeps its rank. The store picks
// the rank, so Item.Rank is ignored.
type ItemUpdate struct {
	Item      Item
	ReadAt    time.Time
	Placement *Placement
}

// ItemsWritten is the outcome of a batch write: the items written, in the
// order of the batch, and the items already in a list whose rank the store
// changed to make room for them. Both hold each record as it stands when
// the batch commits, so an item can be in both.
type ItemsWritten struct {
	Items    []Item
	Respaced []Item
}

// BatchError is the failure of one entry of a batch write. Index counts
// from 0; ID is the item the entry names, or 0 for an entry with no id.
type BatchError struct {
	Index int
	ID    int64
	Err   error
}

func (e *BatchError) Error() string { return e.Err.Error() }

func (e *BatchError) Unwrap() error { return e.Err }

// InEntry marks err as the failure of the entry at index of a batch.
func InEntry(index int, id int64, err error) error {
	return &BatchError{Index: index, ID: id, Err: err}
}
