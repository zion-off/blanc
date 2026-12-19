package plugins

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

type suggestInput struct {
	ProtocolVersion int            `json:"protocol_version"`
	Subject         subjectPayload `json:"subject"`
	Query           string         `json:"query"`
}

type offeredSuggestion struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Detail string `json:"detail"`
}

type Suggester struct{ set *Set }

func NewSuggester(set *Set) *Suggester { return &Suggester{set: set} }

func (s *Suggester) Suggest(ctx context.Context, subject app.Subject, query string) <-chan app.Offer {
	found := s.set.found()
	offers := make(chan app.Offer, len(found))
	var wg sync.WaitGroup
	for _, p := range found {
		wg.Go(func() {
			offers <- app.Offer{Source: p.spec.Name, Position: p.position, Suggestions: p.suggest(ctx, subject, query)}
		})
	}
	go func() {
		wg.Wait()
		close(offers)
	}()
	return offers
}

func (p *plugin) suggest(ctx context.Context, subject app.Subject, query string) []app.Suggestion {
	started := time.Now()
	if p.menuDescribed(ctx, "suggest", started) != nil {
		return nil
	}
	var kept []app.Suggestion
	err := p.call(ctx, exchange{
		verb:     "suggest",
		limit:    p.spec.MenuTimeout(),
		since:    started,
		input:    suggestInput{ProtocolVersion: ProtocolVersion, Subject: p.subject(subject), Query: query},
		progress: p.relay(ctx),
		decode: func(value []byte) ([]any, error) {
			var out struct {
				Suggestions []offeredSuggestion `json:"suggestions"`
			}
			if err := decodeJSON(value, &out); err != nil {
				return nil, err
			}
			var dropped []string
			for _, o := range out.Suggestions {
				s, problem := p.suggestion(o)
				if problem != "" {
					dropped = append(dropped, problem)
					continue
				}
				kept = append(kept, s)
			}
			return countAttrs("suggestions", len(kept), dropped), nil
		},
	})
	if err != nil {
		return nil
	}
	return kept
}

func (p *plugin) menuDescribed(ctx context.Context, verb string, started time.Time) error {
	d, err := p.descriptionBy(ctx, started.Add(p.spec.MenuTimeout()))
	if err != nil {
		outcome := "skipped: " + err.Error()
		if errors.Is(ctx.Err(), context.Canceled) {
			outcome = outcomeCancelled
		}
		p.log.InfoContext(ctx, "plugin call skipped", "plugin", p.spec.Name, "verb", verb, "duration", time.Since(started), "outcome", outcome)
		return err
	}
	return d.unsupported()
}

func (p *plugin) suggestion(o offeredSuggestion) (app.Suggestion, string) {
	if o.ID == "" {
		return app.Suggestion{}, "empty id"
	}
	assignee := p.spec.Name + ":" + o.ID
	parsed, err := domain.ParseAssignee(assignee)
	switch {
	case err != nil:
		return app.Suggestion{}, err.Error()
	case parsed != assignee:
		return app.Suggestion{}, "assignee must not start or end with a space"
	}
	label := o.Label
	if label == "" {
		label = o.ID
	}
	return app.Suggestion{Assignee: assignee, Label: label, Detail: o.Detail}, ""
}

func countAttrs(name string, kept int, dropped []string) []any {
	attrs := []any{name, kept}
	if n := len(dropped); n > 0 {
		slices.Sort(dropped)
		attrs = append(attrs, "dropped", n, "dropped_reasons", slices.Compact(dropped))
	}
	return attrs
}
