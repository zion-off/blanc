package plugins

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

const identifyTimeout = 2 * time.Second

var errInvalidID = errors.New("id must be one line of text that fits an assignee")

// Identifier asks the plugins which of them runs this process.
type Identifier struct{ set *Set }

func NewIdentifier(set *Set) *Identifier { return &Identifier{set: set} }

// Identify returns the assignee of the one plugin that claims the caller.
// No claim, or more than one, identifies nobody.
func (i *Identifier) Identify(ctx context.Context) (domain.Author, bool) {
	found := i.set.found()
	claims := make([]domain.Author, len(found))
	var wg sync.WaitGroup
	for n, p := range found {
		wg.Go(func() { claims[n] = p.identify(ctx) })
	}
	wg.Wait()
	var claimed []domain.Author
	var names []string
	for _, claim := range claims {
		if !claim.IsZero() {
			claimed = append(claimed, claim)
			names = append(names, claim.String())
		}
	}
	switch len(claimed) {
	case 0:
		i.set.log.DebugContext(ctx, "caller not identified by any plugin", "plugins", len(found))
		return domain.Author{}, false
	case 1:
		i.set.log.InfoContext(ctx, "caller identified", "author", names[0])
		return claimed[0], true
	}
	i.set.log.WarnContext(ctx, "caller not identified: more than one plugin claims it", "claims", names)
	return domain.Author{}, false
}

func (p *plugin) identify(ctx context.Context) domain.Author {
	var author domain.Author
	x := exchange{
		verb:  "identify",
		limit: identifyTimeout,
		since: time.Now(),
		input: identifyInput{ProtocolVersion: ProtocolVersion},
		decode: func(value []byte) ([]any, error) {
			var out struct {
				ID *string `json:"id"`
			}
			if err := decodeJSON(value, &out); err != nil {
				return nil, err
			}
			if out.ID == nil {
				return []any{"identified", false}, nil
			}
			parsed, err := p.author(*out.ID)
			if err != nil {
				return nil, errInvalidID
			}
			author = parsed
			return []any{"identified", true}, nil
		},
	}
	described, err := p.describedFor(ctx, x)
	if err != nil {
		p.log.WarnContext(ctx, "caller not identified: plugin not described in time", "plugin", p.spec.Name, "limit", x.limit, "error", err)
		return domain.Author{}
	}
	if !described.identify {
		return domain.Author{}
	}
	if err := p.call(ctx, x); err != nil {
		return domain.Author{}
	}
	return author
}

type identifyInput struct {
	ProtocolVersion int `json:"protocol_version"`
}

func (p *plugin) author(id string) (domain.Author, error) {
	if id == "" {
		return domain.Author{}, errInvalidID
	}
	assignee, err := p.assignee(id)
	if err != nil {
		return domain.Author{}, err
	}
	return domain.ParseAuthor(assignee)
}
