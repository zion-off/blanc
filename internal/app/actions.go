package app

import "context"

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

type ActionProvider interface {
	Offers(assignee string) bool
	Actions(ctx context.Context, subject Subject) ([]Action, error)
	Run(ctx context.Context, subject Subject, action Action, input string) (string, error)
}

type noActions struct{}

func (noActions) Offers(string) bool { return false }

func (noActions) Actions(context.Context, Subject) ([]Action, error) { return nil, nil }

func (noActions) Run(context.Context, Subject, Action, string) (string, error) { return "", nil }
