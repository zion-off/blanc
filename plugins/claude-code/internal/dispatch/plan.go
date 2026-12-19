package dispatch

import (
	"context"
	"fmt"

	"github.com/zion-off/blanc/plugins/claude-code/internal/notice"
	"github.com/zion-off/blanc/plugins/claude-code/internal/protocol"
	"github.com/zion-off/blanc/plugins/claude-code/internal/terminal"
	"github.com/zion-off/blanc/plugins/claude-code/internal/text"
)

const sessionNameLimit = 60

type Plan struct {
	ID     string
	Name   string
	Cwd    string
	Prompt terminal.Prompt
}

type Planner struct {
	cwd      WorkingDirectory
	renderer Renderer
	newID    func() string
}

func NewPlanner(cwd WorkingDirectory, renderer Renderer, newID func() string) Planner {
	return Planner{cwd: cwd, renderer: renderer, newID: newID}
}

func (p Planner) Plan(ctx context.Context, n notice.Notice) (Plan, error) {
	cwd, err := p.cwd.For(ctx, n)
	if err != nil {
		return Plan{}, &stageError{reason: err.Error(), err: err}
	}
	prompt := func(sessionID string) (string, error) { return p.renderer.Render(n.WithSession(sessionID)) }
	return Plan{ID: p.newID(), Name: sessionName(n), Cwd: cwd, Prompt: prompt}, nil
}

func sessionName(n notice.Notice) string {
	title := n.Record.Title
	if n.RecordKind == protocol.KindList {
		title = n.Record.Name
	}
	return text.OneLine(fmt.Sprintf("blanc %s %d: %s", n.RecordKind, n.Record.ID, title), sessionNameLimit)
}
