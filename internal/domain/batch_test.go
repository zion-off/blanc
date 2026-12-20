package domain_test

import (
	"errors"
	"testing"

	"github.com/zion-off/blanc/internal/domain"
)

func TestListScopeValidate(t *testing.T) {
	cases := []struct {
		name  string
		scope domain.ListScope
		valid bool
	}{
		{"list ids", domain.ListsOf(1, 2), true},
		{"all lists", domain.ListScope{AllLists: true}, true},
		{"all lists with archived ones", domain.ListScope{AllLists: true, IncludeArchived: true}, true},
		{"both", domain.ListScope{AllLists: true, ListIDs: []int64{1}}, false},
		{"neither", domain.ListScope{}, false},
		{"an empty list of ids", domain.ListsOf(), false},
	}
	for _, tc := range cases {
		err := tc.scope.Validate()
		if tc.valid && err != nil {
			t.Errorf("%s: %v, want valid", tc.name, err)
		}
		if !tc.valid && !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("%s: got %v, want ErrInvalid", tc.name, err)
		}
	}
}

func TestBatchErrorKeepsTheKindAndMessageOfTheEntry(t *testing.T) {
	err := domain.InEntry(2, 12, domain.Conflict("item", "12"))
	if !errors.Is(err, domain.ErrConflict) {
		t.Errorf("errors.Is(ErrConflict) = false for %v", err)
	}
	if err.Error() != domain.Conflict("item", "12").Error() {
		t.Errorf("message = %q, want the entry's message", err)
	}
	var batch *domain.BatchError
	if !errors.As(err, &batch) || batch.Index != 2 || batch.ID != 12 {
		t.Errorf("BatchError = %+v", batch)
	}
}

func TestPlacementPositionsRoundTrip(t *testing.T) {
	for _, at := range []domain.Placement{domain.PlaceTop(), domain.PlaceBottom(), domain.PlaceBefore(3), domain.PlaceAfter(4)} {
		got, err := domain.ParsePlacement(at.Position(), at.AnchorID)
		if err != nil || got != at {
			t.Errorf("ParsePlacement(%q) = %+v, %v; want %+v", at.Position(), got, err, at)
		}
	}
	if _, err := domain.ParsePlacement("middle", 0); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("unknown position: got %v, want ErrInvalid", err)
	}
}
