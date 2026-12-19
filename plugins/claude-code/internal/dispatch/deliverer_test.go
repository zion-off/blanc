package dispatch_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"strings"
	"testing"

	"github.com/zion-off/blanc/plugins/claude-code/internal/blanc"
	"github.com/zion-off/blanc/plugins/claude-code/internal/dispatch"
	"github.com/zion-off/blanc/plugins/claude-code/internal/inbox"
	"github.com/zion-off/blanc/plugins/claude-code/internal/notice"
	"github.com/zion-off/blanc/plugins/claude-code/internal/protocol"
	"github.com/zion-off/blanc/plugins/claude-code/internal/session"
)

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

type fakeFinder struct {
	found session.Session
	err   error
}

func (f fakeFinder) Find(string) (session.Session, error) { return f.found, f.err }

type sent struct {
	path string
	msg  inbox.Message
}

type fakeSender struct {
	sent []sent
	err  error
}

func (f *fakeSender) Send(_ context.Context, path string, m inbox.Message) (int, error) {
	f.sent = append(f.sent, sent{path, m})
	return len(m.Body), f.err
}

type fakeRenderer struct{ err error }

func (f fakeRenderer) Render(n notice.Notice) (string, error) {
	return "body for " + string(n.Kind) + " as " + n.Identity, f.err
}

type recorded struct {
	ref     blanc.Ref
	current map[string]string
	state   string
}

type fakeRecorder struct{ states []recorded }

func (f *fakeRecorder) Record(_ context.Context, ref blanc.Ref, current map[string]string, state string) {
	f.states = append(f.states, recorded{ref, current, state})
}

func itemNotice(kind notice.Kind, target string) notice.Notice {
	return notice.Notice{
		Kind: kind, Target: target, Identity: "claude:" + target, Namespace: "claude:", RecordKind: protocol.KindItem,
		Record: protocol.Record{ID: 12, ListID: 3, Title: "Write the report", Assignee: "claude:" + target, Meta: map[string]string{"k": "v"}},
	}
}

func newDeliverer(finder session.Finder, sender inbox.Sender, renderer dispatch.Renderer, recorder dispatch.Recorder) *dispatch.Deliverer {
	courier := dispatch.NewCourier(finder, sender, func() string { return "msg-1" }, "blanc", quiet())
	return dispatch.NewDeliverer(courier, renderer, recorder, quiet())
}

func TestDeliver_WritesTheRenderedMessageToTheSessionSocket(t *testing.T) {
	sender, recorder := &fakeSender{}, &fakeRecorder{}
	live := session.Session{ID: "abc", PID: 7, SocketPath: "/s/7.sock", Status: "idle"}
	if err := newDeliverer(fakeFinder{found: live}, sender, fakeRenderer{}, recorder).Deliver(context.Background(), itemNotice(notice.Assigned, "abc")); err != nil {
		t.Fatal(err)
	}
	want := sent{"/s/7.sock", inbox.Message{ID: "msg-1", FromName: "blanc", Body: "body for assigned as claude:abc"}}
	if len(sender.sent) != 1 || sender.sent[0] != want {
		t.Errorf("sent = %+v", sender.sent)
	}
	if len(recorder.states) != 1 || recorder.states[0].state != "written" || recorder.states[0].ref != (blanc.Ref{Kind: protocol.KindItem, ID: 12}) {
		t.Errorf("recorded = %+v", recorder.states)
	}
}

func TestDeliver_ABusyOrWaitingSessionIsSaidToReadItLater(t *testing.T) {
	for _, status := range []string{"busy", "waiting"} {
		t.Run(status, func(t *testing.T) {
			recorder := &fakeRecorder{}
			live := session.Session{ID: "abc", SocketPath: "/s", Status: status}
			if err := newDeliverer(fakeFinder{found: live}, &fakeSender{}, fakeRenderer{}, recorder).Deliver(context.Background(), itemNotice(notice.Changed, "abc")); err != nil {
				t.Fatal(err)
			}
			if got := recorder.states[0].state; !strings.HasPrefix(got, "written, the session is "+status) {
				t.Errorf("state = %q", got)
			}
		})
	}
}

func TestDeliver_NamesTheReasonASessionCannotBeReached(t *testing.T) {
	tests := []struct {
		err  error
		want string
	}{
		{session.ErrNotFound, "failed: no such session"},
		{session.ErrNotLive, "failed: the session is not running"},
		{session.ErrNoInbox, "failed: the session has no inbox"},
		{errors.New("io"), "failed: the message could not be delivered"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			sender, recorder := &fakeSender{}, &fakeRecorder{}
			err := newDeliverer(fakeFinder{err: tt.err}, sender, fakeRenderer{}, recorder).Deliver(context.Background(), itemNotice(notice.Assigned, "abc"))
			if !errors.Is(err, tt.err) || len(sender.sent) != 0 {
				t.Errorf("error = %v, sent = %d", err, len(sender.sent))
			}
			if recorder.states[0].state != tt.want {
				t.Errorf("state = %q", recorder.states[0].state)
			}
		})
	}
}

