package dispatch

import (
	"context"

	"github.com/zion-off/blanc/plugins/claude-code/internal/terminal"
)

type Launcher struct {
	starter   terminal.Starter
	messenger Messenger
}

func NewLauncher(starter terminal.Starter, messenger Messenger) Launcher {
	return Launcher{starter: starter, messenger: messenger}
}

func (l Launcher) Launch(ctx context.Context, plan Plan) (string, error) {
	started, err := l.starter.Start(ctx, terminal.StartSpec{SessionID: plan.ID, Name: plan.Name, Cwd: plan.Cwd, Prompt: plan.Prompt})
	if err != nil {
		return "", &stageError{reason: "the session could not be started", err: err}
	}
	if started.PromptDelivered {
		return started.SessionID, nil
	}
	body, err := plan.Prompt(started.SessionID)
	if err != nil {
		return "", &stageError{reason: "the session started but its first message could not be built", err: err}
	}
	if _, err := l.messenger.Send(ctx, started.SessionID, body); err != nil {
		return "", &stageError{reason: "the session started but its first message could not be written", err: err}
	}
	return started.SessionID, nil
}
