package dispatch_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/zion-off/blanc/plugins/claude-code/internal/blanc"
	"github.com/zion-off/blanc/plugins/claude-code/internal/dispatch"
	"github.com/zion-off/blanc/plugins/claude-code/internal/inbox"
	"github.com/zion-off/blanc/plugins/claude-code/internal/notice"
	"github.com/zion-off/blanc/plugins/claude-code/internal/protocol"
	"github.com/zion-off/blanc/plugins/claude-code/internal/terminal"
)

type startCall struct {
	id, name, cwd, prompt string
}

type fakeStarter struct {
	calls  []startCall
	result *terminal.Started
	err    error
}

func (f *fakeStarter) Start(_ context.Context, spec terminal.StartSpec) (terminal.Started, error) {
	call := startCall{id: spec.SessionID, name: spec.Name, cwd: spec.Cwd}
	if f.result == nil && f.err == nil {
		call.prompt, _ = spec.Prompt(spec.SessionID)
	}
	f.calls = append(f.calls, call)
	if f.result != nil {
		return *f.result, f.err
	}
	return terminal.Started{SessionID: spec.SessionID, PromptDelivered: true}, f.err
}

type fakeMessenger struct {
	ids, bodies []string
	err         error
}

func (f *fakeMessenger) Send(_ context.Context, id, body string) (inbox.Receipt, error) {
	f.ids, f.bodies = append(f.ids, id), append(f.bodies, body)
	return inbox.Receipt{}, f.err
}

type fakeAssigner struct {
	calls []string
	err   error
}

func (f *fakeAssigner) Assign(_ context.Context, ref blanc.Ref, assignee string) error {
	f.calls = append(f.calls, ref.String()+" -> "+assignee)
	return f.err
}

type fakeLists struct {
	lists []blanc.List
	err   error
}

func (f fakeLists) Lists(context.Context) ([]blanc.List, error) { return f.lists, f.err }

func identityExpand(s string) string { return s }

func newSpawner(starter terminal.Starter, assigner dispatch.Assigner, lists dispatch.ListSource, fixed string, recorder dispatch.Recorder) *dispatch.Spawner {
	return newSpawnerWith(starter, &fakeMessenger{}, assigner, lists, fixed, recorder)
}

func newSpawnerWith(starter terminal.Starter, messenger dispatch.Messenger, assigner dispatch.Assigner, lists dispatch.ListSource, fixed string, recorder dispatch.Recorder) *dispatch.Spawner {
	cwd := dispatch.NewWorkingDirectory(lists, fixed, identityExpand)
	planner := dispatch.NewPlanner(cwd, fakeRenderer{}, func() string { return "new-uuid" })
	return dispatch.NewSpawner(planner, dispatch.NewLauncher(starter, messenger), assigner, recorder, quiet())
}

func TestSpawn_StartsASessionInTheListsDirectoryThenAssignsIt(t *testing.T) {
	starter, assigner, recorder := &fakeStarter{}, &fakeAssigner{}, &fakeRecorder{}
	lists := fakeLists{lists: []blanc.List{{ID: 9}, {ID: 3, Meta: map[string]string{"claude.cwd": "/w/app"}}}}
	if err := newSpawner(starter, assigner, lists, "/default", recorder).Spawn(context.Background(), itemNotice(notice.Assigned, "new")); err != nil {
		t.Fatal(err)
	}
	want := startCall{id: "new-uuid", name: "blanc item 12: Write the report", cwd: "/w/app", prompt: "body for assigned as claude:new-uuid"}
	if len(starter.calls) != 1 || starter.calls[0] != want {
		t.Errorf("start = %+v", starter.calls)
	}
	if !reflect.DeepEqual(assigner.calls, []string{"item 12 -> claude:new-uuid"}) {
		t.Errorf("assign = %v", assigner.calls)
	}
	if len(recorder.states) != 0 {
		t.Errorf("recorded = %+v", recorder.states)
	}
}

func TestSpawn_ATerminalThatChoosesItsOwnIdGetsTheFirstMessageAfterwards(t *testing.T) {
	starter := &fakeStarter{result: &terminal.Started{SessionID: "chosen-by-claude"}}
	messenger, assigner := &fakeMessenger{}, &fakeAssigner{}
	if err := newSpawnerWith(starter, messenger, assigner, fakeLists{}, "/d", &fakeRecorder{}).Spawn(context.Background(), itemNotice(notice.Assigned, "new")); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(messenger.ids, []string{"chosen-by-claude"}) || messenger.bodies[0] != "body for assigned as claude:chosen-by-claude" {
		t.Errorf("first message = %v %v", messenger.ids, messenger.bodies)
	}
	if !reflect.DeepEqual(assigner.calls, []string{"item 12 -> claude:chosen-by-claude"}) {
		t.Errorf("assign = %v", assigner.calls)
	}
}

