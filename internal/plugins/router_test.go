package plugins

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

type received struct {
	plugin  string
	payload map[string]any
	raw     string
}

type eventRecorder struct {
	mu       sync.Mutex
	events   []received
	describe map[string]string
	handle   func(ctx context.Context, plugin string, payload map[string]any)
}

func (r *eventRecorder) executor() *fakeExecutor {
	return &fakeExecutor{reply: func(ctx context.Context, path string, args []string, stdin []byte) (fakeReply, error) {
		name := strings.TrimPrefix(filepath.Base(path), "blanc-plugin-")
		switch args[0] {
		case "describe":
			return fakeReply{stdout: r.describe[name]}, nil
		case "event":
			var p map[string]any
			json.Unmarshal(stdin, &p)
			if r.handle != nil {
				r.handle(ctx, name, p)
			}
			r.mu.Lock()
			r.events = append(r.events, received{name, p, string(stdin)})
			r.mu.Unlock()
		}
		return fakeReply{}, nil
	}}
}

func (r *eventRecorder) got() []received {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]received(nil), r.events...)
}

func (r *eventRecorder) plugins() string {
	var names []string
	for _, e := range r.got() {
		names = append(names, e.plugin)
	}
	return strings.Join(names, ",")
}

func (r *eventRecorder) router(t *testing.T, opts []RouterOption, specs ...Spec) (*Router, *logBuffer) {
	t.Helper()
	set, logs := testSet(r.executor(), specs...)
	return NewRouter(set, opts...), logs
}

func by(raw string) domain.Author {
	a, err := domain.ParseAuthor(raw)
	if err != nil {
		panic(err)
	}
	return a
}

func reassigned(author, from, to string) domain.Event {
	before := domain.Item{ID: 12, ListID: 1, Title: "Write the report", Status: "todo", Assignee: from, Rank: "a0"}
	after := before
	after.Assignee = to
	return domain.Event{Name: domain.EventItemUpdated, At: time.Now(), Author: by(author), Item: &after, PreviousItem: &before}
}

func TestRouter_SendsToTheOwnersBeforeAndAfterWithTheirIDs(t *testing.T) {
	rec := &eventRecorder{}
	r, _ := rec.router(t, nil, Spec{Name: "claude"}, Spec{Name: "ci"}, Spec{Name: "idle"})
	r.Publish(context.Background(), reassigned("user", "ci:build", "claude:abc"))
	r.Close()
	got := rec.got()
	if len(got) != 2 {
		t.Fatalf("delivered to %q, want claude and ci", rec.plugins())
	}
	for _, e := range got {
		p := e.payload
		want := map[string][2]string{"claude": {"abc", ""}, "ci": {"", "build"}}[e.plugin]
		if p["assignee_id"] != want[0] || p["before_assignee_id"] != want[1] {
			t.Errorf("%s: ids %v/%v, want %v", e.plugin, p["assignee_id"], p["before_assignee_id"], want)
		}
		before := p["before"].(map[string]any)["item"].(map[string]any)
		changed := p["changed"].([]any)
		if p["event"] != "item.updated" || p["author"] != "user" || p["protocol_version"] != 1.0 ||
			p["item"].(map[string]any)["assignee"] != "claude:abc" || before["assignee"] != "ci:build" ||
			len(changed) != 1 || changed[0] != "assignee" {
			t.Errorf("%s: payload %s", e.plugin, e.raw)
		}
	}
}

func TestRouter_CreatedEventHasNoBeforeOrChanged(t *testing.T) {
	rec := &eventRecorder{}
	r, _ := rec.router(t, nil, Spec{Name: "claude"})
	r.Publish(context.Background(), domain.Event{Name: domain.EventItemCreated, Author: by("user"), Item: &domain.Item{ID: 1, Assignee: "claude:abc"}})
	r.Close()
	got := rec.got()
	if len(got) != 1 || strings.Contains(got[0].raw, `"before"`) || strings.Contains(got[0].raw, `"changed"`) || got[0].payload["assignee_id"] != "abc" {
		t.Errorf("delivered %+v", got)
	}
}

