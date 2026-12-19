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
	started := time.Now()
	p := a.set.owner(subject.Assignee())
	if p == nil {
		return nil, nil
	}
	if err := p.menuDescribed(ctx, "actions", started); err != nil {
		return nil, p.named(err)
	}
	var actions []app.Action
	err := p.call(ctx, exchange{
		verb:     "actions",
		limit:    p.spec.MenuTimeout(),
		since:    started,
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
	})
	if err != nil {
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

func (a *Actions) Run(ctx context.Context, subject app.Subject, action app.Action, input string) (string, error) {
	p := a.set.owner(subject.Assignee())
	if p == nil || p.spec.Name != action.Source {
		return "", fmt.Errorf("%s: does not own the assignee %q", action.Source, subject.Assignee())
	}
	if err := p.description(ctx).unsupported(); err != nil {
		return "", p.named(err)
	}
	in := runInput{ProtocolVersion: ProtocolVersion, Subject: p.subject(subject)}
	if action.Input != nil {
		in.Input = &input
	}
	var message string
	err := p.call(ctx, exchange{
		verb:     "run",
		action:   action.ID,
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
