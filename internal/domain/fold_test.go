package domain_test

import (
	"strings"
	"testing"
	"unicode"

	"github.com/zion-off/blanc/internal/domain"
)

func TestFoldCase(t *testing.T) {
	pairs := []struct {
		a, b string
	}{
		{"Work", "wORK"},
		{"Über", "über"},
		{"Ärger", "ärger"},
		{"été", "ÉTÉ"},
		{"ZOË", "zoë"},
		{"ΟΔΥΣΣΕΥΣ", "οδυσσευς"},
		{"σ", "ς"},
		{"Σ", "ς"},
		{"ſ", "s"},
		{"\u212A", "k"},
		{"ß", "SS"},
		{"SS", "ß"},
		{"ß", "ẞ"},
		{"İ", "i"},
		{"ı", "I"},
		{"ﬁ", "fi"},
		{"ab", "a"},
		{"", ""},
	}
	for _, p := range pairs {
		got := domain.FoldCase(p.a) == domain.FoldCase(p.b)
		if want := strings.EqualFold(p.a, p.b); got != want {
			t.Errorf("FoldCase(%q) == FoldCase(%q) is %v; strings.EqualFold says %v", p.a, p.b, got, want)
		}
	}

	for r := rune(0); r <= unicode.MaxRune; r++ {
		if r >= 0xD800 && r <= 0xDFFF {
			continue
		}
		s := string(r)
		folded := domain.FoldCase(s)
		if !strings.EqualFold(s, folded) {
			t.Fatalf("FoldCase(%U) = %q is not case-equal to its input", r, folded)
		}
		if domain.FoldCase(folded) != folded {
			t.Fatalf("FoldCase is not idempotent for %U", r)
		}
		if other := string(unicode.SimpleFold(r)); domain.FoldCase(other) != folded {
			t.Fatalf("FoldCase(%U) = %q but FoldCase of its fold partner %q = %q", r, folded, other, domain.FoldCase(other))
		}
	}
}

func TestItemFilterMatches(t *testing.T) {
	it := domain.Item{Title: "Οδυσσεύς sails home", Notes: "pack the ÉTÉ gear", Status: domain.StatusTodo, Assignee: "Zoë"}
	cases := []struct {
		name   string
		filter domain.ItemFilter
		want   bool
	}{
		{"empty filter", domain.ItemFilter{}, true},
		{"assignee in another case", domain.ItemFilter{Assignee: "ZOË"}, true},
		{"assignee is not a substring match", domain.ItemFilter{Assignee: "zo"}, false},
		{"other assignee", domain.ItemFilter{Assignee: "sam"}, false},
		{"title text across Greek case and final sigma", domain.ItemFilter{Text: "ΟΔΥΣΣΕΎΣ"}, true},
		{"notes text across accented case", domain.ItemFilter{Text: "été"}, true},
		{"wildcards are literal", domain.ItemFilter{Text: "%"}, false},
		{"no match", domain.ItemFilter{Text: "nothing"}, false},
		{"status listed", domain.ItemFilter{Statuses: []string{domain.StatusDone, domain.StatusTodo}}, true},
		{"status not listed", domain.ItemFilter{Statuses: []string{domain.StatusDone}}, false},
		{"all filters together", domain.ItemFilter{Statuses: []string{domain.StatusTodo}, Assignee: "zoë", Text: "SAILS"}, true},
		{"one filter failing fails the match", domain.ItemFilter{Assignee: "zoë", Text: "missing"}, false},
	}
	for _, c := range cases {
		if got := c.filter.Matches(it); got != c.want {
			t.Errorf("%s: Matches(%+v) = %v, want %v", c.name, c.filter, got, c.want)
		}
	}
}
