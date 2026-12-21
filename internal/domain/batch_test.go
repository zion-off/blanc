package domain_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/rank"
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
		if got := domain.ParsePlacement(at.Position(), at.AnchorID); got != at {
			t.Errorf("ParsePlacement(%q) = %+v, want %+v", at.Position(), got, at)
		}
	}
	middle := domain.ParsePlacement("middle", 0)
	err := domain.ValidateItemsCreate(middle, []domain.ItemInput{{Title: "t"}})
	if !errors.Is(err, domain.ErrInvalid) || !strings.Contains(err.Error(), `"middle"`) {
		t.Errorf("unknown position: got %v, want ErrInvalid naming \"middle\"", err)
	}
	if got := middle.Position(); got != "middle" {
		t.Errorf("Position() = %q, want the name that was parsed", got)
	}
	if err := domain.ValidateItemsCreate(domain.ParsePlacement("", 0), []domain.ItemInput{{Title: "t"}}); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("empty position: got %v, want ErrInvalid", err)
	}
}

func TestPlacementRank(t *testing.T) {
	cases := []struct {
		at   domain.Placement
		want rank.Placement
	}{
		{domain.PlaceTop(), rank.Placement{Position: rank.Top}},
		{domain.PlaceBottom(), rank.Placement{Position: rank.Bottom}},
		{domain.PlaceBefore(3), rank.Placement{Position: rank.Before, AnchorID: 3}},
		{domain.PlaceAfter(4), rank.Placement{Position: rank.After, AnchorID: 4}},
		{domain.Placement{Kind: 99}, rank.Placement{}},
	}
	for _, tc := range cases {
		if got := tc.at.Rank(); got != tc.want {
			t.Errorf("%+v.Rank() = %+v, want %+v", tc.at, got, tc.want)
		}
	}
}

func TestPlacementPlan(t *testing.T) {
	siblings := []rank.Ranked{{ID: 1, Rank: "a0"}, {ID: 2, Rank: "a1"}}
	plan, err := domain.PlaceAfter(1).Plan(7, siblings, 1)
	if err != nil || !slices.Equal(plan.Ranks, []string{"a0V"}) {
		t.Errorf("Plan(after 1) = %+v, %v; want ranks [a0V]", plan, err)
	}

	cases := []struct {
		name     string
		at       domain.Placement
		siblings []rank.Ranked
		invalid  bool
		message  string
	}{
		{"anchor not in the list", domain.PlaceAfter(9), siblings, true, "item 9 is not in list 7"},
		{"no anchor", domain.PlaceBefore(0), siblings, true, `placement "before" needs anchor_id`},
		{"anchor on top", domain.Placement{Kind: domain.PlacedTop, AnchorID: 1}, siblings, true, "invalid placement: top takes no anchor"},
		{"unknown kind", domain.Placement{Kind: 99}, siblings, true, `invalid placement: unknown position ""`},
		{"corrupt rank beside the place", domain.PlaceTop(), []rank.Ranked{{ID: 1, Rank: "a~"}}, false, `place items in list 7: invalid rank key: "a~"`},
		{"siblings out of order", domain.PlaceTop(), []rank.Ranked{{ID: 1, Rank: "a1"}, {ID: 2, Rank: "a0"}}, false, ""},
	}
	for _, tc := range cases {
		_, err := tc.at.Plan(7, tc.siblings, 1)
		if err == nil {
			t.Errorf("%s: no error", tc.name)
			continue
		}
		if got := errors.Is(err, domain.ErrInvalid); got != tc.invalid {
			t.Errorf("%s: %v is invalid = %t, want %t", tc.name, err, got, tc.invalid)
		}
		if tc.message != "" && err.Error() != tc.message {
			t.Errorf("%s: message %q, want %q", tc.name, err, tc.message)
		}
	}
}
