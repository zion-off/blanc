package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

const shortMenu = 300 * time.Millisecond

type verbReplies map[string]func(ctx context.Context, stdin []byte) (result, error)

func replying(replies map[string]verbReplies) *fakeExecutor {
	return &fakeExecutor{reply: func(ctx context.Context, path string, args []string, stdin []byte) (result, error) {
		if reply := replies[filepath.Base(path)][args[0]]; reply != nil {
			return reply(ctx, stdin)
		}
		return result{}, nil
	}}
}

func stdout(text string) func(context.Context, []byte) (result, error) {
	return func(context.Context, []byte) (result, error) { return result{stdout: []byte(text)}, nil }
}

func testSet(exec executor, specs ...Spec) (*Set, *logBuffer) {
	log, logs := newLog()
	return newSet(specs, Settings{}, log, exec, foundAt("/p")), logs
}

func TestSuggester_AsksEveryPluginConcurrentlyAndKeepsTheirOrder(t *testing.T) {
	exec := replying(map[string]verbReplies{
		"blanc-plugin-slow": {"suggest": func(context.Context, []byte) (result, error) {
			time.Sleep(100 * time.Millisecond)
			return result{stdout: []byte(`{"suggestions":[{"id":"b2"},{"id":"a1","label":"First","detail":"idle"}]}`)}, nil
		}},
		"blanc-plugin-fast": {"suggest": stdout(`{"suggestions":[{"id":"x"}]}`)},
	})
	set, _ := testSet(exec, Spec{Name: "slow"}, Spec{Name: "missing"}, Spec{Name: "fast"})
	started := time.Now()
	got := NewSuggester(set).Suggest(context.Background(), app.ItemSubject(domain.Item{ID: 1}), "")
	if elapsed := time.Since(started); elapsed > 180*time.Millisecond {
		t.Errorf("Suggest took %v; plugins must be asked concurrently", elapsed)
	}
	want := []app.Suggestion{{Assignee: "slow:b2", Label: "b2"}, {Assignee: "slow:a1", Label: "First", Detail: "idle"}, {Assignee: "fast:x", Label: "x"}}
	if len(got) != len(want) {
		t.Fatalf("suggestions = %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("suggestion %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestSuggester_SendsTheSubjectWithTheOwnedIDAndTheQuery(t *testing.T) {
	var inputs []map[string]any
	capture := func(_ context.Context, stdin []byte) (result, error) {
		var in map[string]any
		json.Unmarshal(stdin, &in)
		inputs = append(inputs, in)
		return result{}, nil
	}
	set, _ := testSet(replying(map[string]verbReplies{"blanc-plugin-claude": {"suggest": capture}}), Spec{Name: "claude"})
	s := NewSuggester(set)
	s.Suggest(context.Background(), app.ItemSubject(domain.Item{ID: 12, Title: "Write", Assignee: "claude:abc"}), "ab")
	s.Suggest(context.Background(), app.ListSubject(domain.List{ID: 3, Name: "Work", Assignee: "other:abc"}), "")
	if len(inputs) != 2 {
		t.Fatalf("asked %d times", len(inputs))
	}
	item, list := inputs[0], inputs[1]
	itemSubject := item["subject"].(map[string]any)
	if item["protocol_version"] != 1.0 || item["query"] != "ab" || itemSubject["kind"] != "item" || itemSubject["assignee_id"] != "abc" || itemSubject["item"].(map[string]any)["title"] != "Write" {
		t.Errorf("item input = %v", item)
	}
	listSubject := list["subject"].(map[string]any)
	if listSubject["kind"] != "list" || listSubject["assignee_id"] != "" || listSubject["list"].(map[string]any)["name"] != "Work" || listSubject["item"] != nil {
		t.Errorf("list input = %v", list)
	}
}

func TestSuggester_DropsAndCountsInvalidSuggestionsWithoutLoggingThem(t *testing.T) {
	long := strings.Repeat("x", 98)
	out := `{"suggestions":[{"id":"ok"},{"id":""},{"id":"` + long + `"},{"id":"two\nlines"},{"id":"trail "},{"id":"fine:colon"}]}`
	set, logs := testSet(replying(map[string]verbReplies{"blanc-plugin-ci": {"suggest": stdout(out)}}), Spec{Name: "ci"})
	got := NewSuggester(set).Suggest(context.Background(), app.ItemSubject(domain.Item{}), "")
	if len(got) != 2 || got[0].Assignee != "ci:ok" || got[1].Assignee != "ci:fine:colon" {
		t.Errorf("kept %+v", got)
	}
	lines := logs.calls("suggest")
	if len(lines) != 1 || !strings.Contains(lines[0], "suggestions=2 dropped=4") {
		t.Fatalf("log = %s", logs)
	}
	for _, reason := range []string{"empty id", "assignee must be at most 100 characters", "assignee must be a single line", "assignee must not start or end with a space"} {
		if !strings.Contains(lines[0], reason) {
			t.Errorf("log lacks reason %q: %s", reason, lines[0])
		}
	}
	for _, value := range []string{long, "lines", "trail"} {
		if strings.Contains(logs.String(), value) {
			t.Errorf("log contains the value %q", value)
		}
	}
}

func TestSuggester_LateOrFailingPluginAddsNothing(t *testing.T) {
	var deadline time.Duration
	exec := replying(map[string]verbReplies{
		"blanc-plugin-late": {"suggest": func(ctx context.Context, _ []byte) (result, error) {
			d, _ := ctx.Deadline()
			deadline = time.Until(d)
			<-ctx.Done()
			return result{exitCode: -1}, errors.New("signal: killed")
		}},
		"blanc-plugin-broken": {"suggest": func(context.Context, []byte) (result, error) {
			return result{stdout: []byte(`{"suggestions":[{"id":"x"}]}`), exitCode: 1}, &exitError{1}
		}},
		"blanc-plugin-good": {"suggest": stdout(`{"suggestions":[{"id":"g"}]}`)},
	})
	set, logs := testSet(exec, Spec{Name: "late", MenuLimit: 100 * time.Millisecond}, Spec{Name: "broken"}, Spec{Name: "good"})
	got := NewSuggester(set).Suggest(context.Background(), app.ItemSubject(domain.Item{}), "")
	if len(got) != 1 || got[0].Assignee != "good:g" {
		t.Errorf("suggestions = %+v", got)
	}
	if deadline <= 0 || deadline > 100*time.Millisecond {
		t.Errorf("suggest deadline = %v, want at most the plugin's menu_timeout of 100ms", deadline)
	}
	if !strings.Contains(logs.String(), `plugin=late verb=suggest`) || !strings.Contains(logs.String(), `outcome="timed out"`) {
		t.Errorf("log = %s", logs)
	}
}

func TestSuggester_SkipsAPluginOfAnotherProtocolVersion(t *testing.T) {
	exec := replying(map[string]verbReplies{"blanc-plugin-new": {
		"describe": stdout(`{"protocol_version":2}`),
		"suggest":  stdout(`{"suggestions":[{"id":"x"}]}`),
	}})
	set, _ := testSet(exec, Spec{Name: "new"})
	if got := NewSuggester(set).Suggest(context.Background(), app.ItemSubject(domain.Item{}), ""); got != nil {
		t.Errorf("suggestions = %+v", got)
	}
	if verbs := exec.verbs("/p/blanc-plugin-new"); strings.Join(verbs, ",") != "describe" {
		t.Errorf("calls = %q, want only describe", verbs)
	}
}

func TestSuggester_DeadlineIncludesDescribe(t *testing.T) {
	release := make(chan struct{})
	var describeDeadline time.Duration
	exec := replying(map[string]verbReplies{
		"blanc-plugin-slow": {
			"describe": func(ctx context.Context, _ []byte) (result, error) {
				d, _ := ctx.Deadline()
				describeDeadline = time.Until(d)
				<-release
				return result{stdout: []byte(`{"version":"1"}`)}, nil
			},
			"suggest": stdout(`{"suggestions":[{"id":"late"}]}`),
		},
		"blanc-plugin-fast": {"suggest": stdout(`{"suggestions":[{"id":"x"}]}`)},
	})
	set, logs := testSet(exec, Spec{Name: "slow", MenuLimit: shortMenu}, Spec{Name: "fast"})
	s := NewSuggester(set)
	started := time.Now()
	got := s.Suggest(context.Background(), app.ItemSubject(domain.Item{}), "")
	if elapsed := time.Since(started); elapsed < shortMenu || elapsed > shortMenu+150*time.Millisecond {
		t.Errorf("Suggest took %v, want about %v while a describe is pending", elapsed, shortMenu)
	}
	if len(got) != 1 || got[0].Assignee != "fast:x" {
		t.Errorf("suggestions = %+v", got)
	}
	lines := logs.calls("suggest")
	var slow []string
	for _, line := range lines {
		if strings.Contains(line, "plugin=slow") {
			slow = append(slow, line)
		}
	}
	if len(slow) != 1 || !strings.Contains(slow[0], `msg="plugin call skipped"`) || !strings.Contains(slow[0], `outcome="skipped: not yet described"`) {
		t.Errorf("slow plugin log = %q", slow)
	}
	close(release)
	got = s.Suggest(context.Background(), app.ItemSubject(domain.Item{}), "")
	if describeDeadline <= time.Second || describeDeadline > describeTimeout {
		t.Errorf("describe deadline = %v, want its own %v", describeDeadline, describeTimeout)
	}
	if len(got) != 2 || got[0].Assignee != "slow:late" {
		t.Errorf("suggestions after the describe finished = %+v", got)
	}
	if verbs := exec.verbs("/p/blanc-plugin-slow"); strings.Join(verbs, ",") != "describe,suggest" {
		t.Errorf("slow plugin calls = %q", verbs)
	}
}

func TestSet_CloseWaitsForADescribeStillRunning(t *testing.T) {
	release := make(chan struct{})
	exec := replying(map[string]verbReplies{"blanc-plugin-slow": {"describe": func(context.Context, []byte) (result, error) {
		<-release
		return result{}, nil
	}}})
	set, _ := testSet(exec, Spec{Name: "slow", MenuLimit: 50 * time.Millisecond})
	NewSuggester(set).Suggest(context.Background(), app.ItemSubject(domain.Item{}), "")
	closed := make(chan struct{})
	go func() {
		set.Close()
		close(closed)
	}()
	select {
	case <-closed:
		t.Fatal("Close returned while a describe was still running")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("Close never returned after the describe ended")
	}
}

func TestSuggester_SuggestGetsOnlyWhatIsLeftOfTheDeadline(t *testing.T) {
	var left time.Duration
	exec := replying(map[string]verbReplies{"blanc-plugin-ci": {
		"describe": func(context.Context, []byte) (result, error) {
			time.Sleep(200 * time.Millisecond)
			return result{}, nil
		},
		"suggest": func(ctx context.Context, _ []byte) (result, error) {
			d, _ := ctx.Deadline()
			left = time.Until(d)
			return result{}, nil
		},
	}})
	set, _ := testSet(exec, Spec{Name: "ci", MenuLimit: shortMenu})
	NewSuggester(set).Suggest(context.Background(), app.ItemSubject(domain.Item{}), "")
	if left <= 0 || left > shortMenu-150*time.Millisecond {
		t.Errorf("suggest had %v left, want what remained of %v after a 200ms describe", left, shortMenu)
	}
}

func TestSet_CloseWaitsForAMenuCallStillRunning(t *testing.T) {
	release := make(chan struct{})
	started := make(chan struct{}, 2)
	held := func(ctx context.Context, _ []byte) (result, error) {
		started <- struct{}{}
		<-release
		return result{}, nil
	}
	exec := replying(map[string]verbReplies{"blanc-plugin-ci": {"suggest": held, "actions": held}})
	set, _ := testSet(exec, Spec{Name: "ci"})
	go NewSuggester(set).Suggest(context.Background(), app.ItemSubject(domain.Item{}), "")
	go NewActions(set).Actions(context.Background(), owned("ci:abc"))
	for range 2 {
		select {
		case <-started:
		case <-time.After(5 * time.Second):
			t.Fatal("the menu calls never started")
		}
	}
	closed := make(chan struct{})
	go func() {
		set.Close()
		close(closed)
	}()
	select {
	case <-closed:
		t.Fatal("Close returned while a menu call was still running")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("Close never returned after the menu calls ended")
	}
}

func TestSet_CloseRefusesCallsThatStartAfterIt(t *testing.T) {
	exec := replying(map[string]verbReplies{"blanc-plugin-ci": {"suggest": stdout(`{"suggestions":[{"id":"x"}]}`)}})
	set, logs := testSet(exec, Spec{Name: "ci"})
	s := NewSuggester(set)
	if got := s.Suggest(context.Background(), app.ItemSubject(domain.Item{}), ""); len(got) != 1 {
		t.Fatalf("suggestions before Close = %+v", got)
	}
	set.Close()
	if got := s.Suggest(context.Background(), app.ItemSubject(domain.Item{}), ""); len(got) != 0 {
		t.Errorf("suggestions after Close = %+v, want none", got)
	}
	if _, err := NewActions(set).Actions(context.Background(), owned("ci:abc")); err == nil || !strings.Contains(err.Error(), "plugins are closed") {
		t.Errorf("actions after Close: %v", err)
	}
	if verbs := exec.verbs("/p/blanc-plugin-ci"); strings.Join(verbs, ",") != "describe,suggest" {
		t.Errorf("calls = %q, want none after Close", verbs)
	}
	if lines := logs.lines("plugin call skipped"); len(lines) != 2 || !strings.Contains(lines[0], "outcome=closed") {
		t.Errorf("log = %q, want the refused calls logged", lines)
	}
}

func TestSet_CloseRefusesADescribeThatStartsAfterIt(t *testing.T) {
	exec := replying(nil)
	set, logs := testSet(exec, Spec{Name: "ci"})
	set.Close()
	if got := NewSuggester(set).Suggest(context.Background(), app.ItemSubject(domain.Item{}), ""); len(got) != 0 {
		t.Errorf("suggestions after Close = %+v, want none", got)
	}
	if calls := exec.recorded(); len(calls) != 0 {
		t.Errorf("ran %d calls after Close", len(calls))
	}
	if lines := logs.lines("plugin call skipped"); len(lines) != 1 || !strings.Contains(lines[0], "verb=describe") || !strings.Contains(lines[0], "outcome=closed") || !strings.Contains(lines[0], "level=INFO") {
		t.Errorf("log = %q, want the refused describe logged like a refused call", lines)
	}
}

func TestSet_CloseNeverRacesALateMenuCall(t *testing.T) {
	exec := replying(map[string]verbReplies{"blanc-plugin-ci": {"suggest": stdout(`{"suggestions":[{"id":"x"}]}`)}})
	for range 20 {
		set, _ := testSet(exec, Spec{Name: "ci"})
		s := NewSuggester(set)
		s.Suggest(context.Background(), app.ItemSubject(domain.Item{}), "")
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		var wg sync.WaitGroup
		for range 4 {
			wg.Go(func() { s.Suggest(ctx, app.ItemSubject(domain.Item{}), "") })
		}
		set.Close()
		wg.Wait()
	}
}

func TestSuggester_EachPluginHasItsOwnMenuTimeout(t *testing.T) {
	var mu sync.Mutex
	deadlines := map[string]time.Duration{}
	capture := func(name string) func(context.Context, []byte) (result, error) {
		return func(ctx context.Context, _ []byte) (result, error) {
			d, _ := ctx.Deadline()
			mu.Lock()
			deadlines[name] = time.Until(d)
			mu.Unlock()
			return result{}, nil
		}
	}
	exec := replying(map[string]verbReplies{
		"blanc-plugin-quick":   {"suggest": capture("quick")},
		"blanc-plugin-default": {"suggest": capture("default")},
	})
	set, _ := testSet(exec, Spec{Name: "quick", Timeout: time.Minute, MenuLimit: 2 * time.Second}, Spec{Name: "default", Timeout: time.Minute})
	NewSuggester(set).Suggest(context.Background(), app.ItemSubject(domain.Item{}), "")
	if d := deadlines["quick"]; d <= time.Second || d > 2*time.Second {
		t.Errorf("quick deadline = %v, want its menu_timeout of 2s", d)
	}
	if d := deadlines["default"]; d <= DefaultMenuTimeout-time.Second || d > DefaultMenuTimeout {
		t.Errorf("default deadline = %v, want %v and not the call timeout", d, DefaultMenuTimeout)
	}
}
