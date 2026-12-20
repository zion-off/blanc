package plugins

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/zion-off/blanc/internal/app"
)

type actionsInput struct {
	ProtocolVersion int            `json:"protocol_version"`
	Subject         subjectPayload `json:"subject"`
}

type runInput struct {
	ProtocolVersion int            `json:"protocol_version"`
	Subject         subjectPayload `json:"subject"`
	Input           *string        `json:"input,omitempty"`
}

type offeredAction struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Input *struct {
		Prompt  string `json:"prompt"`
		Default string `json:"default"`
	} `json:"input"`
}

type Actions struct{ set *Set }

func NewActions(set *Set) *Actions { return &Actions{set: set} }

func (a *Actions) Offers(assignee string) bool { return a.set.owner(assignee) != nil }

func (a *Actions) Actions(ctx context.Context, subject app.Subject) ([]app.Action, error) {
	p := a.set.owner(subject.Assignee())
	if p == nil {
		return nil, nil
	}
	var actions []app.Action
	x := exchange{
		verb:     "actions",
		limit:    p.spec.MenuTimeout(),
		since:    time.Now(),
		input:    actionsInput{ProtocolVersion: ProtocolVersion, Subject: p.subject(subject)},
		progress: p.relay(ctx),
		decode: func(value []byte) ([]any, error) {
			var out struct {
				Actions []offeredAction `json:"actions"`
			}
			if err := decodeJSON(value, &out); err != nil {
				return nil, err
			}
			var dropped []string
			for _, o := range out.Actions {
				action, problem := p.action(o)
				if problem != "" {
					dropped = append(dropped, problem)
					continue
				}
				actions = append(actions, action)
			}
			return countAttrs("actions", len(actions), dropped), nil
		},
	}
	if err := p.menuDescribed(ctx, x); err != nil {
		return nil, p.named(err)
	}
	if err := p.call(ctx, x); err != nil {
		return nil, p.named(err)
	}
	return actions, nil
}

func (p *plugin) action(o offeredAction) (app.Action, string) {
	switch {
	case !isLine(o.ID):
		return app.Action{}, "id must be one line of text"
	case !isLine(o.Label):
		return app.Action{}, "label must be one line of text"
	case o.Input != nil && !isLine(o.Input.Prompt):
		return app.Action{}, "input prompt must be one line of text"
	}
	action := app.Action{Source: p.spec.Name, ID: o.ID, Label: o.Label}
	if o.Input != nil {
		action.Input = &app.ActionInput{Prompt: o.Input.Prompt, Default: o.Input.Default}
	}
	return action, ""
}

func isLine(s string) bool {
	return strings.TrimSpace(s) != "" && !strings.ContainsAny(s, "\r\n")
}

func (a *Actions) Run(ctx context.Context, subject app.Subject, req app.RunRequest) (string, error) {
	p := a.set.owner(subject.Assignee())
	switch {
	case p == nil && subject.Assignee() == "":
		return "", fmt.Errorf("%s has no assignee, so no plugin can run %q", subject, req.ID)
	case p == nil:
		return "", fmt.Errorf("no plugin owns the assignee %q", subject.Assignee())
	case req.Source != "" && p.spec.Name != req.Source:
		return "", fmt.Errorf("%s: does not own the assignee %q", req.Source, subject.Assignee())
	}
	if err := p.description(ctx).unsupported(); err != nil {
		return "", p.named(err)
	}
	in := runInput{ProtocolVersion: ProtocolVersion, Subject: p.subject(subject), Input: req.Input}
	var message string
	err := p.call(ctx, exchange{
		verb:     "run",
		action:   req.ID,
		limit:    p.spec.CallTimeout(),
		input:    in,
		progress: p.relay(ctx),
		decode: func(value []byte) ([]any, error) {
			var out struct {
				Message string `json:"message"`
			}
			if err := decodeJSON(value, &out); err != nil {
				return nil, err
			}
			message = strings.TrimSpace(out.Message)
			return nil, nil
		},
	})
	if err != nil {
		return "", p.named(err)
	}
	return message, nil
}
