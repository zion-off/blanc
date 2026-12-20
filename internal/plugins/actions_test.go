package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

func owned(assignee string) app.Subject {
	return app.ItemSubject(domain.Item{ID: 12, Title: "Write", Assignee: assignee})
}

func TestActions_AskOnlyTheOwnerAndValidateEntries(t *testing.T) {
	var input map[string]any
	var deadline time.Duration
	exec := replying(map[string]verbReplies{
		"blanc-plugin-claude": {"actions": func(ctx context.Context, stdin []byte) (fakeReply, error) {
			d, _ := ctx.Deadline()
			deadline = time.Until(d)
			json.Unmarshal(stdin, &input)
			return fakeReply{stdout: `{"actions":[
				{"id":"open","label":"Open session"},
				{"id":"say","label":"Say something","input":{"prompt":"Message","default":"hi"}},
				{"id":"","label":"No id"},
				{"id":"x","label":"two\nlines"},
				{"id":"y","label":"Y","input":{"prompt":""}}
			]}`}, nil
		}},
		"blanc-plugin-other": {"actions": stdout(`{"actions":[{"id":"z","label":"Z"}]}`)},
	})
	set, logs := testSet(exec, Spec{Name: "other"}, Spec{Name: "claude"})
	actions, err := NewActions(set).Actions(context.Background(), owned("claude:abc"))
	if err != nil {
		t.Fatal(err)
	}
	if len(actions) != 2 || actions[0] != (app.Action{Source: "claude", ID: "open", Label: "Open session"}) ||
		actions[1].ID != "say" || actions[1].Input == nil || *actions[1].Input != (app.ActionInput{Prompt: "Message", Default: "hi"}) {
		t.Errorf("actions = %+v", actions)
	}
	if subject := input["subject"].(map[string]any); input["protocol_version"] != 1.0 || subject["assignee_id"] != "abc" || subject["kind"] != "item" {
		t.Errorf("input = %v", input)
	}
	if deadline <= DefaultMenuTimeout-time.Second || deadline > DefaultMenuTimeout {
		t.Errorf("actions deadline = %v, want the default menu_timeout of %v", deadline, DefaultMenuTimeout)
	}
	if verbs := exec.verbs("/p/blanc-plugin-other"); len(verbs) != 0 {
		t.Errorf("asked a plugin that does not own the item: %q", verbs)
	}
	if lines := logs.calls("actions"); len(lines) != 1 || !strings.Contains(lines[0], "actions=2 dropped=3") {
		t.Errorf("log = %q", lines)
	}
}

func TestActions_OffersIsTrueOnlyForAnAssigneeAPluginOwns(t *testing.T) {
	exec := replying(nil)
	set, _ := testSet(exec, Spec{Name: "claude"}, Spec{Name: "missing"})
	actions := NewActions(set)
	for assignee, want := range map[string]bool{"claude:abc": true, "": false, "sam": false, "other:abc": false, "missing:abc": false, "Claude:abc": false} {
		if got := actions.Offers(assignee); got != want {
			t.Errorf("Offers(%q) = %t, want %t", assignee, got, want)
		}
	}
	if calls := exec.recorded(); len(calls) != 0 {
		t.Errorf("asking whether actions are offered ran %d calls", len(calls))
	}
}

func TestActions_UseTheMenuTimeoutAndNotTheCallTimeout(t *testing.T) {
	var deadline time.Duration
	exec := replying(map[string]verbReplies{"blanc-plugin-claude": {"actions": func(ctx context.Context, _ []byte) (fakeReply, error) {
		d, _ := ctx.Deadline()
		deadline = time.Until(d)
		return fakeReply{}, nil
	}}})
	set, _ := testSet(exec, Spec{Name: "claude", Timeout: time.Minute, MenuLimit: time.Second})
	if _, err := NewActions(set).Actions(context.Background(), owned("claude:abc")); err != nil {
		t.Fatal(err)
	}
	if deadline <= 500*time.Millisecond || deadline > time.Second {
		t.Errorf("actions deadline = %v, want the menu_timeout of 1s", deadline)
	}
}

