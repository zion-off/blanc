package verb

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
)

var errNoVerb = errors.New("no verb given")

type Verb interface {
	Run(ctx context.Context, args []string, in io.Reader, out io.Writer) error
}

type Router struct {
	verbs map[string]Verb
	log   *slog.Logger
}

func NewRouter(log *slog.Logger, verbs map[string]Verb) Router {
	return Router{verbs: verbs, log: log}
}

func (r Router) Dispatch(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	if len(args) == 0 {
		return errNoVerb
	}
	name := args[0]
	handler, ok := r.verbs[name]
	if !ok {
		r.log.Debug("verb ignored", "verb", name)
		return nil
	}
	r.log.Debug("verb started", "verb", name)
	if err := handler.Run(ctx, args[1:], in, out); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	r.log.Debug("verb finished", "verb", name)
	return nil
}
