package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

// entryError is what a validation failure should name: the entry's index
// and id, or -1 for a failure of the whole request.
type entryError struct {
	index int
	id    int64
}

func checkValidation(t *testing.T, name string, err error, want *entryError) {
	t.Helper()
	if want == nil {
		if err != nil {
			t.Errorf("%s: %v, want valid", name, err)
		}
		return
	}
	if !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("%s: got %v, want ErrInvalid", name, err)
		return
	}
	var batch *domain.BatchError
	named := errors.As(err, &batch)
	switch {
	case want.index < 0 && named:
		t.Errorf("%s: names entry %d (id %d), want a failure of the whole request", name, batch.Index, batch.ID)
	case want.index >= 0 && !named:
		t.Errorf("%s: %v names no entry, want entry %d", name, err, want.index)
	case want.index >= 0 && (batch.Index != want.index || batch.ID != want.id):
		t.Errorf("%s: names entry %d (id %d), want entry %d (id %d)", name, batch.Index, batch.ID, want.index, want.id)
	}
}

func whole() *entryError                    { return &entryError{index: -1} }
func entry(index int, id int64) *entryError { return &entryError{index: index, id: id} }
func update(id int64) domain.ItemUpdate {
	return domain.ItemUpdate{Item: domain.Item{ID: id}, ReadAt: now}
}
func placed(u domain.ItemUpdate, at domain.Placement) domain.ItemUpdate {
	u.Placement = &at
	return u
}

func TestValidateItemsUpdate(t *testing.T) {
	unread := domain.ItemUpdate{Item: domain.Item{ID: 2}}
	cases := []struct {
		name    string
		updates []domain.ItemUpdate
		want    *entryError
	}{
		{"one entry", []domain.ItemUpdate{update(1)}, nil},
		{"entries with placements", []domain.ItemUpdate{placed(update(1), domain.PlaceTop()), placed(update(2), domain.PlaceAfter(1))}, nil},
		{"empty", nil, whole()},
		{"no expected updated_at", []domain.ItemUpdate{update(1), unread}, entry(1, 2)},
		{"a repeated id names the second", []domain.ItemUpdate{update(1), update(2), update(1)}, entry(2, 1)},
		{"the first malformed entry wins", []domain.ItemUpdate{update(1), unread, update(1)}, entry(1, 2)},
		{"anchor on top", []domain.ItemUpdate{update(1), placed(update(2), domain.Placement{Kind: domain.PlacedTop, AnchorID: 1})}, entry(1, 2)},
		{"no anchor", []domain.ItemUpdate{placed(update(1), domain.PlaceBefore(0))}, entry(0, 1)},
		{"unknown position", []domain.ItemUpdate{placed(update(1), domain.Placement{Kind: 99})}, entry(0, 1)},
		{"anchored on itself", []domain.ItemUpdate{update(1), placed(update(2), domain.PlaceAfter(2))}, entry(1, 2)},
	}
	for _, tc := range cases {
		checkValidation(t, tc.name, domain.ValidateItemsUpdate(tc.updates), tc.want)
	}
}

func TestValidateItemsCreate(t *testing.T) {
	items := []domain.ItemInput{{Title: "a"}, {Title: "b"}}
	cases := []struct {
		name  string
		at    domain.Placement
		items []domain.ItemInput
		want  *entryError
	}{
		{"bottom", domain.PlaceBottom(), items, nil},
		{"after an anchor", domain.PlaceAfter(4), items, nil},
		{"empty", domain.PlaceBottom(), nil, whole()},
		{"anchor on bottom", domain.Placement{Kind: domain.PlacedBottom, AnchorID: 4}, items, whole()},
		{"no anchor", domain.PlaceAfter(0), items, whole()},
	}
	for _, tc := range cases {
		checkValidation(t, tc.name, domain.ValidateItemsCreate(tc.at, tc.items), tc.want)
	}
}

func TestValidateItemsDelete(t *testing.T) {
	checkValidation(t, "two ids", domain.ValidateItemsDelete([]int64{1, 2}), nil)
	checkValidation(t, "empty", domain.ValidateItemsDelete(nil), whole())
	checkValidation(t, "a repeated id names the second", domain.ValidateItemsDelete([]int64{1, 2, 2}), entry(2, 2))
}

func TestValidateItemsGet(t *testing.T) {
	checkValidation(t, "a repeated id", domain.ValidateItemsGet([]int64{1, 1}), nil)
	checkValidation(t, "empty", domain.ValidateItemsGet(nil), whole())
}

func TestValidateListUpdate(t *testing.T) {
	checkValidation(t, "read at", domain.ValidateListUpdate(now), nil)
	checkValidation(t, "no read at", domain.ValidateListUpdate(time.Time{}), whole())
}