func TestRouter_ChangedListsEveryDifferingField(t *testing.T) {
	before := domain.Item{ID: 1, ListID: 1, Title: "a", Notes: "n", Status: "todo", Rank: "a0", Assignee: "claude:abc"}
	after := domain.Item{ID: 1, ListID: 2, Title: "b", Notes: "m", Status: "done", Rank: "b0", Assignee: "claude:abc", Authorship: domain.Authorship{Meta: domain.Meta{"k": "v"}, CreatedBy: domain.UserAuthor}}
	if got := strings.Join(itemChanges(before, after), ","); got != "title,notes,status,list_id,rank,created_by,meta" {
		t.Errorf("item changes = %s", got)
	}
	if got := itemChanges(before, before); got == nil || len(got) != 0 {
		t.Errorf("unchanged item = %#v, want an empty list", got)
	}
	l := domain.List{Name: "Work", Assignee: "x"}
	m := domain.List{Name: "Home", Assignee: "y", Archived: true, Authorship: domain.Authorship{Meta: domain.Meta{"k": "v"}}}
	if got := strings.Join(listChanges(l, m), ","); got != "assignee,name,archived,meta" {
		t.Errorf("list changes = %s", got)
	}

	rec := &eventRecorder{}
	r, _ := rec.router(t, nil, Spec{Name: "claude"})
	r.Publish(context.Background(), domain.Event{Name: domain.EventItemUpdated, Author: by("user"), Item: &before, PreviousItem: &before})
	r.Close()
	if got := rec.got(); len(got) != 1 || !strings.Contains(got[0].raw, `"changed":[]`) {
		t.Errorf("delivered %+v", got)
	}
}

func TestRouter_SubscriberReceivesEventsForRecordsItDoesNotOwn(t *testing.T) {
	rec := &eventRecorder{describe: map[string]string{"notes": `{"subscribe":["list.updated","status.created"]}`}}
	r, _ := rec.router(t, nil, Spec{Name: "notes"}, Spec{Name: "quiet"})
	before := domain.List{ID: 3, Name: "Work", Assignee: "sam"}
	after := before
	after.Name = "Home"
	r.Publish(context.Background(), domain.Event{Name: domain.EventListUpdated, Author: by("user"), List: &after, PreviousList: &before})
	r.Publish(context.Background(), domain.Event{Name: domain.EventItemCreated, Author: by("user"), Item: &domain.Item{ID: 1}})
	r.Publish(context.Background(), domain.Event{Name: domain.EventStatusCreated, Author: by("user"), Status: &domain.Status{Key: "review"}})
	r.Close()
	got := rec.got()
	if rec.plugins() != "notes,notes" {
		t.Fatalf("delivered to %q", rec.plugins())
	}
	if p := got[0].payload; p["event"] != "list.updated" || p["assignee_id"] != "" || p["before_assignee_id"] != "" || p["changed"].([]any)[0] != "name" {
		t.Errorf("list payload %s", got[0].raw)
	}
	if p := got[1].payload; p["event"] != "status.created" || p["status"].(map[string]any)["key"] != "review" {
		t.Errorf("status payload %s", got[1].raw)
	}
}

func TestRouter_StatusEventsGoOnlyToSubscribers(t *testing.T) {
	rec := &eventRecorder{}
	r, _ := rec.router(t, nil, Spec{Name: "claude"})
	r.Publish(context.Background(), domain.Event{Name: domain.EventStatusDeleted, Author: by("claude:abc"), Status: &domain.Status{Key: "review"}})
	r.Close()
	if len(rec.got()) != 0 {
		t.Errorf("delivered to %q", rec.plugins())
	}
}