func TestDeliver_AWriteFailureIsRecordedAndReturned(t *testing.T) {
	recorder := &fakeRecorder{}
	sender := &fakeSender{err: errors.New("broken pipe")}
	live := session.Session{ID: "abc", SocketPath: "/s"}
	err := newDeliverer(fakeFinder{found: live}, sender, fakeRenderer{}, recorder).Deliver(context.Background(), itemNotice(notice.Assigned, "abc"))
	if err == nil || recorder.states[0].state != "failed: the message could not be written to the session" {
		t.Errorf("error = %v, recorded = %+v", err, recorder.states)
	}
}

func TestDeliver_ARenderFailureIsRecordedAndNothingIsSent(t *testing.T) {
	recorder, sender := &fakeRecorder{}, &fakeSender{}
	err := newDeliverer(fakeFinder{}, sender, fakeRenderer{err: errors.New("template")}, recorder).Deliver(context.Background(), itemNotice(notice.Assigned, "abc"))
	if err == nil || len(sender.sent) != 0 || recorder.states[0].state != "failed: the message could not be built" {
		t.Errorf("error = %v, recorded = %+v", err, recorder.states)
	}
}

func TestDeliver_OnlyAssignedAndChangedNoticesTouchTheRecordsMetadata(t *testing.T) {
	for _, kind := range []notice.Kind{notice.Unassigned, notice.Deleted} {
		recorder := &fakeRecorder{}
		live := session.Session{ID: "abc", SocketPath: "/s"}
		if err := newDeliverer(fakeFinder{found: live}, &fakeSender{}, fakeRenderer{}, recorder).Deliver(context.Background(), itemNotice(kind, "abc")); err != nil {
			t.Fatal(err)
		}
		if len(recorder.states) != 0 {
			t.Errorf("%s recorded %+v", kind, recorder.states)
		}
	}
}

type metaWriter struct {
	calls []string
	err   error
}

func (m *metaWriter) SetMeta(_ context.Context, ref blanc.Ref, key, value string) error {
	m.calls = append(m.calls, ref.String()+" "+key+"="+value)
	return m.err
}

func TestDeliveryRecorder_WritesOnlyWhenTheStateChanges(t *testing.T) {
	meta := &metaWriter{}
	recorder := dispatch.NewDeliveryRecorder(meta, quiet())
	ref := blanc.Ref{Kind: protocol.KindItem, ID: 12}
	recorder.Record(context.Background(), ref, map[string]string{"claude.delivery": "written"}, "written")
	recorder.Record(context.Background(), ref, map[string]string{"claude.delivery": "written"}, "failed:\nno")
	if want := []string{"item 12 claude.delivery=failed: no"}; !reflect.DeepEqual(meta.calls, want) {
		t.Errorf("calls = %v", meta.calls)
	}
}

func TestDeliveryRecorder_AWriteFailureIsNotFatal(t *testing.T) {
	meta := &metaWriter{err: errors.New("blanc down")}
	dispatch.NewDeliveryRecorder(meta, quiet()).Record(context.Background(), blanc.Ref{Kind: protocol.KindList, ID: 1}, nil, "written")
	if len(meta.calls) != 1 {
		t.Errorf("calls = %v", meta.calls)
	}
}

func TestCourier_SendsAnyTextToASessionAndReturnsAReceipt(t *testing.T) {
	sender := &fakeSender{}
	live := session.Session{ID: "abc", PID: 7, SocketPath: "/s/7.sock"}
	courier := dispatch.NewCourier(fakeFinder{found: live}, sender, func() string { return "msg-9" }, "blanc", quiet())
	receipt, err := courier.Send(context.Background(), "abc", "hello")
	if err != nil {
		t.Fatal(err)
	}
	if receipt.MsgID != "msg-9" || receipt.Session.ID != "abc" || receipt.Bytes != len("hello") {
		t.Errorf("receipt = %+v", receipt)
	}
	if sender.sent[0].path != "/s/7.sock" || sender.sent[0].msg.Body != "hello" {
		t.Errorf("sent = %+v", sender.sent)
	}
}

func TestCourier_AWriteFailureCanBeToldApartFromAMissingSession(t *testing.T) {
	live := session.Session{ID: "abc", SocketPath: "/s"}
	courier := dispatch.NewCourier(fakeFinder{found: live}, &fakeSender{err: errors.New("pipe")}, func() string { return "m" }, "blanc", quiet())
	if _, err := courier.Send(context.Background(), "abc", "x"); !errors.Is(err, dispatch.ErrWrite) {
		t.Errorf("error = %v", err)
	}
	missing := dispatch.NewCourier(fakeFinder{err: session.ErrNotFound}, &fakeSender{}, func() string { return "m" }, "blanc", quiet())
	if _, err := missing.Send(context.Background(), "abc", "x"); !errors.Is(err, session.ErrNotFound) || errors.Is(err, dispatch.ErrWrite) {
		t.Errorf("error = %v", err)
	}
}
