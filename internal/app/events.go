package app

import (
	"context"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

// EventSink receives what each saved change published. One call carries
// the events of one change: two for a status change (item.updated, then
// item.status_changed), one for any other.
type EventSink interface {
	Publish(ctx context.Context, events ...domain.Event)
}

type discardSink struct{}

func (discardSink) Publish(context.Context, ...domain.Event) {}

type Option func(*options)

type options struct {
	sink        EventSink
	author      domain.Author
	identifier  CallerIdentifier
	suggestions SuggestionSource
	actions     ActionProvider
	checker     ChangeChecker
	limit       func() time.Duration
	sweeps      SweepLog
}

func WithEventSink(sink EventSink) Option {
	return func(o *options) { o.sink = sink }
}

func WithAuthor(author domain.Author) Option {
	return func(o *options) { o.author = author }
}

// WithCallerIdentifier asks identifier for the author at the first change.
// The author of WithAuthor stands when it cannot tell.
func WithCallerIdentifier(identifier CallerIdentifier) Option {
	return func(o *options) { o.identifier = identifier }
}

func WithSuggestionSource(source SuggestionSource) Option {
	return func(o *options) { o.suggestions = source }
}

func WithActionProvider(provider ActionProvider) Option {
	return func(o *options) { o.actions = provider }
}

func WithChangeChecker(checker ChangeChecker) Option {
	return func(o *options) { o.checker = checker }
}

func WithCheckLimit(limit func() time.Duration) Option {
	return func(o *options) { o.limit = limit }
}

// WithSweepLog keeps the time of the last retention sweep in log, so the
// gate holds across processes. Without it the gate holds within the process.
func WithSweepLog(log SweepLog) Option {
	return func(o *options) { o.sweeps = log }
}

func resolveOptions(opts []Option) options {
	o := options{sink: discardSink{}, suggestions: noSuggestions{}, actions: noActions{}, checker: noChecks{}, limit: noCheckLimit, sweeps: &memorySweepLog{}}
	for _, apply := range opts {
		apply(&o)
	}
	return o
}

type Recorder struct {
	clock   Clock
	authors *authorship
	sink    EventSink
	checker ChangeChecker
}

func NewRecorder(clock Clock, author domain.Author, sink EventSink) Recorder {
	if author.IsZero() {
		author = domain.UserAuthor
	}
	return Recorder{clock: clock, authors: fixedAuthorship(author), sink: sink, checker: noChecks{}}
}

func (r Recorder) checkedBy(checker ChangeChecker) Recorder {
	r.checker = checker
	return r
}

func (r Recorder) identifiedBy(identifier CallerIdentifier) Recorder {
	if identifier != nil {
		r.authors = identifiedAuthorship(identifier, r.authors.fallback)
	}
	return r
}

func (r Recorder) Now() time.Time { return r.clock.Now() }

func (r Recorder) ResolveAuthor(ctx context.Context) domain.Author { return r.authors.resolve(ctx) }

func (r Recorder) begin() *recording { return &recording{rec: r} }

func (r Recorder) stamp(ctx context.Context, e domain.Event) domain.Event {
	e.At = r.clock.Now()
	e.Author = r.ResolveAuthor(ctx)
	return e
}