func TestRouter_DoesNotEchoAPluginsOwnChanges(t *testing.T) {
	rec := &eventRecorder{describe: map[string]string{"watcher": `{"subscribe":["item.updated"]}`}}
	r, _ := rec.router(t, nil, Spec{Name: "claude"}, Spec{Name: "ci"}, Spec{Name: "watcher"})
	r.Publish(context.Background(), reassigned("plugin:claude", "ci:build", "claude:abc"))
	r.Publish(context.Background(), reassigned("claude:abc", "", "claude:abc"))
	r.Publish(context.Background(), reassigned("claude:def", "", "claude:abc"))
	r.Publish(context.Background(), reassigned("plugin:watcher", "", "sam"))
	r.Close()
	var lines []string
	for _, e := range rec.got() {
		lines = append(lines, e.plugin+" "+e.payload["author"].(string))
	}
	want := "ci plugin:claude|watcher plugin:claude|watcher claude:abc|claude claude:def|watcher claude:def"
	if got := strings.Join(lines, "|"); !sameSet(got, want) {
		t.Errorf("delivered %q, want %q", got, want)
	}
}

func TestRouter_SendsRetentionSweepsToTheOwnerOfTheList(t *testing.T) {
	rec := &eventRecorder{}
	r, _ := rec.router(t, nil, Spec{Name: "claude"})
	list := domain.List{ID: 3, Name: "Old", Assignee: "claude:abc", Archived: true}
	r.Publish(context.Background(), domain.Event{Name: domain.EventListDeleted, At: time.Now(), Author: domain.RetentionAuthor, List: &list})
	r.Close()
	got := rec.got()
	if len(got) != 1 || got[0].plugin != "claude" || got[0].payload["author"] != domain.RetentionAuthor.String() {
		t.Fatalf("delivered %+v, want the sweep's list.deleted sent to claude", got)
	}
}

func sameSet(a, b string) bool {
	count := map[string]int{}
	for _, s := range strings.Split(a, "|") {
		count[s]++
	}
	for _, s := range strings.Split(b, "|") {
		count[s]--
	}
	for _, n := range count {
		if n != 0 {
			return false
		}
	}
	return true
}

