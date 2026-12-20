package domain_test

import (
	"testing"

	"github.com/zion-off/blanc/internal/domain"
)

func TestListRefID(t *testing.T) {
	cases := []struct {
		ref  string
		id   int64
		byID bool
	}{
		{"12", 12, true},
		{"007", 7, true},
		{"Work", 0, false},
		{"12a", 0, false},
		{"", 0, false},
		{"99999999999999999999", 0, false},
	}
	for _, tc := range cases {
		if id, byID := domain.ListRefID(tc.ref); id != tc.id || byID != tc.byID {
			t.Errorf("ListRefID(%q) = %d, %v; want %d, %v", tc.ref, id, byID, tc.id, tc.byID)
		}
	}
}

func TestListMatchesRef(t *testing.T) {
	list := domain.List{ID: 12, Name: "Über Work"}
	for ref, want := range map[string]bool{
		"12":        true,
		"13":        false,
		"über work": true,
		"ÜBER WORK": true,
		"Uber Work": false,
		"Über":      false,
	} {
		if got := list.MatchesRef(ref); got != want {
			t.Errorf("MatchesRef(%q) = %v, want %v", ref, got, want)
		}
	}
	if !domain.SameListName("ΣΟΦΟΣ", "σοφος") || !domain.SameListName("Σ", "ς") || domain.SameListName("ß", "SS") {
		t.Error("SameListName must use Unicode simple case folding")
	}
}
