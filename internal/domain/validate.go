package domain

import "time"

// The functions below are the checks a store makes on a whole request
// before it applies anything. A failure names the first malformed entry,
// with kind invalid. Failures found while the entries are applied, such as
// an unknown item or a stale write, come only after the whole request
// passed these checks, so every store names the same entry for the same
// request.

// ValidateItemsGet checks a read of items by id: it needs at least one id.
func ValidateItemsGet(ids []int64) error {
	if len(ids) == 0 {
		return Invalid("no item ids to read")
	}
	return nil
}

// ValidateItemsCreate checks a batch create: it needs at least one item and
// a placement that fits some list.
func ValidateItemsCreate(at Placement, items []ItemInput) error {
	if len(items) == 0 {
		return Invalid("no items to create")
	}
	return at.validate()
}

// ValidateItemsUpdate checks a batch update: it needs at least one entry,
// and each entry needs the updated_at its item was read at, an id no
// earlier entry names, and a placement that fits some list and is not
// anchored on the item itself.
func ValidateItemsUpdate(updates []ItemUpdate) error {
	if len(updates) == 0 {
		return Invalid("no items to update")
	}
	seen := make(map[int64]bool, len(updates))
	for i, u := range updates {
		if err := u.validate(seen); err != nil {
			return InEntry(i, u.Item.ID, err)
		}
		seen[u.Item.ID] = true
	}
	return nil
}

func (u ItemUpdate) validate(seen map[int64]bool) error {
	id := u.Item.ID
	if u.ReadAt.IsZero() {
		return Invalid("expected_updated_at is required")
	}
	if seen[id] {
		return Invalid("item %d appears more than once", id)
	}
	if u.Placement == nil {
		return nil
	}
	if err := u.Placement.validate(); err != nil {
		return err
	}
	if u.Placement.AnchorID != 0 && u.Placement.AnchorID == id {
		return Invalid("item %d cannot be placed next to itself", id)
	}
	return nil
}

// ValidateItemsDelete checks a batch delete: it needs at least one id, and
// no id twice.
func ValidateItemsDelete(ids []int64) error {
	if len(ids) == 0 {
		return Invalid("no items to delete")
	}
	seen := make(map[int64]bool, len(ids))
	for i, id := range ids {
		if seen[id] {
			return InEntry(i, id, Invalid("item %d appears more than once", id))
		}
		seen[id] = true
	}
	return nil
}

// ValidateListUpdate checks a list update: it needs the updated_at the list
// was read at.
func ValidateListUpdate(readAt time.Time) error {
	if readAt.IsZero() {
		return Invalid("expected_updated_at is required")
	}
	return nil
}
