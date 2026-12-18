package domain

import (
	"slices"
	"strings"
	"unicode"
)

func FoldCase(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		b.WriteRune(foldRune(r))
	}
	return b.String()
}

func foldRune(r rune) rune {
	least := r
	for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
		least = min(least, f)
	}
	return least
}

func (f ItemFilter) Matches(it Item) bool {
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, it.Status) {
		return false
	}
	if f.Assignee != "" && !strings.EqualFold(it.Assignee, f.Assignee) {
		return false
	}
	if f.Text == "" {
		return true
	}
	text := FoldCase(f.Text)
	return strings.Contains(FoldCase(it.Title), text) || strings.Contains(FoldCase(it.Notes), text)
}
