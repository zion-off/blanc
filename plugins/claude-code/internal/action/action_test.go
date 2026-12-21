package action_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/zion-off/blanc/plugins/claude-code/internal/action"
	"github.com/zion-off/blanc/plugins/claude-code/internal/inbox"
	"github.com/zion-off/blanc/plugins/claude-code/internal/protocol"
	"github.com/zion-off/blanc/plugins/claude-code/internal/session"
	"github.com/zion-off/blanc/plugins/claude-code/internal/terminal"
)

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

type fakeMessenger struct {
	id, body string
	receipt  inbox.Receipt
	err      error
}

func (f *fakeMessenger) Send(_ context.Context, id, body string) (inbox.Receipt, error) {
	f.id, f.body = id, body
	return f.receipt, f.err
}

func subject(assignee string) protocol.Subject {
	return protocol.Subject{Kind: "item", Item: &protocol.Record{ID: 12, ListID: 3}, AssigneeID: assignee}
}

func TestSendMessage_WritesTheTypedTextToTheAssignedSession(t *testing.T) {
	messenger := &fakeMessenger{receipt: inbox.Receipt{Session: session.Session{ID: "abc", Name: "Fix the bug"}}}
	got, err := action.NewSendMessage(messenger).Execute(context.Background(), protocol.RunRequest{Subject: subject("abc"), Input: "  please rebase\n"})
	if err != nil || got != "Message written to Fix the bug" {
		t.Fatalf("message = %q, %v", got, err)
	}
	if messenger.id != "abc" || messenger.body != "please rebase" {
		t.Errorf("sent %q to %q", messenger.body, messenger.id)
	}
}

func TestSendMessage_RefusesWhenThereIsNothingToSendOrNobodyToSendItTo(t *testing.T) {
	send := action.NewSendMessage(&fakeMessenger{})
	tests := []struct {
		name  string
		req   protocol.RunRequest
		fails string
	}{
		{"empty text", protocol.RunRequest{Subject: subject("abc"), Input: " \n"}, "empty"},
		{"not assigned", protocol.RunRequest{Subject: subject(""), Input: "x"}, "not assigned"},
		{"not started", protocol.RunRequest{Subject: subject("new"), Input: "x"}, "not started"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := send.Execute(context.Background(), tt.req); err == nil || !strings.Contains(err.Error(), tt.fails) {
				t.Errorf("error = %v", err)
			}
		})
	}
}

func TestSendMessage_ADeliveryFailureIsReported(t *testing.T) {
	failure := errors.New("not running")
	_, err := action.NewSendMessage(&fakeMessenger{err: failure}).Execute(context.Background(), protocol.RunRequest{Subject: subject("abc"), Input: "x"})
	if !errors.Is(err, failure) {
		t.Errorf("error = %v", err)
	}
}

type fakeFinder struct {
	found session.Session
	err   error
}

func (f fakeFinder) Find(string) (session.Session, error) { return f.found, f.err }

type fakeTerminal struct {
	focused []string
	resumed []terminal.ResumeSpec
	err     error
}

func (f *fakeTerminal) Focus(_ context.Context, target session.Session) error {
	f.focused = append(f.focused, target.Tmux)
	return f.err
}

func (f *fakeTerminal) Resume(_ context.Context, spec terminal.ResumeSpec) error {
	f.resumed = append(f.resumed, spec)
	return f.err
}

type fakeDirs struct {
	dir string
	err error
}

func (f fakeDirs) ForSession(context.Context, string, protocol.Subject) (string, error) {
	return f.dir, f.err
}

func open(finder session.Finder, term *fakeTerminal, dirs action.Directories) action.OpenSession {
	return action.NewOpenSession(finder, term, term, dirs, quiet())
}

func TestOpenSession_SwitchesToTheWindowOfARunningSession(t *testing.T) {
	term := &fakeTerminal{}
	finder := fakeFinder{found: session.Session{ID: "abc", Tmux: "work:@1.%2"}}
	got, err := open(finder, term, fakeDirs{}).Execute(context.Background(), protocol.RunRequest{Subject: subject("abc")})
	if err != nil || got == "" || len(term.focused) != 1 || term.focused[0] != "work:@1.%2" {
		t.Errorf("message = %q, %v, focused = %v", got, err, term.focused)
	}
}

