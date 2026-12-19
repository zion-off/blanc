package app

import (
	"cmp"
	"context"
	"log/slog"
	"slices"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/zion-off/blanc/internal/domain"
)

const (
	maxConcurrentListReads = 8
	knownAssigneesTimeout  = 10 * time.Second
)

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

type itemsByList interface {
	ByList(ctx context.Context, listID int64, filter domain.ItemFilter) ([]domain.Item, error)
}

type Assignees struct {
	lists  allLists
	items  itemsByList
	source SuggestionSource
	log    *slog.Logger
}

func NewAssignees(lists allLists, items itemsByList, source SuggestionSource, rec Recorder, log *slog.Logger) *Assignees {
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
		names, err := s.known(ctx)
		if err != nil && ctx.Err() == nil {
			err = failed(ctx, s.log, "suggest assignees", err)
		}
		answer <- knownAnswer{names: names, err: err}
	}()
	return answer
}

func (s *Assignees) known(ctx context.Context) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, knownAssigneesTimeout)
	defer cancel()
	lists, err := s.lists.All(ctx)
	if err != nil {
		return nil, err
	}
	perList := make([][]domain.Item, len(lists))
	group, groupCtx := errgroup.WithContext(ctx)
	group.SetLimit(maxConcurrentListReads)
	for i, l := range lists {
		group.Go(func() (err error) {
			perList[i], err = s.items.ByList(groupCtx, l.ID, domain.ItemFilter{})
			return err
		})
	}
	if err := group.Wait(); err != nil {
		return nil, err
	}
	var names []string
	for i, l := range lists {
		names = append(names, l.Assignee)
		for _, it := range perList[i] {
			names = append(names, it.Assignee)
		}
	}
	return names, nil
}

func inSourceOrder(offers []Offer) []Suggestion {
	ordered := slices.SortedFunc(slices.Values(offers), func(a, b Offer) int { return cmp.Compare(a.Position, b.Position) })
	var all []Suggestion
	for _, o := range ordered {
		all = append(all, o.Suggestions...)
	}
	return all
}

func mergeSuggestions(offered []Suggestion, known []string) []Suggestion {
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
