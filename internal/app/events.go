package app

import (
	"context"

	"github.com/zion-off/blanc/internal/domain"
)

type EventSink interface {
	Publish(ctx context.Context, event domain.Event)
}

type discardSink struct{}

func (discardSink) Publish(context.Context, domain.Event) {}

type Option func(*options)

type options struct {
	sink EventSink
}

func WithEventSink(sink EventSink) Option {
	return func(o *options) { o.sink = sink }
}

func resolveOptions(opts []Option) options {
	o := options{sink: discardSink{}}
	for _, apply := range opts {
		apply(&o)
	}
	return o
}
