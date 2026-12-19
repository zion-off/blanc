package verb

import (
	"context"
	"errors"
	"io"
	"log/slog"

	"github.com/zion-off/blanc/plugins/claude-code/internal/notice"
	"github.com/zion-off/blanc/plugins/claude-code/internal/protocol"
)

type Dispatcher interface {
	Dispatch(ctx context.Context, n notice.Notice) error
}

type Event struct {
	dispatcher Dispatcher
	log        *slog.Logger
}

func NewEvent(dispatcher Dispatcher, log *slog.Logger) Event {
	return Event{dispatcher: dispatcher, log: log}
}

func (e Event) Run(ctx context.Context, _ []string, in io.Reader, _ io.Writer) error {
	event, err := protocol.Decode[protocol.Event](in)
	if err != nil {
		return err
	}
	notices := notice.Classify(event)
	e.log.Info("event received", "event", event.Name, "author", event.Author, "notices", len(notices))
	var failures []error
	for _, n := range notices {
		if err := e.dispatcher.Dispatch(ctx, n); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}
