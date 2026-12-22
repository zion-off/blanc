package app

import (
	"slices"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

type activity map[string]time.Time

func (a activity) record(by domain.Authorship, created, updated time.Time) {
	a.note(by.CreatedBy, created)
	a.note(by.UpdatedBy, updated)
}

func (a activity) note(author domain.Author, at time.Time) {
	key := domain.FoldCase(author.String())
	if at.After(a[key]) {
		a[key] = at
	}
}

func (a activity) newestFirst(suggestions []Suggestion) {
	slices.SortStableFunc(suggestions, func(x, y Suggestion) int {
		return a[domain.FoldCase(y.Assignee)].Compare(a[domain.FoldCase(x.Assignee)])
	})
}
