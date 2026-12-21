package hooks_test

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/zion-off/blanc/internal/testsupport"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/hooks"
)

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

type call struct {
	command string
	stdin   []byte
	env     []string
}

type recorder struct {
	mu    sync.Mutex
	calls []call
	err   error
}

func (r *recorder) Execute(_ context.Context, command string, stdin []byte, env []string) (hooks.Result, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, call{command, stdin, env})
	return hooks.Result{}, r.err
}

func author(raw string) domain.Author {
	a, err := domain.ParseAuthor(raw)
	if err != nil {
		panic(err)
	}
	return a
}

func doneItem() domain.Event {
	return domain.Event{
		Name:   domain.EventItemStatusChanged,
		At:     time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		Author: author("ci-bot"),
		Item: &domain.Item{
			ID: 7, ListID: 3, Title: "Ship it", Status: domain.StatusDone,
			Authorship: domain.Authorship{CreatedBy: author("alex"), UpdatedBy: author("ci-bot"), Meta: domain.Meta{"ticket": "ENG-1"}},
		},
		PreviousStatus: domain.StatusTodo,
	}
}

func TestSpec_Validate(t *testing.T) {
	good := []hooks.Spec{
		{Event: "item.status_changed", Run: "true"},
		{Event: "item.*", Run: "true"},
		{Event: "*", Run: "true", Timeout: time.Second},
	}
	for _, s := range good {
		if err := s.Validate(); err != nil {
			t.Errorf("%+v: %v", s, err)
		}
	}
	bad := []hooks.Spec{
		{Event: "item.status_changed"},
		{Event: "item.exploded", Run: "true"},
		{Event: "[", Run: "true"},
		{Event: "", Run: "true"},
		{Event: "item.created", Run: "true", Timeout: -time.Second},
	}
	for _, s := range bad {
		if err := s.Validate(); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("%+v: got %v, want ErrInvalid", s, err)
		}
	}
}

