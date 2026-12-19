package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

const shortMenu = 300 * time.Millisecond

type verbReplies map[string]func(ctx context.Context, stdin []byte) (fakeReply, error)

func replying(replies map[string]verbReplies) *fakeExecutor {
	return &fakeExecutor{reply: func(ctx context.Context, path string, args []string, stdin []byte) (fakeReply, error) {
		if reply := replies[filepath.Base(path)][args[0]]; reply != nil {
			return reply(ctx, stdin)
		}
		return fakeReply{}, nil
	}}
}

func stdout(text string) func(context.Context, []byte) (fakeReply, error) {
	return func(context.Context, []byte) (fakeReply, error) { return fakeReply{stdout: text}, nil }
}

func testSet(exec executor, specs ...Spec) (*Set, *logBuffer) {
	log, logs := newLog()
	return newSet(specs, Settings{}, log, exec, foundAt("/p")), logs
}

func next(t *testing.T, offers <-chan app.Offer) app.Offer {
	t.Helper()
	select {
	case o := <-offers:
		return o
	case <-time.After(10 * time.Second):
		t.Fatal("no offer arrived")
		return app.Offer{}
	}
}

func receive(t *testing.T, offers <-chan app.Offer) []app.Offer {
	t.Helper()
	var got []app.Offer
	timeout := time.After(10 * time.Second)
	for {
		select {
		case o, ok := <-offers:
			if !ok {
				return got
			}
			got = append(got, o)
		case <-timeout:
			t.Fatalf("the offers never closed; received %+v", got)
		}
	}
}

func suggestionsOf(offers []app.Offer) []app.Suggestion {
	offers = slices.Clone(offers)
	slices.SortFunc(offers, func(a, b app.Offer) int { return a.Position - b.Position })
	var all []app.Suggestion
	for _, o := range offers {
		all = append(all, o.Suggestions...)
	}
	return all
}

func suggested(t *testing.T, s *Suggester, subject app.Subject) []app.Suggestion {
	t.Helper()
	return suggestionsOf(receive(t, s.Suggest(context.Background(), subject, "")))
}

func TestSuggester_SendsEachPluginsOfferAsSoonAsItsCallEnds(t *testing.T) {
	exec := replying(map[string]verbReplies{
		"blanc-plugin-slow": {"suggest": func(context.Context, []byte) (fakeReply, error) {
			time.Sleep(150 * time.Millisecond)
			return fakeReply{stdout: `{"suggestions":[{"id":"b2"},{"id":"a1","label":"First","detail":"idle"}]}`}, nil
		}},
		"blanc-plugin-fast": {"suggest": stdout(`{"suggestions":[{"id":"x"}]}`)},
	})
	set, _ := testSet(exec, Spec{Name: "slow"}, Spec{Name: "missing"}, Spec{Name: "fast"})
	started := time.Now()
	offers := NewSuggester(set).Suggest(context.Background(), app.ItemSubject(domain.Item{ID: 1}), "")
	first := next(t, offers)
	if waited := time.Since(started); waited > 100*time.Millisecond {
		t.Errorf("the fast plugin's offer came after %v; a slow plugin must not delay it", waited)
	}
	if first.Source != "fast" || first.Position != 2 || len(first.Suggestions) != 1 || first.Suggestions[0] != (app.Suggestion{Assignee: "fast:x", Label: "x"}) {
		t.Errorf("first offer = %+v, want the fast plugin's at its place in the plugins list", first)
	}
	rest := receive(t, offers)
	if elapsed := time.Since(started); elapsed > 300*time.Millisecond {
		t.Errorf("the stream closed after %v; plugins must be asked concurrently", elapsed)
	}
	if len(rest) != 1 || rest[0].Source != "slow" || rest[0].Position != 0 {
		t.Fatalf("remaining offers = %+v, want only the slow plugin's", rest)
	}
	want := []app.Suggestion{{Assignee: "slow:b2", Label: "b2"}, {Assignee: "slow:a1", Label: "First", Detail: "idle"}}
	if !slices.Equal(rest[0].Suggestions, want) {
		t.Errorf("slow suggestions = %+v, want %+v", rest[0].Suggestions, want)
	}
}

