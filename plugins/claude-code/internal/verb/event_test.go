package verb_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/zion-off/blanc/plugins/claude-code/internal/notice"
	"github.com/zion-off/blanc/plugins/claude-code/internal/verb"
)

type fakeDispatcher struct {
	got  []notice.Notice
	fail map[string]error
}

func (f *fakeDispatcher) Dispatch(_ context.Context, n notice.Notice) error {
	f.got = append(f.got, n)
	return f.fail[n.Target]
}

const handover = `{"event":"item.updated","author":"user",
 "item":{"id":12,"title":"T","assignee":"claude:def"},
 "before":{"item":{"id":12,"title":"T","assignee":"claude:abc"}},
 "changed":["assignee"],"assignee_id":"def","before_assignee_id":"abc"}`

func TestEvent_DispatchesEachNoticeOfTheEvent(t *testing.T) {
	dispatcher := &fakeDispatcher{}
	if err := verb.NewEvent(dispatcher, quiet()).Run(context.Background(), nil, strings.NewReader(handover), &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if len(dispatcher.got) != 2 || dispatcher.got[0].Kind != notice.Unassigned || dispatcher.got[1].Kind != notice.Assigned {
		t.Errorf("notices = %+v", dispatcher.got)
	}
}

func TestEvent_OneFailureDoesNotStopTheOtherNotices(t *testing.T) {
	boom := errors.New("boom")
	dispatcher := &fakeDispatcher{fail: map[string]error{"abc": boom}}
	err := verb.NewEvent(dispatcher, quiet()).Run(context.Background(), nil, strings.NewReader(handover), &bytes.Buffer{})
	if !errors.Is(err, boom) || len(dispatcher.got) != 2 {
		t.Errorf("error = %v, dispatched = %d", err, len(dispatcher.got))
	}
}

func TestEvent_InvalidInputIsAnError(t *testing.T) {
	if err := verb.NewEvent(&fakeDispatcher{}, quiet()).Run(context.Background(), nil, strings.NewReader("nope"), &bytes.Buffer{}); err == nil {
		t.Error("expected an error")
	}
}