func TestRouter_PublishDoesNotWaitForDescribe(t *testing.T) {
	release := make(chan struct{})
	exec := replying(map[string]verbReplies{"blanc-plugin-claude": {"describe": func(context.Context, []byte) (fakeReply, error) {
		<-release
		return fakeReply{}, nil
	}}})
	set, _ := testSet(exec, Spec{Name: "claude"})
	r := NewRouter(set)
	done := make(chan struct{})
	go func() {
		for i := range 10 {
			r.Publish(context.Background(), domain.Event{Name: domain.EventItemCreated, Author: by("user"), Item: &domain.Item{ID: int64(i), Assignee: "claude:abc"}})
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Publish blocked while the plugin was being described")
	}
	close(release)
	r.Close()
	if got := len(exec.verbs("/p/blanc-plugin-claude")); got != 11 {
		t.Errorf("%d calls, want describe and 10 events", got)
	}
}

func TestRouter_DeliversOneAtATimeInOrderPerPlugin(t *testing.T) {
	var running, peak atomic.Int64
	rec := &eventRecorder{handle: func(context.Context, string, map[string]any) {
		now := running.Add(1)
		for old := peak.Load(); now > old && !peak.CompareAndSwap(old, now); old = peak.Load() {
		}
		time.Sleep(time.Millisecond)
		running.Add(-1)
	}}
	r, _ := rec.router(t, nil, Spec{Name: "claude"})
	for i := range 40 {
		r.Publish(context.Background(), domain.Event{Name: domain.EventItemCreated, Author: by("user"), Item: &domain.Item{ID: int64(i), Assignee: "claude:abc"}})
	}
	r.Close()
	got := rec.got()
	if len(got) != 40 {
		t.Fatalf("delivered %d events, want 40", len(got))
	}
	for i, e := range got {
		if id := e.payload["item"].(map[string]any)["id"]; id != float64(i) {
			t.Fatalf("event %d carried item %v; events must arrive in order", i, id)
		}
	}
	if peak.Load() != 1 {
		t.Errorf("%d events ran at once for one plugin, want 1", peak.Load())
	}
}

func TestRouter_PluginsDoNotWaitForEachOther(t *testing.T) {
	hold := make(chan struct{})
	rec := &eventRecorder{handle: func(_ context.Context, plugin string, _ map[string]any) {
		if plugin == "slow" {
			<-hold
		}
	}}
	r, _ := rec.router(t, nil, Spec{Name: "slow"}, Spec{Name: "fast"})
	r.Publish(context.Background(), reassigned("user", "slow:a", "fast:b"))
	deadline := time.Now().Add(5 * time.Second)
	for rec.plugins() != "fast" {
		if time.Now().After(deadline) {
			t.Fatal("a slow plugin held up the events of another")
		}
		time.Sleep(time.Millisecond)
	}
	close(hold)
	r.Close()
}

func TestRouter_CloseWaitsForRunningAndQueuedDeliveries(t *testing.T) {
	rec := &eventRecorder{handle: func(context.Context, string, map[string]any) { time.Sleep(20 * time.Millisecond) }}
	r, _ := rec.router(t, nil, Spec{Name: "claude"})
	for i := range 5 {
		r.Publish(context.Background(), domain.Event{Name: domain.EventItemCreated, Author: by("user"), Item: &domain.Item{ID: int64(i), Assignee: "claude:abc"}})
	}
	r.Close()
	if got := len(rec.got()); got != 5 {
		t.Errorf("Close returned after %d of 5 deliveries", got)
	}
}

func TestRouter_EventPublishedAfterCloseIsSkippedAndLogged(t *testing.T) {
	rec := &eventRecorder{}
	r, logs := rec.router(t, nil, Spec{Name: "claude"})
	r.Close()
	r.Publish(context.Background(), domain.Event{Name: domain.EventItemCreated, Author: by("user"), Item: &domain.Item{Assignee: "claude:abc"}})
	r.Close()
	if len(rec.got()) != 0 || len(logs.lines("plugin events skipped: event published after shutdown")) != 1 {
		t.Errorf("delivered %q; log:\n%s", rec.plugins(), logs)
	}
}

func TestRouter_InterruptSkipsQueuedDeliveriesAndLetsTheRunningOneFinish(t *testing.T) {
	started := make(chan struct{})
	hold := make(chan struct{})
	var finished atomic.Int64
	rec := &eventRecorder{handle: func(ctx context.Context, _ string, _ map[string]any) {
		close(started)
		<-hold
		if ctx.Err() == nil {
			finished.Add(1)
		}
	}}
	interrupt := make(chan struct{})
	r, logs := rec.router(t, []RouterOption{WithInterrupt(interrupt)}, Spec{Name: "claude"})
	for i := range 4 {
		r.Publish(context.Background(), domain.Event{Name: domain.EventItemCreated, Author: by("user"), Item: &domain.Item{ID: int64(i), Assignee: "claude:abc"}})
	}
	<-started
	close(interrupt)
	close(hold)
	r.Close()
	if got := len(rec.got()); got != 1 || finished.Load() != 1 {
		t.Errorf("delivered %d events (%d with a live context), want only the running one", got, finished.Load())
	}
	if lines := logs.lines("plugin event skipped: interrupted before it started"); len(lines) != 3 || !strings.Contains(lines[0], "plugin=claude event=item.created") {
		t.Errorf("skips logged: %q", lines)
	}
}

func TestRouter_SurvivesTheCancelledContextOfTheCommand(t *testing.T) {
	var deadline time.Duration
	rec := &eventRecorder{handle: func(ctx context.Context, _ string, _ map[string]any) {
		d, _ := ctx.Deadline()
		deadline = time.Until(d)
	}}
	r, _ := rec.router(t, nil, Spec{Name: "claude", Timeout: 3 * time.Second})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r.Publish(ctx, domain.Event{Name: domain.EventItemCreated, Author: by("user"), Item: &domain.Item{Assignee: "claude:abc"}})
	r.Close()
	if len(rec.got()) != 1 {
		t.Fatal("event dropped after the command's context ended")
	}
	if deadline <= 2*time.Second || deadline > 3*time.Second {
		t.Errorf("event deadline = %v, want the plugin timeout", deadline)
	}
}

func TestRouter_SkipsPluginsOfAnotherProtocolVersion(t *testing.T) {
	rec := &eventRecorder{describe: map[string]string{"claude": `{"protocol_version":2,"subscribe":["item.created"]}`}}
	r, _ := rec.router(t, nil, Spec{Name: "claude"})
	for range 2 {
		r.Publish(context.Background(), domain.Event{Name: domain.EventItemCreated, Author: by("user"), Item: &domain.Item{Assignee: "claude:abc"}})
	}
	r.Close()
	if len(rec.got()) != 0 {
		t.Errorf("delivered %d events", len(rec.got()))
	}
}

func TestRouter_InterruptLogsOnlyTheSkippedEventsThePluginWants(t *testing.T) {
	describing := make(chan struct{})
	hold := make(chan struct{})
	exec := replying(map[string]verbReplies{"blanc-plugin-claude": {"describe": func(context.Context, []byte) (fakeReply, error) {
		close(describing)
		<-hold
		return fakeReply{}, nil
	}}})
	set, logs := testSet(exec, Spec{Name: "claude"})
	interrupt := make(chan struct{})
	r := NewRouter(set, WithInterrupt(interrupt))
	r.Publish(context.Background(), domain.Event{Name: domain.EventItemCreated, Author: by("user"), Item: &domain.Item{ID: 1, Assignee: "claude:abc"}})
	<-describing
	r.Publish(context.Background(), domain.Event{Name: domain.EventItemCreated, Author: by("user"), Item: &domain.Item{ID: 2, Assignee: "sam"}})
	r.Publish(context.Background(), domain.Event{Name: domain.EventItemCreated, Author: by("user"), Item: &domain.Item{ID: 3, Assignee: "claude:abc"}})
	close(interrupt)
	close(hold)
	r.Close()
	if lines := logs.lines("plugin event skipped: interrupted before it started"); len(lines) != 2 {
		t.Errorf("skips logged: %q, want items 1 and 3; an event the plugin does not want is not a skipped delivery", lines)
	}
}

func TestRouter_AnAgentThatHandsItsItemAwayIsTold(t *testing.T) {
	rec := &eventRecorder{}
	r, _ := rec.router(t, nil, Spec{Name: "claude"})
	r.Publish(context.Background(), reassigned("claude:abc", "claude:abc", "claude:def"))
	r.Publish(context.Background(), reassigned("claude:def", "claude:def", "sam"))
	r.Close()
	got := rec.got()
	if len(got) != 2 {
		t.Fatalf("delivered %d events, want both hand-offs", len(got))
	}
	for i, want := range [][2]string{{"def", "abc"}, {"", "def"}} {
		if p := got[i].payload; p["assignee_id"] != want[0] || p["before_assignee_id"] != want[1] {
			t.Errorf("hand-off %d: ids %v/%v, want %v", i, p["assignee_id"], p["before_assignee_id"], want)
		}
	}
}

func TestRouter_InterruptDuringDescribeSkipsTheEvent(t *testing.T) {
	describing := make(chan struct{})
	hold := make(chan struct{})
	exec := replying(map[string]verbReplies{"blanc-plugin-claude": {"describe": func(context.Context, []byte) (fakeReply, error) {
		close(describing)
		<-hold
		return fakeReply{}, nil
	}}})
	set, logs := testSet(exec, Spec{Name: "claude"})
	interrupt := make(chan struct{})
	r := NewRouter(set, WithInterrupt(interrupt))
	r.Publish(context.Background(), domain.Event{Name: domain.EventItemCreated, Author: by("user"), Item: &domain.Item{ID: 1, Assignee: "claude:abc"}})
	<-describing
	close(interrupt)
	close(hold)
	r.Close()
	set.Close()
	if verbs := exec.verbs("/p/blanc-plugin-claude"); strings.Join(verbs, ",") != "describe" {
		t.Errorf("calls = %q; an event must not start once blanc is interrupted", verbs)
	}
	if lines := logs.lines("plugin event skipped: interrupted before it started"); len(lines) != 1 || !strings.Contains(lines[0], "plugin=claude event=item.created") {
		t.Errorf("skips logged: %q", lines)
	}
}

func TestRouter_AnUpgradedPluginIsDescribedAgainBeforeRouting(t *testing.T) {
	dir := t.TempDir()
	program := filepath.Join(dir, "blanc-plugin-notes")
	if err := os.WriteFile(program, []byte("v1"), 0o755); err != nil {
		t.Fatal(err)
	}
	rec := &eventRecorder{}
	exec := rec.executor()
	describe := exec.reply
	exec.reply = func(ctx context.Context, path string, args []string, stdin []byte) (fakeReply, error) {
		if args[0] == "describe" {
			if content, _ := os.ReadFile(path); string(content) == "v2 subscribes" {
				return fakeReply{stdout: `{"subscribe":["item.created"]}`}, nil
			}
			return fakeReply{}, nil
		}
		return describe(ctx, path, args, stdin)
	}
	log, _ := newLog()
	set := newSet([]Spec{{Name: "notes"}}, Settings{}, log, exec, foundAt(dir))
	r := NewRouter(set)
	r.Publish(context.Background(), domain.Event{Name: domain.EventItemCreated, Author: by("user"), Item: &domain.Item{ID: 1, Assignee: "sam"}})
	deadline := time.Now().Add(5 * time.Second)
	for _, ok := set.plugins[0].known(); !ok; _, ok = set.plugins[0].known() {
		if time.Now().After(deadline) {
			t.Fatal("the plugin was never described")
		}
		time.Sleep(time.Millisecond)
	}
	if err := os.WriteFile(program, []byte("v2 subscribes"), 0o755); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(program, later, later); err != nil {
		t.Fatal(err)
	}
	r.Publish(context.Background(), domain.Event{Name: domain.EventItemCreated, Author: by("user"), Item: &domain.Item{ID: 2, Assignee: "sam"}})
	r.Close()
	set.Close()
	got := rec.got()
	if len(got) != 1 || got[0].payload["item"].(map[string]any)["id"] != 2.0 {
		t.Errorf("delivered %+v; the upgraded plugin subscribes to item.created", got)
	}
	if verbs := exec.verbs(program); strings.Join(verbs, ",") != "describe,describe,event" {
		t.Errorf("calls = %q", verbs)
	}
}

func statusChange(author, assignee string) []domain.Event {
	before := domain.Item{ID: 12, ListID: 1, Title: "Write the report", Status: "todo", Assignee: assignee, Rank: "a0"}
	after := before
	after.Status = "done"
	updated := domain.Event{Name: domain.EventItemUpdated, At: time.Now(), Author: by(author), Item: &after, PreviousItem: &before, PreviousStatus: "todo"}
	changed := updated
	changed.Name = domain.EventItemStatusChanged
	return []domain.Event{updated, changed}
}

func TestRouter_APluginIsStartedOncePerChange(t *testing.T) {
	rec := &eventRecorder{describe: map[string]string{
		"status":  `{"subscribe":["item.status_changed"]}`,
		"updates": `{"subscribe":["item.updated","item.status_changed"]}`,
	}}
	r, _ := rec.router(t, nil, Spec{Name: "claude"}, Spec{Name: "status"}, Spec{Name: "updates"}, Spec{Name: "quiet"})
	r.Publish(context.Background(), statusChange("user", "claude:abc")...)
	r.Close()
	var lines []string
	for _, e := range rec.got() {
		lines = append(lines, e.plugin+" "+e.payload["event"].(string))
	}
	want := "claude item.updated|status item.status_changed|updates item.updated"
	if got := strings.Join(lines, "|"); !sameSet(got, want) {
		t.Errorf("delivered %q, want %q", got, want)
	}
}

func TestRouter_AChangeAPluginMadeItselfIsNotSentToIt(t *testing.T) {
	rec := &eventRecorder{describe: map[string]string{"claude": `{"subscribe":["item.status_changed"]}`}}
	r, _ := rec.router(t, nil, Spec{Name: "claude"})
	r.Publish(context.Background(), statusChange("plugin:claude", "claude:abc")...)
	r.Close()
	if len(rec.got()) != 0 {
		t.Errorf("delivered to %q", rec.plugins())
	}
}