func TestActions_NothingForAnUnownedSubject(t *testing.T) {
	exec := replying(nil)
	set, _ := testSet(exec, Spec{Name: "claude"}, Spec{Name: "missing"})
	for _, assignee := range []string{"", "sam", "other:abc", "missing:abc", "Claude:abc"} {
		if actions, err := NewActions(set).Actions(context.Background(), owned(assignee)); actions != nil || err != nil {
			t.Errorf("%q: actions %+v, %v", assignee, actions, err)
		}
	}
	if calls := exec.recorded(); len(calls) != 0 {
		t.Errorf("ran %d calls", len(calls))
	}
}

func TestActions_FailureIsReturned(t *testing.T) {
	exec := replying(map[string]verbReplies{"blanc-plugin-claude": {"actions": func(context.Context, []byte) (fakeReply, error) {
		return fakeReply{stderr: "session store locked\n", exitCode: 1}, &exitError{1}
	}}})
	set, _ := testSet(exec, Spec{Name: "claude"})
	if _, err := NewActions(set).Actions(context.Background(), owned("claude:abc")); err == nil || err.Error() != "claude: session store locked" {
		t.Errorf("error = %v", err)
	}
}

func TestRun_SendsInputOnlyWhenAskedAndReturnsTheMessage(t *testing.T) {
	var stdins []string
	var deadline time.Duration
	exec := replying(map[string]verbReplies{"blanc-plugin-claude": {"run": func(ctx context.Context, stdin []byte) (fakeReply, error) {
		d, _ := ctx.Deadline()
		deadline = time.Until(d)
		stdins = append(stdins, string(stdin))
		return fakeReply{stdout: `{"message":" Sent \n"}`}, nil
	}}})
	set, logs := testSet(exec, Spec{Name: "claude", Timeout: 5 * time.Second})
	actions := NewActions(set)
	message, err := actions.Run(context.Background(), owned("claude:abc"), app.Action{Source: "claude", ID: "say", Input: &app.ActionInput{Prompt: "Message"}}.Request("typed words"))
	if err != nil || message != "Sent" {
		t.Fatalf("Run = %q, %v", message, err)
	}
	if _, err := actions.Run(context.Background(), owned("claude:abc"), app.Action{Source: "claude", ID: "open"}.Request("ignored")); err != nil {
		t.Fatal(err)
	}
	if len(stdins) != 2 || !strings.Contains(stdins[0], `"input":"typed words"`) || strings.Contains(stdins[1], `"input"`) {
		t.Errorf("stdin = %q", stdins)
	}
	if deadline <= 4*time.Second || deadline > 5*time.Second {
		t.Errorf("run deadline = %v, want the plugin timeout", deadline)
	}
	if verbs := exec.verbs("/p/blanc-plugin-claude"); strings.Join(verbs, ",") != "describe,run say,run open" {
		t.Errorf("calls = %q", verbs)
	}
	lines := logs.calls("run")
	if len(lines) != 2 || !strings.Contains(lines[0], "action=say") || strings.Contains(logs.String(), "typed words") {
		t.Errorf("log = %s", logs)
	}
}

func TestRun_FailsWithTheFirstLineOfStandardErrorOrTheTimeout(t *testing.T) {
	exec := replying(map[string]verbReplies{"blanc-plugin-claude": {"run": func(ctx context.Context, stdin []byte) (fakeReply, error) {
		if strings.Contains(string(stdin), `"input"`) {
			return fakeReply{stderr: "no session abc\ntrace", exitCode: 4}, &exitError{4}
		}
		<-ctx.Done()
		return fakeReply{exitCode: -1}, ctx.Err()
	}}})
	set, _ := testSet(exec, Spec{Name: "claude", Timeout: 50 * time.Millisecond})
	actions := NewActions(set)
	_, err := actions.Run(context.Background(), owned("claude:abc"), app.Action{Source: "claude", ID: "say", Input: &app.ActionInput{Prompt: "M"}}.Request("x"))
	if err == nil || err.Error() != "claude: no session abc" {
		t.Errorf("error = %v", err)
	}
	_, err = actions.Run(context.Background(), owned("claude:abc"), app.Action{Source: "claude", ID: "open"}.Request(""))
	if err == nil || err.Error() != "claude: timed out after 50ms" {
		t.Errorf("error = %v", err)
	}
}

func TestRun_RefusesWhenThePluginDoesNotOwnTheSubject(t *testing.T) {
	exec := replying(nil)
	set, _ := testSet(exec, Spec{Name: "claude"}, Spec{Name: "other"})
	_, err := NewActions(set).Run(context.Background(), owned("other:abc"), app.Action{Source: "claude", ID: "open"}.Request(""))
	if err == nil || !strings.HasPrefix(err.Error(), "claude: does not own") {
		t.Errorf("error = %v", err)
	}
	if calls := exec.recorded(); len(calls) != 0 {
		t.Errorf("ran %d calls", len(calls))
	}
}

