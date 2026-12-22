package app

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"

	"github.com/zion-off/blanc/internal/domain"
)

// CallerIdentifier names who runs this process, when it can tell.
type CallerIdentifier interface {
	Identify(ctx context.Context) (domain.Author, bool)
}

type authorship struct {
	identifier CallerIdentifier
	fallback   domain.Author

	once     sync.Once
	resolved atomic.Pointer[domain.Author]
}

func fixedAuthorship(author domain.Author) *authorship {
	a := &authorship{fallback: author}
	a.resolved.Store(&author)
	return a
}

func identifiedAuthorship(identifier CallerIdentifier, fallback domain.Author) *authorship {
	return &authorship{identifier: identifier, fallback: fallback}
}

func (a *authorship) resolve(ctx context.Context) domain.Author {
	a.once.Do(func() {
		if a.resolved.Load() != nil {
			return
		}
		author, ok := a.identifier.Identify(context.WithoutCancel(ctx))
		if !ok {
			author = a.fallback
		}
		a.resolved.Store(&author)
	})
	return a.known()
}

func (a *authorship) known() domain.Author {
	if author := a.resolved.Load(); author != nil {
		return *author
	}
	return domain.Author{}
}

type authorLog struct {
	slog.Handler
	authors *authorship
}

func (h authorLog) Handle(ctx context.Context, r slog.Record) error {
	if author := h.authors.known(); !author.IsZero() {
		r = r.Clone()
		r.AddAttrs(slog.String("author", author.String()))
	}
	return h.Handler.Handle(ctx, r)
}

func (h authorLog) WithAttrs(attrs []slog.Attr) slog.Handler {
	return authorLog{Handler: h.Handler.WithAttrs(attrs), authors: h.authors}
}

func (h authorLog) WithGroup(name string) slog.Handler {
	return authorLog{Handler: h.Handler.WithGroup(name), authors: h.authors}
}
