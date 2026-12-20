package app_test

import (
	"context"
	"testing"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

type fakeActions struct{ ran string }

func (f *fakeActions) Offers(assignee string) bool { return assignee == "ci:build" }

func (f *fakeActions) Actions(context.Context, app.Subject) ([]app.Action, error) {
	return []app.Action{{Source: "ci", ID: "rerun", Label: "Run again"}}, nil
}

func (f *fakeActions) Run(_ context.Context, _ app.Subject, req app.RunRequest) (string, error) {
	f.ran = req.ID
	if req.Input != nil {
		f.ran += ":" + *req.Input
	}
	return "started", nil
}

func TestActions_WithoutAProviderThereAreNone(t *testing.T) {
	svc, _ := newObservedServices(t)
	actions, err := svc.Actions.Actions(context.Background(), app.ItemSubject(domain.Item{Assignee: "ci:build"}))
	if err != nil || len(actions) != 0 {
		t.Errorf("actions = %+v, %v", actions, err)
	}
}

func TestActions_WithoutAProviderNothingIsOffered(t *testing.T) {
	svc, _ := newObservedServices(t)
	if svc.Actions.Offers("ci:build") {
		t.Error("a missing provider offers actions")
	}
}

func TestActions_ComeFromTheConfiguredProvider(t *testing.T) {
	provider := &fakeActions{}
	svc, _ := newObservedServices(t, app.WithActionProvider(provider))
	subject := app.ItemSubject(domain.Item{Assignee: "ci:build"})
	actions, _ := svc.Actions.Actions(context.Background(), subject)
	if len(actions) != 1 || actions[0].ID != "rerun" {
		t.Fatalf("actions = %+v", actions)
	}
	message, err := svc.Actions.Run(context.Background(), subject, actions[0].Request("now"))
	if err != nil || message != "started" || provider.ran != "rerun" {
		t.Errorf("run = %q, %v; provider ran %q", message, err, provider.ran)
	}
}

func TestAction_ARequestSendsTheInputOnlyToAnActionThatTakesText(t *testing.T) {
	plain := app.Action{Source: "ci", ID: "rerun"}
	if req := plain.Request("now"); req != (app.RunRequest{Source: "ci", ID: "rerun"}) {
		t.Errorf("request = %+v, want no input", req)
	}
	asking := app.Action{Source: "ci", ID: "say", Input: &app.ActionInput{Prompt: "What"}}
	if req := asking.Request(""); req.Input == nil || *req.Input != "" || req.Source != "ci" || req.ID != "say" {
		t.Errorf("request = %+v, want the empty input sent", req)
	}
}