func TestOpenSession_ATerminalThatCannotSwitchReportsIt(t *testing.T) {
	finder := fakeFinder{found: session.Session{ID: "abc"}}
	term := &fakeTerminal{err: terminal.ErrUnsupported}
	if _, err := open(finder, term, fakeDirs{}).Execute(context.Background(), protocol.RunRequest{Subject: subject("abc")}); !errors.Is(err, terminal.ErrUnsupported) {
		t.Errorf("error = %v", err)
	}
}

func TestOpenSession_ALiveSessionWithoutAnInboxCanStillBeSwitchedTo(t *testing.T) {
	term := &fakeTerminal{}
	finder := fakeFinder{found: session.Session{ID: "abc", Tmux: "work:@1.%2"}, err: session.ErrNoInbox}
	if _, err := open(finder, term, fakeDirs{}).Execute(context.Background(), protocol.RunRequest{Subject: subject("abc")}); err != nil || len(term.focused) != 1 {
		t.Errorf("error = %v, focused = %v", err, term.focused)
	}
}

func TestActions_AreAvailableOnlyForARecordAssignedToARunningSession(t *testing.T) {
	actions := []interface{ Available(protocol.Subject) bool }{
		action.NewSendMessage(&fakeMessenger{}),
		open(fakeFinder{}, &fakeTerminal{}, fakeDirs{}),
	}
	for _, a := range actions {
		for assignee, want := range map[string]bool{"": false, "new": false, "abc": true} {
			if got := a.Available(subject(assignee)); got != want {
				t.Errorf("%T.Available(%q) = %v", a, assignee, got)
			}
		}
	}
}

func TestOpenSession_AnExitedSessionIsResumedWhereItRan(t *testing.T) {
	term := &fakeTerminal{}
	finder := fakeFinder{found: session.Session{ID: "abc", Cwd: "/w/app"}, err: session.ErrNotLive}
	if _, err := open(finder, term, fakeDirs{dir: "/other"}).Execute(context.Background(), protocol.RunRequest{Subject: subject("abc")}); err != nil {
		t.Fatal(err)
	}
	if want := (terminal.ResumeSpec{SessionID: "abc", Cwd: "/w/app"}); len(term.resumed) != 1 || term.resumed[0] != want {
		t.Errorf("resumed = %+v", term.resumed)
	}
}

func TestOpenSession_AForgottenSessionIsResumedInTheDirectoryTheResolverChooses(t *testing.T) {
	term := &fakeTerminal{}
	finder := fakeFinder{err: session.ErrNotFound}
	if _, err := open(finder, term, fakeDirs{dir: "/w/list"}).Execute(context.Background(), protocol.RunRequest{Subject: subject("abc")}); err != nil {
		t.Fatal(err)
	}
	if len(term.resumed) != 1 || term.resumed[0].Cwd != "/w/list" {
		t.Errorf("resumed = %+v", term.resumed)
	}
}

func TestOpenSession_WithoutADirectoryItDoesNotGuess(t *testing.T) {
	term := &fakeTerminal{}
	_, err := open(fakeFinder{err: session.ErrNotFound}, term, fakeDirs{err: errors.New("no working directory")}).Execute(context.Background(), protocol.RunRequest{Subject: subject("abc")})
	if err == nil || len(term.resumed) != 0 {
		t.Errorf("error = %v, resumed = %+v", err, term.resumed)
	}
}

func TestOpenSession_ARegistryFailureIsReported(t *testing.T) {
	failure := errors.New("io")
	if _, err := open(fakeFinder{err: failure}, &fakeTerminal{}, fakeDirs{}).Execute(context.Background(), protocol.RunRequest{Subject: subject("abc")}); !errors.Is(err, failure) {
		t.Errorf("error = %v", err)
	}
}