func TestActions_FailForAPluginOfAnotherProtocolVersion(t *testing.T) {
	exec := replying(map[string]verbReplies{"blanc-plugin-claude": {"describe": stdout(`{"protocol_version":3}`)}})
	set, _ := testSet(exec, Spec{Name: "claude"})
	got, err := NewActions(set).Actions(context.Background(), owned("claude:abc"))
	if err == nil || err.Error() != "claude: protocol version 3 is not supported" || got != nil {
		t.Errorf("Actions = %+v, %v", got, err)
	}
	if verbs := exec.verbs("/p/blanc-plugin-claude"); strings.Join(verbs, ",") != "describe" {
		t.Errorf("calls = %q", verbs)
	}
}

func TestActions_FailWithTheCancellationWhileThePluginIsDescribed(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	exec := replying(map[string]verbReplies{"blanc-plugin-claude": {
		"describe": func(context.Context, []byte) (fakeReply, error) {
			<-release
			return fakeReply{}, nil
		},
	}})
	set, _ := testSet(exec, Spec{Name: "claude"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := NewActions(set).Actions(ctx, owned("claude:abc")); !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want the cancellation", err)
	}
}

func TestRun_RefusesAPluginOfAnotherProtocolVersion(t *testing.T) {
	exec := replying(map[string]verbReplies{"blanc-plugin-claude": {"describe": stdout(`{"protocol_version":3}`)}})
	set, _ := testSet(exec, Spec{Name: "claude"})
	_, err := NewActions(set).Run(context.Background(), owned("claude:abc"), app.Action{Source: "claude", ID: "open"}.Request(""))
	if err == nil || err.Error() != "claude: protocol version 3 is not supported" {
		t.Errorf("error = %v", err)
	}
	if verbs := exec.verbs("/p/blanc-plugin-claude"); strings.Join(verbs, ",") != "describe" {
		t.Errorf("calls = %q", verbs)
	}
}

func TestActions_DeadlineIncludesDescribe(t *testing.T) {
	release := make(chan struct{})
	exec := replying(map[string]verbReplies{"blanc-plugin-claude": {
		"describe": func(context.Context, []byte) (fakeReply, error) {
			<-release
			return fakeReply{}, nil
		},
		"actions": stdout(`{"actions":[{"id":"open","label":"Open"}]}`),
	}})
	set, logs := testSet(exec, Spec{Name: "claude", MenuLimit: shortMenu})
	actions := NewActions(set)
	started := time.Now()
	got, err := actions.Actions(context.Background(), owned("claude:abc"))
	if elapsed := time.Since(started); err == nil || err.Error() != "claude: not yet described" || got != nil || elapsed > shortMenu+150*time.Millisecond {
		t.Errorf("Actions = %+v, %v after %v; a pending describe must fail the menu with the reason by %v", got, err, elapsed, shortMenu)
	}
	if lines := logs.calls("actions"); len(lines) != 1 || !strings.Contains(lines[0], `outcome="skipped: not yet described"`) {
		t.Errorf("log = %q", lines)
	}
	close(release)
	if got, err := actions.Actions(context.Background(), owned("claude:abc")); err != nil || len(got) != 1 {
		t.Errorf("Actions after the describe finished = %+v, %v", got, err)
	}
	if verbs := exec.verbs("/p/blanc-plugin-claude"); strings.Join(verbs, ",") != "describe,actions" {
		t.Errorf("calls = %q", verbs)
	}
}

func TestRun_WaitsForDescribe(t *testing.T) {
	exec := replying(map[string]verbReplies{"blanc-plugin-claude": {
		"describe": func(context.Context, []byte) (fakeReply, error) {
			time.Sleep(shortMenu + 100*time.Millisecond)
			return fakeReply{}, nil
		},
		"run": stdout(`{"message":"done"}`),
	}})
	set, _ := testSet(exec, Spec{Name: "claude", MenuLimit: shortMenu})
	if message, err := NewActions(set).Run(context.Background(), owned("claude:abc"), app.Action{Source: "claude", ID: "open"}.Request("")); err != nil || message != "done" {
		t.Errorf("Run = %q, %v", message, err)
	}
}