func TestSuggester_OffersWaitForNobodyAndTheStreamCloses(t *testing.T) {
	exec := replying(map[string]verbReplies{
		"blanc-plugin-a": {"suggest": stdout(`{"suggestions":[{"id":"x"}]}`)},
		"blanc-plugin-b": {"suggest": stdout(`{"suggestions":[{"id":"y"}]}`)},
	})
	set, _ := testSet(exec, Spec{Name: "a"}, Spec{Name: "b"})
	offers := NewSuggester(set).Suggest(context.Background(), app.ItemSubject(domain.Item{}), "")
	deadline := time.Now().Add(time.Second)
	for len(offers) < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if queued := len(offers); queued != 2 {
		t.Fatalf("%d offers queued with nobody reading, want both", queued)
	}
	if got := receive(t, offers); len(got) != 2 {
		t.Errorf("offers = %+v, want both", got)
	}
	none, _ := testSet(exec, Spec{Name: "missing"})
	if got := receive(t, NewSuggester(none).Suggest(context.Background(), app.ItemSubject(domain.Item{}), "")); got != nil {
		t.Errorf("offers without a plugin to ask = %+v", got)
	}
}

func TestSuggester_SendsTheSubjectWithTheOwnedIDAndTheQuery(t *testing.T) {
	var inputs []map[string]any
	capture := func(_ context.Context, stdin []byte) (fakeReply, error) {
		var in map[string]any
		json.Unmarshal(stdin, &in)
		inputs = append(inputs, in)
		return fakeReply{}, nil
	}
	set, _ := testSet(replying(map[string]verbReplies{"blanc-plugin-claude": {"suggest": capture}}), Spec{Name: "claude"})
	s := NewSuggester(set)
	receive(t, s.Suggest(context.Background(), app.ItemSubject(domain.Item{ID: 12, Title: "Write", Assignee: "claude:abc"}), "ab"))
	receive(t, s.Suggest(context.Background(), app.ListSubject(domain.List{ID: 3, Name: "Work", Assignee: "other:abc"}), ""))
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
	got := suggested(t, NewSuggester(set), app.ItemSubject(domain.Item{}))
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

func TestSuggester_ALateOrFailingPluginSendsAnEmptyOffer(t *testing.T) {
	var deadline time.Duration
	exec := replying(map[string]verbReplies{
		"blanc-plugin-late": {"suggest": func(ctx context.Context, _ []byte) (fakeReply, error) {
			d, _ := ctx.Deadline()
			deadline = time.Until(d)
			<-ctx.Done()
			return fakeReply{exitCode: -1}, errors.New("signal: killed")
		}},
		"blanc-plugin-broken": {"suggest": func(context.Context, []byte) (fakeReply, error) {
			return fakeReply{stdout: `{"suggestions":[{"id":"x"}]}`, exitCode: 1}, &exitError{1}
		}},
		"blanc-plugin-good": {"suggest": stdout(`{"suggestions":[{"id":"g"}]}`)},
	})
	set, logs := testSet(exec, Spec{Name: "late", MenuLimit: 100 * time.Millisecond}, Spec{Name: "broken"}, Spec{Name: "good"})
	offers := receive(t, NewSuggester(set).Suggest(context.Background(), app.ItemSubject(domain.Item{}), ""))
	bySource := map[string]app.Offer{}
	for _, o := range offers {
		bySource[o.Source] = o
	}
	if len(offers) != 3 || len(bySource) != 3 {
		t.Fatalf("offers = %+v, want exactly one from each plugin", offers)
	}
	if late, broken := bySource["late"], bySource["broken"]; late.Suggestions != nil || broken.Suggestions != nil || late.Position != 0 || broken.Position != 1 {
		t.Errorf("late %+v and broken %+v, want empty offers at their places", late, broken)
	}
	if got := suggestionsOf(offers); len(got) != 1 || got[0].Assignee != "good:g" {
		t.Errorf("suggestions = %+v", got)
	}
	if deadline <= 0 || deadline > 100*time.Millisecond {
		t.Errorf("suggest deadline = %v, want at most the plugin's menu_timeout of 100ms", deadline)
	}
	if !strings.Contains(logs.String(), `plugin=late verb=suggest`) || !strings.Contains(logs.String(), `outcome="timed out"`) {
		t.Errorf("log = %s", logs)
	}
}

func TestSuggester_CancellingTheContextEndsTheCallsAndClosesTheStream(t *testing.T) {
	exec := replying(map[string]verbReplies{"blanc-plugin-hung": {"suggest": func(ctx context.Context, _ []byte) (fakeReply, error) {
		<-ctx.Done()
		return fakeReply{exitCode: -1}, errors.New("signal: killed")
	}}})
	set, logs := testSet(exec, Spec{Name: "hung"})
	ctx, cancel := context.WithCancel(context.Background())
	offers := NewSuggester(set).Suggest(ctx, app.ItemSubject(domain.Item{}), "")
	time.Sleep(50 * time.Millisecond)
	cancelled := time.Now()
	cancel()
	got := receive(t, offers)
	if waited := time.Since(cancelled); waited > 500*time.Millisecond {
		t.Errorf("the stream closed %v after the cancel", waited)
	}
	if len(got) != 1 || got[0].Source != "hung" || got[0].Suggestions != nil {
		t.Errorf("offers = %+v, want one empty offer", got)
	}
	if lines := logs.calls("suggest"); len(lines) != 1 || !strings.Contains(lines[0], "outcome=cancelled") {
		t.Errorf("log = %q", lines)
	}
}

func TestSuggester_ADescribeTheCallerCancelledIsLoggedAsCancelled(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	exec := replying(map[string]verbReplies{"blanc-plugin-slow": {"describe": func(context.Context, []byte) (fakeReply, error) {
		<-release
		return fakeReply{}, nil
	}}})
	set, logs := testSet(exec, Spec{Name: "slow"})
	ctx, cancel := context.WithCancel(context.Background())
	offers := NewSuggester(set).Suggest(ctx, app.ItemSubject(domain.Item{}), "")
	time.Sleep(20 * time.Millisecond)
	cancel()
	receive(t, offers)
	lines := logs.lines("plugin call skipped")
	if len(lines) != 1 || !strings.Contains(lines[0], "outcome=cancelled") || !strings.Contains(lines[0], "level=INFO") {
		t.Errorf("log = %q, want the cancelled wait for describe logged as cancelled at info", lines)
	}
}

func TestSuggester_ADescribeCutShortByTheCallersDeadlineIsNotACancel(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	exec := replying(map[string]verbReplies{"blanc-plugin-slow": {"describe": func(context.Context, []byte) (fakeReply, error) {
		<-release
		return fakeReply{}, nil
	}}})
	set, logs := testSet(exec, Spec{Name: "slow"})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	receive(t, NewSuggester(set).Suggest(ctx, app.ItemSubject(domain.Item{}), ""))
	lines := logs.lines("plugin call skipped")
	if len(lines) != 1 || strings.Contains(lines[0], "outcome=cancelled") || !strings.Contains(lines[0], "deadline exceeded") {
		t.Errorf("log = %q, want the caller's deadline and not a cancel", lines)
	}
}

func TestSuggester_SkipsAPluginOfAnotherProtocolVersion(t *testing.T) {
	exec := replying(map[string]verbReplies{"blanc-plugin-new": {
		"describe": stdout(`{"protocol_version":2}`),
		"suggest":  stdout(`{"suggestions":[{"id":"x"}]}`),
	}})
	set, _ := testSet(exec, Spec{Name: "new"})
	if got := receive(t, NewSuggester(set).Suggest(context.Background(), app.ItemSubject(domain.Item{}), "")); len(got) != 1 || got[0].Suggestions != nil {
		t.Errorf("offers = %+v, want one empty offer", got)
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
			"describe": func(ctx context.Context, _ []byte) (fakeReply, error) {
				d, _ := ctx.Deadline()
				describeDeadline = time.Until(d)
				<-release
				return fakeReply{stdout: `{"version":"1"}`}, nil
			},
			"suggest": stdout(`{"suggestions":[{"id":"late"}]}`),
		},
		"blanc-plugin-fast": {"suggest": stdout(`{"suggestions":[{"id":"x"}]}`)},
	})
	set, logs := testSet(exec, Spec{Name: "slow", MenuLimit: shortMenu}, Spec{Name: "fast"})
	s := NewSuggester(set)
	started := time.Now()
	got := suggested(t, s, app.ItemSubject(domain.Item{}))
	if elapsed := time.Since(started); elapsed < shortMenu || elapsed > shortMenu+150*time.Millisecond {
		t.Errorf("the stream took %v to close, want about %v while a describe is pending", elapsed, shortMenu)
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
	got = suggested(t, s, app.ItemSubject(domain.Item{}))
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
	exec := replying(map[string]verbReplies{"blanc-plugin-slow": {"describe": func(context.Context, []byte) (fakeReply, error) {
		<-release
		return fakeReply{}, nil
	}}})
	set, _ := testSet(exec, Spec{Name: "slow", MenuLimit: 50 * time.Millisecond})
	suggested(t, NewSuggester(set), app.ItemSubject(domain.Item{}))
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
		"describe": func(context.Context, []byte) (fakeReply, error) {
			time.Sleep(200 * time.Millisecond)
			return fakeReply{}, nil
		},
		"suggest": func(ctx context.Context, _ []byte) (fakeReply, error) {
			d, _ := ctx.Deadline()
			left = time.Until(d)
			return fakeReply{}, nil
		},
	}})
	set, _ := testSet(exec, Spec{Name: "ci", MenuLimit: shortMenu})
	suggested(t, NewSuggester(set), app.ItemSubject(domain.Item{}))
	if left <= 0 || left > shortMenu-150*time.Millisecond {
		t.Errorf("suggest had %v left, want what remained of %v after a 200ms describe", left, shortMenu)
	}
}

