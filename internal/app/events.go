package app

import (
	"context"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

type EventSink interface {
	Publish(ctx context.Context, event domain.Event)
}

type discardSink struct{}

func (discardSink) Publish(context.Context, domain.Event) {}

type Option func(*options)

type options struct {
	sink        EventSink
	author      domain.Author
	suggestions SuggestionSource
	actions     ActionProvider
}

func WithEventSink(sink EventSink) Option {
	return func(o *options) { o.sink = sink }
}

func WithAuthor(author domain.Author) Option {
	return func(o *options) { o.author = author }
}

func WithSuggestionSource(source SuggestionSource) Option {
	return func(o *options) { o.suggestions = source }
}

func WithActionProvider(provider ActionProvider) Option {
	return func(o *options) { o.actions = provider }
}

func resolveOptions(opts []Option) options {
	o := options{sink: discardSink{}, suggestions: noSuggestions{}, actions: noActions{}}
	for _, apply := range opts {
		apply(&o)
	}
	return o
}

type Recorder struct {
	clock  Clock
	author domain.Author
	sink   EventSink
}

func NewRecorder(clock Clock, author domain.Author, sink EventSink) Recorder {
	if author.IsZero() {
		author = domain.UserAuthor
	}
	return Recorder{clock: clock, author: author, sink: sink}
}

func (r Recorder) Now() time.Time { return r.clock.Now() }

func (r Recorder) Author() domain.Author { return r.author }

func (r Recorder) Publish(ctx context.Context, e domain.Event) {
	e.At = r.clock.Now()
	e.Author = r.author
	r.sink.Publish(ctx, e)
}
