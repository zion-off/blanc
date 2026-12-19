package verb

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"

	"github.com/zion-off/blanc/plugins/claude-code/internal/protocol"
)

var errNoAction = errors.New("no such action")

type Action interface {
	Definition() protocol.Action
	Available(subject protocol.Subject) bool
	Execute(ctx context.Context, req protocol.RunRequest) (string, error)
}

type Actions struct {
	actions []Action
	log     *slog.Logger
}

func NewActions(actions []Action, log *slog.Logger) Actions {
	return Actions{actions: actions, log: log}
}

func (a Actions) Run(_ context.Context, _ []string, in io.Reader, out io.Writer) error {
	req, err := protocol.Decode[protocol.ActionsRequest](in)
	if err != nil {
		return err
	}
	offered := []protocol.Action{}
	for _, action := range a.actions {
		if action.Available(req.Subject) {
			offered = append(offered, action.Definition())
		}
	}
	a.log.Info("actions offered", "assignee_id", req.Subject.AssigneeID, "count", len(offered))
	return protocol.Encode(out, protocol.Actions{Actions: offered})
}

type Run struct {
	actions map[string]Action
	log     *slog.Logger
}

func NewRun(actions []Action, log *slog.Logger) Run {
	byID := make(map[string]Action, len(actions))
	for _, action := range actions {
		byID[action.Definition().ID] = action
	}
	return Run{actions: byID, log: log}
}

func (r Run) Run(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	if len(args) == 0 {
		return errNoAction
	}
	action, ok := r.actions[args[0]]
	if !ok {
		return fmt.Errorf("%w: %s", errNoAction, args[0])
	}
	req, err := protocol.Decode[protocol.RunRequest](in)
	if err != nil {
		return err
	}
	message, err := action.Execute(ctx, req)
	if err != nil {
		return fmt.Errorf("action %s: %w", args[0], err)
	}
	r.log.Info("action ran", "action", args[0], "assignee_id", req.Subject.AssigneeID, "message", message)
	return protocol.Encode(out, protocol.RunResult{Message: message})
}