func TestSet_CloseWaitsForAMenuCallStillRunning(t *testing.T) {
	release := make(chan struct{})
	started := make(chan struct{}, 2)
	held := func(ctx context.Context, _ []byte) (fakeReply, error) {
		started <- struct{}{}
		<-release
		return fakeReply{}, nil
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
	if got := suggested(t, s, app.ItemSubject(domain.Item{})); len(got) != 1 {
		t.Fatalf("suggestions before Close = %+v", got)
	}
	set.Close()
	if got := suggested(t, s, app.ItemSubject(domain.Item{})); len(got) != 0 {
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
	if got := suggested(t, NewSuggester(set), app.ItemSubject(domain.Item{})); len(got) != 0 {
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
		suggested(t, s, app.ItemSubject(domain.Item{}))
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		var wg sync.WaitGroup
		for range 4 {
			wg.Go(func() { receive(t, s.Suggest(ctx, app.ItemSubject(domain.Item{}), "")) })
		}
		set.Close()
		wg.Wait()
	}
}

func TestSuggester_EachPluginHasItsOwnMenuTimeout(t *testing.T) {
	var mu sync.Mutex
	deadlines := map[string]time.Duration{}
	capture := func(name string) func(context.Context, []byte) (fakeReply, error) {
		return func(ctx context.Context, _ []byte) (fakeReply, error) {
			d, _ := ctx.Deadline()
			mu.Lock()
			deadlines[name] = time.Until(d)
			mu.Unlock()
			return fakeReply{}, nil
		}
	}
	exec := replying(map[string]verbReplies{
		"blanc-plugin-quick":   {"suggest": capture("quick")},
		"blanc-plugin-default": {"suggest": capture("default")},
	})
	set, _ := testSet(exec, Spec{Name: "quick", Timeout: time.Minute, MenuLimit: 2 * time.Second}, Spec{Name: "default", Timeout: time.Minute})
	suggested(t, NewSuggester(set), app.ItemSubject(domain.Item{}))
	if d := deadlines["quick"]; d <= time.Second || d > 2*time.Second {
		t.Errorf("quick deadline = %v, want its menu_timeout of 2s", d)
	}
	if d := deadlines["default"]; d <= DefaultMenuTimeout-time.Second || d > DefaultMenuTimeout {
		t.Errorf("default deadline = %v, want %v and not the call timeout", d, DefaultMenuTimeout)
	}
}