func TestSpec_Matches(t *testing.T) {
	cases := []struct {
		name string
		spec hooks.Spec
		want bool
	}{
		{"exact", hooks.Spec{Event: "item.status_changed"}, true},
		{"glob", hooks.Spec{Event: "item.*"}, true},
		{"other event", hooks.Spec{Event: "list.*"}, false},
		{"status filter match", hooks.Spec{Event: "item.*", Status: "done"}, true},
		{"status filter mismatch", hooks.Spec{Event: "item.*", Status: "todo"}, false},
	}
	for _, tc := range cases {
		if got := tc.spec.Matches(doneItem()); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
	listEvent := domain.Event{Name: domain.EventListCreated, List: &domain.List{ID: 1}}
	if (hooks.Spec{Event: "list.*", Status: "done"}).Matches(listEvent) {
		t.Error("a status filter must not match events without a status")
	}
}

func TestRunner_ListPayloadCarriesTheArchivedFlag(t *testing.T) {
	rec := &recorder{}
	runner := hooks.NewRunner([]hooks.Spec{{Event: "list.archived", Run: "note"}}, rec, discard)

	runner.Publish(context.Background(), domain.Event{
		Name: domain.EventListArchived, At: time.Now(), List: &domain.List{ID: 5, Name: "Work", Archived: true},
	})
	runner.Close()

	if len(rec.calls) != 1 {
		t.Fatalf("ran %d hooks, want 1", len(rec.calls))
	}
	var payload struct {
		List struct {
			Archived bool `json:"archived"`
		} `json:"list"`
	}
	if err := json.Unmarshal(rec.calls[0].stdin, &payload); err != nil || !payload.List.Archived {
		t.Errorf("payload = %s, %v", rec.calls[0].stdin, err)
	}
}

func TestRunner_RunsMatchingHooksWithPayloadAndEnvironment(t *testing.T) {
	rec := &recorder{}
	runner := hooks.NewRunner([]hooks.Spec{
		{Event: "item.status_changed", Status: "done", Run: "notify"},
		{Event: "list.*", Run: "never"},
		{Event: "*", Run: "audit"},
	}, rec, discard)

	runner.Publish(context.Background(), doneItem())
	runner.Close()

	if len(rec.calls) != 2 {
		t.Fatalf("ran %d hooks, want 2", len(rec.calls))
	}
	commands := []string{rec.calls[0].command, rec.calls[1].command}
	slices.Sort(commands)
	if commands[0] != "audit" || commands[1] != "notify" {
		t.Errorf("ran %v", commands)
	}

	var payload map[string]any
	if err := json.Unmarshal(rec.calls[0].stdin, &payload); err != nil {
		t.Fatalf("stdin is not JSON: %v", err)
	}
	item := payload["item"].(map[string]any)
	if payload["event"] != "item.status_changed" || payload["previous_status"] != "todo" || item["title"] != "Ship it" || item["status"] != "done" {
		t.Errorf("payload = %v", payload)
	}
	env := strings.Join(rec.calls[0].env, "\n")
	for _, want := range []string{"BLANC_EVENT=item.status_changed", "BLANC_ITEM_ID=7", "BLANC_LIST_ID=3", "BLANC_ITEM_TITLE=Ship it", "BLANC_ITEM_STATUS=done", "BLANC_ITEM_PREVIOUS_STATUS=todo", "BLANC_EVENT_AUTHOR=ci-bot", "BLANC_IN_HOOK=1"} {
		if !strings.Contains(env, want) {
			t.Errorf("environment lacks %q:\n%s", want, env)
		}
	}
}

func TestRunner_PayloadCarriesAuthorshipAndMetadata(t *testing.T) {
	rec := &recorder{}
	runner := hooks.NewRunner([]hooks.Spec{{Event: "*", Run: "audit"}}, rec, discard)

	runner.Publish(context.Background(), doneItem())
	runner.Close()

	var payload struct {
		Author string `json:"author"`
		Item   struct {
			Meta      map[string]string `json:"meta"`
			CreatedBy string            `json:"created_by"`
			UpdatedBy string            `json:"updated_by"`
		} `json:"item"`
	}
	if err := json.Unmarshal(rec.calls[0].stdin, &payload); err != nil {
		t.Fatalf("stdin is not JSON: %v", err)
	}
	if payload.Author != "ci-bot" || payload.Item.CreatedBy != "alex" || payload.Item.UpdatedBy != "ci-bot" || payload.Item.Meta["ticket"] != "ENG-1" {
		t.Errorf("payload = %s", rec.calls[0].stdin)
	}
}

func TestRunner_EmptyMetadataIsAnObjectNotNull(t *testing.T) {
	rec := &recorder{}
	runner := hooks.NewRunner([]hooks.Spec{{Event: "*", Run: "audit"}}, rec, discard)

	runner.Publish(context.Background(), domain.Event{Name: domain.EventItemCreated, At: time.Now(), Item: &domain.Item{ID: 1}})
	runner.Publish(context.Background(), domain.Event{Name: domain.EventListCreated, At: time.Now(), List: &domain.List{ID: 2, Authorship: domain.Authorship{Meta: domain.Meta{}}}})
	runner.Close()

	if len(rec.calls) != 2 {
		t.Fatalf("ran %d hooks, want 2", len(rec.calls))
	}
	for _, call := range rec.calls {
		if !strings.Contains(string(call.stdin), `"meta":{}`) {
			t.Errorf("payload has no empty meta object: %s", call.stdin)
		}
	}
}

func TestRunner_DoesNotSetTheAuthorInputVariable(t *testing.T) {
	rec := &recorder{}
	runner := hooks.NewRunner([]hooks.Spec{{Event: "*", Run: "audit"}}, rec, discard)

	runner.Publish(context.Background(), doneItem())
	runner.Close()

	for _, entry := range rec.calls[0].env {
		if strings.HasPrefix(entry, "BLANC_AUTHOR=") {
			t.Errorf("hook environment sets %q", entry)
		}
	}
}

func TestRunner_FailingHookDoesNotPanicOrBlockOthers(t *testing.T) {
	rec := &recorder{err: errors.New("exit status 3")}
	runner := hooks.NewRunner([]hooks.Spec{{Event: "*", Run: "a"}, {Event: "*", Run: "b"}}, rec, discard)
	runner.Publish(context.Background(), doneItem())
	runner.Close()
	if len(rec.calls) != 2 {
		t.Errorf("ran %d hooks, want both despite failures", len(rec.calls))
	}
}

func TestRunner_SurvivesCancelledCallerContext(t *testing.T) {
	rec := &recorder{}
	runner := hooks.NewRunner([]hooks.Spec{{Event: "*", Run: "a"}}, rec, discard)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	runner.Publish(ctx, doneItem())
	runner.Close()
	if len(rec.calls) != 1 {
		t.Errorf("hook skipped after the command's context ended")
	}
}

func TestShellExecutor(t *testing.T) {
	testsupport.RequirePOSIX(t)
	dir := t.TempDir()
	out := filepath.Join(dir, "out.txt")
	runner := hooks.NewRunner([]hooks.Spec{{Event: "item.*", Run: `cat > "` + out + `"; echo "$BLANC_ITEM_TITLE" >> "` + out + `"`}}, hooks.ShellExecutor{}, discard)
	runner.Publish(context.Background(), doneItem())
	runner.Close()

	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("hook did not run: %v", err)
	}
	if !strings.Contains(string(data), `"event":"item.status_changed"`) || !strings.HasSuffix(string(data), "Ship it\n") {
		t.Errorf("hook saw %q", data)
	}
}

func TestShellExecutor_TimeoutKillsTheWholeProcessGroup(t *testing.T) {
	testsupport.RequirePOSIX(t)
	runner := hooks.NewRunner([]hooks.Spec{{Event: "*", Run: "sleep 30", Timeout: 100 * time.Millisecond}}, hooks.ShellExecutor{}, discard)
	started := time.Now()
	runner.Publish(context.Background(), doneItem())
	runner.Close()
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Errorf("hook with a 100ms timeout held Close for %v", elapsed)
	}
}

func TestRunner_EveryEventOfAChangeRunsItsHooks(t *testing.T) {
	rec := &recorder{}
	runner := hooks.NewRunner([]hooks.Spec{{Event: "*", Run: "audit"}}, rec, discard)
	updated := doneItem()
	updated.Name = domain.EventItemUpdated

	runner.Publish(context.Background(), updated, doneItem())
	runner.Close()

	var events []string
	for _, call := range rec.calls {
		var payload struct {
			Event string `json:"event"`
		}
		if err := json.Unmarshal(call.stdin, &payload); err != nil {
			t.Fatal(err)
		}
		events = append(events, payload.Event)
	}
	slices.Sort(events)
	if want := []string{domain.EventItemStatusChanged, domain.EventItemUpdated}; !slices.Equal(events, want) {
		t.Errorf("hooks ran for %v, want %v", events, want)
	}
}
