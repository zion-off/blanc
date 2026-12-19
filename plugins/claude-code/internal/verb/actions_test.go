package verb_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/zion-off/blanc/plugins/claude-code/internal/protocol"
	"github.com/zion-off/blanc/plugins/claude-code/internal/verb"
)

type fakeAction struct {
	id      string
	hidden  bool
	message string
	err     error
	got     *protocol.RunRequest
}

func (f *fakeAction) Definition() protocol.Action {
	return protocol.Action{ID: f.id, Label: "Label " + f.id}
}

func (f *fakeAction) Available(protocol.Subject) bool { return !f.hidden }

func (f *fakeAction) Execute(_ context.Context, req protocol.RunRequest) (string, error) {
	f.got = &req
	return f.message, f.err
}

func TestActions_OffersEveryActionOnARecordAssignedToASession(t *testing.T) {
	var out bytes.Buffer
	in := strings.NewReader(`{"subject":{"kind":"item","assignee_id":"abc"}}`)
	if err := verb.NewActions([]verb.Action{&fakeAction{id: "send"}, &fakeAction{id: "open"}}, quiet()).Run(context.Background(), nil, in, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"id":"send"`, `"id":"open"`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %s: %s", want, out.String())
		}
	}
}

func TestActions_OmitsTheActionsThatAreNotAvailable(t *testing.T) {
	var out bytes.Buffer
	in := strings.NewReader(`{"subject":{"kind":"item","assignee_id":"abc"}}`)
	hidden := &fakeAction{id: "open", hidden: true}
	if err := verb.NewActions([]verb.Action{&fakeAction{id: "send"}, hidden}, quiet()).Run(context.Background(), nil, in, &out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), `"id":"open"`) || !strings.Contains(out.String(), `"id":"send"`) {
		t.Errorf("output = %s", out.String())
	}
}

func TestActions_WithNoAvailableActionAnEmptyListIsOffered(t *testing.T) {
	var out bytes.Buffer
	in := strings.NewReader(`{"subject":{"kind":"item"}}`)
	if err := verb.NewActions([]verb.Action{&fakeAction{id: "send", hidden: true}}, quiet()).Run(context.Background(), nil, in, &out); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out.String()) != `{"actions":[]}` {
		t.Errorf("output = %s", out.String())
	}
}

func TestRun_RunsTheNamedActionWithTheSubjectAndInput(t *testing.T) {
	send := &fakeAction{id: "send", message: "done"}
	var out bytes.Buffer
	in := strings.NewReader(`{"subject":{"kind":"item","assignee_id":"abc"},"input":"hello"}`)
	if err := verb.NewRun([]verb.Action{&fakeAction{id: "open"}, send}, quiet()).Run(context.Background(), []string{"send"}, in, &out); err != nil {
		t.Fatal(err)
	}
	if send.got == nil || send.got.Input != "hello" || send.got.Subject.AssigneeID != "abc" {
		t.Errorf("request = %+v", send.got)
	}
	if strings.TrimSpace(out.String()) != `{"message":"done"}` {
		t.Errorf("output = %s", out.String())
	}
}

func TestRun_AFailureOrAnUnknownActionIsAnError(t *testing.T) {
	boom := errors.New("boom")
	run := verb.NewRun([]verb.Action{&fakeAction{id: "send", err: boom}}, quiet())
	in := func() *strings.Reader { return strings.NewReader(`{"subject":{"kind":"item"}}`) }
	if err := run.Run(context.Background(), []string{"send"}, in(), &bytes.Buffer{}); !errors.Is(err, boom) {
		t.Errorf("failure = %v", err)
	}
	if err := run.Run(context.Background(), []string{"nope"}, in(), &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Errorf("unknown = %v", err)
	}
	if err := run.Run(context.Background(), nil, in(), &bytes.Buffer{}); err == nil {
		t.Error("a missing action id is an error")
	}
}
