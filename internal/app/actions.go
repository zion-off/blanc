package app

import "context"

// Action is an action a plugin offers on a subject. Source names the
// plugin that offered it. Input is set for an action that takes text.
type Action struct {
	Source string
	ID     string
	Label  string
	Input  *ActionInput
}

type ActionInput struct {
	Prompt  string
	Default string
}

// RunRequest asks to run an action on a subject. Source names the plugin
// that offered the action, or is empty for the plugin that owns the
// subject's assignee. Input is the text to send, or nil to send none.
type RunRequest struct {
	Source string
	ID     string
	Input  *string
}

// Request asks to run the action with input, which is sent only when the
// action takes text.
func (a Action) Request(input string) RunRequest {
	req := RunRequest{Source: a.Source, ID: a.ID}
	if a.Input != nil {
		req.Input = &input
	}
	return req
}

type ActionProvider interface {
	Offers(assignee string) bool
	Actions(ctx context.Context, subject Subject) ([]Action, error)
	Run(ctx context.Context, subject Subject, req RunRequest) (string, error)
}

type noActions struct{}

func (noActions) Offers(string) bool { return false }

func (noActions) Actions(context.Context, Subject) ([]Action, error) { return nil, nil }

func (noActions) Run(context.Context, Subject, RunRequest) (string, error) { return "", nil }