func TestSpawn_AFirstMessageThatCannotBeWrittenIsRecordedAndTheAssigneeLeftAlone(t *testing.T) {
	starter := &fakeStarter{result: &terminal.Started{SessionID: "x"}}
	messenger, assigner, recorder := &fakeMessenger{err: errors.New("no inbox")}, &fakeAssigner{}, &fakeRecorder{}
	err := newSpawnerWith(starter, messenger, assigner, fakeLists{}, "/d", recorder).Spawn(context.Background(), itemNotice(notice.Assigned, "new"))
	if err == nil || len(assigner.calls) != 0 || !strings.Contains(recorder.states[0].state, "first message could not be written") {
		t.Errorf("error = %v, assign = %v, recorded = %+v", err, assigner.calls, recorder.states)
	}
}

func TestSpawn_AListAssignmentReadsItsOwnDirectory(t *testing.T) {
	starter := &fakeStarter{}
	n := itemNotice(notice.Assigned, "new")
	n.RecordKind = protocol.KindList
	n.Record = protocol.Record{ID: 3, Name: "Work", Assignee: "claude:new", Meta: map[string]string{"claude.cwd": "/w/list"}}
	if err := newSpawner(starter, &fakeAssigner{}, fakeLists{err: errors.New("must not be asked")}, "", &fakeRecorder{}).Spawn(context.Background(), n); err != nil {
		t.Fatal(err)
	}
	if starter.calls[0].cwd != "/w/list" || starter.calls[0].name != "blanc list 3: Work" {
		t.Errorf("start = %+v", starter.calls[0])
	}
}

func TestSpawn_FallsBackToTheConfiguredDirectory(t *testing.T) {
	starter := &fakeStarter{}
	if err := newSpawner(starter, &fakeAssigner{}, fakeLists{}, "/default", &fakeRecorder{}).Spawn(context.Background(), itemNotice(notice.Assigned, "new")); err != nil {
		t.Fatal(err)
	}
	if starter.calls[0].cwd != "/default" {
		t.Errorf("cwd = %q", starter.calls[0].cwd)
	}
}

func TestSpawn_WithoutADirectoryItRecordsWhyAndStartsNothing(t *testing.T) {
	starter, assigner, recorder := &fakeStarter{}, &fakeAssigner{}, &fakeRecorder{}
	err := newSpawner(starter, assigner, fakeLists{}, "", recorder).Spawn(context.Background(), itemNotice(notice.Assigned, "new"))
	if err == nil || len(starter.calls) != 0 || len(assigner.calls) != 0 {
		t.Fatalf("error = %v, started = %d", err, len(starter.calls))
	}
	if got := recorder.states[0].state; !strings.HasPrefix(got, "failed: no working directory") {
		t.Errorf("state = %q", got)
	}
}

func TestSpawn_AFailedStartLeavesTheAssigneeAlone(t *testing.T) {
	assigner, recorder := &fakeAssigner{}, &fakeRecorder{}
	starter := &fakeStarter{err: errors.New("no terminal")}
	err := newSpawner(starter, assigner, fakeLists{}, "/d", recorder).Spawn(context.Background(), itemNotice(notice.Assigned, "new"))
	if !errors.Is(err, starter.err) || len(assigner.calls) != 0 || recorder.states[0].state != "failed: the session could not be started" {
		t.Errorf("error = %v, assign = %v, recorded = %+v", err, assigner.calls, recorder.states)
	}
}

func TestSpawn_AFailedAssignmentIsRecorded(t *testing.T) {
	recorder := &fakeRecorder{}
	assigner := &fakeAssigner{err: errors.New("blanc down")}
	err := newSpawner(&fakeStarter{}, assigner, fakeLists{}, "/d", recorder).Spawn(context.Background(), itemNotice(notice.Assigned, "new"))
	if !errors.Is(err, assigner.err) || !strings.Contains(recorder.states[0].state, "assignee could not be updated") {
		t.Errorf("error = %v, recorded = %+v", err, recorder.states)
	}
}

type fakeDelivery struct{ got []notice.Notice }

func (f *fakeDelivery) Deliver(_ context.Context, n notice.Notice) error {
	f.got = append(f.got, n)
	return nil
}

type fakeSpawning struct{ got []notice.Notice }

func (f *fakeSpawning) Spawn(_ context.Context, n notice.Notice) error {
	f.got = append(f.got, n)
	return nil
}

func TestRouter_SendsNewAssignmentsToTheSpawnerAndTheRestToDelivery(t *testing.T) {
	delivery, spawning := &fakeDelivery{}, &fakeSpawning{}
	router := dispatch.NewRouter(delivery, spawning, quiet())
	for _, n := range []notice.Notice{
		itemNotice(notice.Assigned, "new"),
		itemNotice(notice.Changed, "new"),
		itemNotice(notice.Unassigned, "new"),
		itemNotice(notice.Changed, "abc"),
	} {
		if err := router.Dispatch(context.Background(), n); err != nil {
			t.Fatal(err)
		}
	}
	if len(spawning.got) != 1 || len(delivery.got) != 1 || delivery.got[0].Target != "abc" {
		t.Errorf("spawned = %d, delivered = %+v", len(spawning.got), delivery.got)
	}
}
