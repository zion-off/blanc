package app

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

const knownAssigneesTimeout = 10 * time.Second

// everyList is the scope of the assignee read: every list, archived ones
// too.
var everyList = domain.ListScope{AllLists: true, IncludeArchived: true}

type Suggestion struct {
	Assignee string
	Label    string
	Detail   string
}

type Offer struct {
	Source      string
	Position    int
	Suggestions []Suggestion
}

type SuggestionSource interface {
	Suggest(ctx context.Context, subject Subject, query string) <-chan Offer
}

type noSuggestions struct{}

func (noSuggestions) Suggest(context.Context, Subject, string) <-chan Offer {
	offers := make(chan Offer)
	close(offers)
	return offers
}

type allLists interface {
	All(ctx context.Context) ([]domain.List, error)
}

type itemsByLists interface {
	ByLists(ctx context.Context, scope domain.ListScope, filter domain.ItemFilter) ([]domain.ListItems, error)
}

type Assignees struct {
	lists  allLists
	items  itemsByLists
	source SuggestionSource
	log    *slog.Logger
}

func NewAssignees(lists allLists, items itemsByLists, source SuggestionSource, rec Recorder, log *slog.Logger) *Assignees {
	return &Assignees{lists: lists, items: items, source: source, log: componentLogger(log, "assignees", rec)}
}

func (s *Assignees) Suggest(ctx context.Context, subject Subject, query string) <-chan SuggestionUpdate {
	updates := make(chan SuggestionUpdate)
	progress := NewProgress()
	stream := &suggestionStream{
		offers:   s.source.Suggest(WithProgress(ctx, progress.Report), subject, query),
		progress: progress,
		known:    s.readKnown(ctx),
		out:      updates,
		log:      s.log,
		stats:    streamStats{started: time.Now()},
	}
	go stream.run(ctx)
	return updates
}

func (s *Assignees) readKnown(ctx context.Context) <-chan knownAnswer {
	answer := make(chan knownAnswer, 1)
	go func() {
		names, active, err := s.known(ctx)
		if err != nil && ctx.Err() == nil {
			err = failed(ctx, s.log, "suggest assignees", err)
		}
		answer <- knownAnswer{names: names, active: active, err: err}
	}()
	return answer
}

// known returns the assignees of every list and every item, and when each
// author last created or changed one. It reads the lists and the items at
// the same time, and keeps what one read found when the other fails.
func (s *Assignees) known(ctx context.Context) ([]string, activity, error) {
	ctx, cancel := context.WithTimeout(ctx, knownAssigneesTimeout)
	defer cancel()
	var lists []domain.List
	var perList []domain.ListItems
	var listsErr, itemsErr error
	var wg sync.WaitGroup
	wg.Go(func() { lists, listsErr = s.lists.All(ctx) })
	wg.Go(func() { perList, itemsErr = s.items.ByLists(ctx, everyList, domain.ItemFilter{}) })
	wg.Wait()
	var names []string
	active := activity{}
	for _, l := range lists {
		names = append(names, l.Assignee)
		active.record(l.Authorship, l.CreatedAt, l.UpdatedAt)
	}
	for _, entry := range perList {
		for _, it := range entry.Items {
			names = append(names, it.Assignee)
			active.record(it.Authorship, it.CreatedAt, it.UpdatedAt)
		}
	}
	return names, active, errors.Join(listsErr, itemsErr)
}

func inSourceOrder(offers []Offer) []Suggestion {
	ordered := slices.SortedFunc(slices.Values(offers), func(a, b Offer) int { return cmp.Compare(a.Position, b.Position) })
	var all []Suggestion
	for _, o := range ordered {
		all = append(all, o.Suggestions...)
	}
	return all
}

func mergeSuggestions(offered []Suggestion, known []string, active activity) []Suggestion {
	seen := map[string]bool{}
	merged := make([]Suggestion, 0, len(offered)+len(known))
	add := func(s Suggestion) {
		key := domain.FoldCase(s.Assignee)
		if s.Assignee == "" || seen[key] {
			return
		}
		seen[key] = true
		merged = append(merged, s)
	}
	for _, s := range offered {
		add(s)
	}
	known = slices.Clone(known)
	slices.SortFunc(known, func(a, b string) int { return strings.Compare(domain.FoldCase(a), domain.FoldCase(b)) })
	for _, name := range known {
		add(Suggestion{Assignee: name})
	}
	active.newestFirst(merged)
	return merged
}

func MatchSuggestions(all []Suggestion, text string) []Suggestion {
	query := domain.FoldCase(strings.TrimSpace(text))
	if query == "" {
		return all
	}
	var prefixed, contained []Suggestion
	for _, s := range all {
		assignee, label := domain.FoldCase(s.Assignee), domain.FoldCase(s.Label)
		switch {
		case strings.HasPrefix(assignee, query) || strings.HasPrefix(label, query):
			prefixed = append(prefixed, s)
		case strings.Contains(assignee, query) || strings.Contains(label, query):
			contained = append(contained, s)
		}
	}
	return append(prefixed, contained...)
}
