package plugins

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

func writing() domain.Item {
	return domain.Item{ID: 12, ListID: 1, Title: "Write", Status: domain.StatusTodo, Assignee: "claude:abc", Rank: "a0"}
}

func retitled(author string) []domain.Event {
	before := writing()
	after := before
	after.Title = "Write the report"
	return []domain.Event{{Name: domain.EventItemUpdated, At: time.Now(), Author: by(author), Item: &after, PreviousItem: &before}}
}

func finished(author string) []domain.Event {
	before := writing()
	after := before
	after.Status = domain.StatusDone
	return []domain.Event{
		{Name: domain.EventItemUpdated, At: time.Now(), Author: by(author), Item: &after, PreviousItem: &before, PreviousStatus: before.Status},
		{Name: domain.EventItemStatusChanged, At: time.Now(), Author: by(author), Item: &after, PreviousItem: &before, PreviousStatus: before.Status},
	}
}

func TestChecker_ThePluginsAnswerBecomesTheVerdict(t *testing.T) {
	cases := []struct {
		name   string
		reply  func(ctx context.Context, stdin []byte) (fakeReply, error)
		want   app.Verdict
		logged string
	}{
		{"no output accepts", stdout(""), app.Verdict{}, "refused=false outcome=ok"},
		{"an empty object accepts", stdout(`{}`), app.Verdict{}, "refused=false outcome=ok"},
		{"a reason refuses", stdout(`{"progress":"Looking up session abc"}` + "\n" + `{"refuse":" Session abc has ended "}`),
			app.Verdict{Refusals: []app.Refusal{{Source: "claude", Reason: "Session abc has ended"}}}, "refused=true outcome=ok"},
		{"an empty reason fails", stdout(`{"refuse":""}`),
			app.Verdict{Failures: []app.FailedCheck{{Source: "claude", Reason: "refuse must be one line of text"}}}, `outcome="invalid output"`},
		{"a reason of two lines fails", stdout(`{"refuse":"Session abc\nhas ended"}`),
			app.Verdict{Failures: []app.FailedCheck{{Source: "claude", Reason: "refuse must be one line of text"}}}, `outcome="invalid output"`},
		{"an error fails", func(context.Context, []byte) (fakeReply, error) {
			return fakeReply{stderr: "session store locked\n", exitCode: 1}, &exitError{1}
		}, app.Verdict{Failures: []app.FailedCheck{{Source: "claude", Reason: "session store locked"}}}, "outcome=failed"},
		{"a timeout fails", func(ctx context.Context, _ []byte) (fakeReply, error) {
			<-ctx.Done()
			return fakeReply{exitCode: -1}, ctx.Err()
		}, app.Verdict{Failures: []app.FailedCheck{{Source: "claude", Reason: "timed out after 200ms"}}}, `outcome="timed out"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			exec := replying(map[string]verbReplies{"blanc-plugin-claude": {
				"describe": stdout(`{"check":["item.updated"]}`),
				"check":    tc.reply,
			}})
			set, logs := testSet(exec, Spec{Name: "claude", CheckLimit: 200 * time.Millisecond})
			got := NewChecker(set).Check(context.Background(), retitled("user"))
			if !slices.Equal(got.Refusals, tc.want.Refusals) || !slices.Equal(got.Failures, tc.want.Failures) {
				t.Errorf("verdict = %+v, want %+v", got, tc.want)
			}
			if lines := logs.calls("check"); len(lines) != 1 || !strings.Contains(lines[0], tc.logged) || !strings.Contains(lines[0], "item_id=12 list_id=1 event=item.updated") {
				t.Errorf("check log = %q, want one line with the record and %s", lines, tc.logged)
			}
			summary := logs.lines("change checked")
			if want := fmt.Sprintf("item_id=12 list_id=1 event=item.updated plugins=1 refusals=%d failures=%d", len(tc.want.Refusals), len(tc.want.Failures)); len(summary) != 1 || !strings.Contains(summary[0], "level=DEBUG") || !strings.Contains(summary[0], want) {
				t.Errorf("summary = %q, want one debug line with %s", summary, want)
			}
		})
	}
}

type askedPlugins struct {
	mu    sync.Mutex
	asked []string
}

func (a *askedPlugins) record(name string) func(context.Context, []byte) (fakeReply, error) {
	return func(_ context.Context, stdin []byte) (fakeReply, error) {
		var payload struct {
			Event      string `json:"event"`
			AssigneeID string `json:"assignee_id"`
		}
		if err := json.Unmarshal(stdin, &payload); err != nil {
			return fakeReply{}, fmt.Errorf("decode the check payload %s: %w", stdin, err)
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		a.asked = append(a.asked, strings.TrimSpace(strings.Join([]string{name, payload.Event, payload.AssigneeID}, " ")))
		return fakeReply{}, nil
	}
}

func (a *askedPlugins) sorted() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Sorted(slices.Values(a.asked))
}

func TestChecker_AsksThePluginsThatListAnEventOfTheChange(t *testing.T) {
	status := domain.Status{Key: "review", Name: "Review", Category: domain.CategoryOpen}
	cases := []struct {
		name   string
		events []domain.Event
		asked  []string
	}{
		{"a change of title", retitled("user"), []string{"claude item.updated abc"}},
		{"a change of status, once each, as item.updated", finished("user"), []string{"ci item.updated", "claude item.updated abc"}},
		{"a plugin's own change", finished("plugin:claude"), []string{"ci item.updated"}},
		{"an agent's change to its own item", retitled("claude:abc"), []string{"claude item.updated abc"}},
		{"a status event", []domain.Event{{Name: domain.EventStatusCreated, At: time.Now(), Author: domain.UserAuthor, Status: &status}}, []string{"ci status.created"}},
		{"an event no plugin checks", []domain.Event{{Name: domain.EventStatusDeleted, At: time.Now(), Author: domain.UserAuthor, Status: &status}}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			asked := &askedPlugins{}
			exec := replying(map[string]verbReplies{
				"blanc-plugin-claude": {"describe": stdout(`{"check":["item.updated"]}`), "check": asked.record("claude")},
				"blanc-plugin-ci":     {"describe": stdout(`{"check":["item.status_changed","status.created"]}`), "check": asked.record("ci")},
				"blanc-plugin-notes":  {"describe": stdout(`{"subscribe":["item.updated","item.status_changed","status.created"]}`), "check": asked.record("notes")},
				"blanc-plugin-future": {"describe": stdout(`{"protocol_version":2,"check":["item.updated"]}`), "check": asked.record("future")},
			})
			set, logs := testSet(exec, Spec{Name: "claude"}, Spec{Name: "ci"}, Spec{Name: "notes"}, Spec{Name: "future"}, Spec{Name: "missing"})
			if v := NewChecker(set).Check(context.Background(), tc.events); len(v.Refusals)+len(v.Failures) != 0 {
				t.Fatalf("verdict = %+v", v)
			}
			if got := asked.sorted(); !slices.Equal(got, tc.asked) {
				t.Errorf("asked %q, want %q", got, tc.asked)
			}
			summary := logs.lines("change checked")
			counts := slices.ContainsFunc(summary, func(line string) bool { return strings.Contains(line, fmt.Sprintf("plugins=%d ", len(tc.asked))) })
			if len(summary) != min(len(tc.asked), 1) || len(summary) == 1 && !counts {
				t.Errorf("summary = %q, want one line that counts the %d plugins asked, and none when no plugin is asked", summary, len(tc.asked))
			}
		})
	}
}

func TestChecker_AsksEveryPluginAtOnceAndKeepsEveryRefusalInPluginOrder(t *testing.T) {
	var arrived sync.WaitGroup
	arrived.Add(2)
	refuse := func(reason string) func(context.Context, []byte) (fakeReply, error) {
		return func(ctx context.Context, _ []byte) (fakeReply, error) {
			arrived.Done()
			waited := make(chan struct{})
			go func() {
				arrived.Wait()
				close(waited)
			}()
			select {
			case <-waited:
				return fakeReply{stdout: `{"refuse":"` + reason + `"}`}, nil
			case <-ctx.Done():
				return fakeReply{exitCode: -1}, ctx.Err()
			}
		}
	}
	exec := replying(map[string]verbReplies{
		"blanc-plugin-claude": {"describe": stdout(`{"check":["item.updated"]}`), "check": refuse("Session abc has ended")},
		"blanc-plugin-ci":     {"describe": stdout(`{"check":["item.updated"]}`), "check": refuse("Checks are running")},
	})
	set, _ := testSet(exec, Spec{Name: "ci", CheckLimit: time.Second}, Spec{Name: "claude", CheckLimit: time.Second})
	got := NewChecker(set).Check(context.Background(), retitled("user"))
	want := []app.Refusal{{Source: "ci", Reason: "Checks are running"}, {Source: "claude", Reason: "Session abc has ended"}}
	if !slices.Equal(got.Refusals, want) || len(got.Failures) != 0 {
		t.Errorf("verdict = %+v, want both refusals in the order of the plugins and no failures; a plugin that waits for the other was asked alone", got)
	}
}

type slowlyDescribed struct {
	asked    bool
	deadline time.Duration
}

func (c *slowlyDescribed) set(describe, limit time.Duration) (*Set, *logBuffer) {
	exec := replying(map[string]verbReplies{"blanc-plugin-claude": {
		"describe": func(context.Context, []byte) (fakeReply, error) {
			time.Sleep(describe)
			return fakeReply{stdout: `{"check":["item.updated"]}`}, nil
		},
		"check": func(ctx context.Context, _ []byte) (fakeReply, error) {
			d, _ := ctx.Deadline()
			c.deadline, c.asked = time.Until(d), true
			return fakeReply{}, nil
		},
	}})
	return testSet(exec, Spec{Name: "claude", CheckLimit: limit})
}

func TestChecker_TheCheckTimeoutIncludesDescribing(t *testing.T) {
	c := &slowlyDescribed{}
	set, _ := c.set(150*time.Millisecond, 600*time.Millisecond)
	NewChecker(set).Check(context.Background(), retitled("user"))
	if !c.asked {
		t.Fatal("the plugin was not asked")
	}
	if c.deadline > 500*time.Millisecond {
		t.Errorf("check deadline = %v, want what remains of the 600ms after describing", c.deadline)
	}
}

func TestChecker_APluginDescribedPastTheCheckTimeoutIsNotAsked(t *testing.T) {
	c := &slowlyDescribed{}
	set, logs := c.set(400*time.Millisecond, 100*time.Millisecond)
	defer set.Close()
	NewChecker(set).Check(context.Background(), retitled("user"))
	if c.asked {
		t.Error("asked a plugin whose description came after the check timeout")
	}
	if skipped := logs.lines("plugin call skipped"); len(skipped) != 1 || !strings.Contains(skipped[0], "verb=check") {
		t.Errorf("skip log = %q", skipped)
	}
}

func TestDelivery_NamesTheRecordInTheLog(t *testing.T) {
	item := domain.Item{ID: 12, ListID: 1}
	list := domain.List{ID: 3}
	status := domain.Status{Key: "review"}
	for _, c := range []struct {
		name  string
		event domain.Event
		want  []any
	}{
		{"an item", domain.Event{Name: domain.EventItemUpdated, Item: &item}, []any{"item_id", int64(12), "list_id", int64(1)}},
		{"a list", domain.Event{Name: domain.EventListUpdated, List: &list}, []any{"list_id", int64(3)}},
		{"a status", domain.Event{Name: domain.EventStatusCreated, Status: &status}, []any{"status", "review"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := newDelivery(c.event).recordAttrs(); !slices.Equal(got, c.want) {
				t.Errorf("attrs = %v, want %v", got, c.want)
			}
		})
	}
}

func TestChecker_LimitIsTheLongestCheckTimeoutOfThePluginsThatMayCheck(t *testing.T) {
	describing := make(chan struct{})
	defer close(describing)
	exec := replying(map[string]verbReplies{
		"blanc-plugin-claude": {"describe": stdout(`{"check":["item.updated"]}`)},
		"blanc-plugin-ci":     {"describe": stdout(`{"subscribe":["item.updated"]}`)},
		"blanc-plugin-slow": {"describe": func(context.Context, []byte) (fakeReply, error) {
			<-describing
			return fakeReply{}, nil
		}},
	})
	cases := []struct {
		name  string
		specs []Spec
		want  time.Duration
	}{
		{"only a plugin that lists events counts", []Spec{{Name: "claude", CheckLimit: 7 * time.Second}, {Name: "ci", CheckLimit: 20 * time.Second}, {Name: "missing", CheckLimit: 30 * time.Second}}, 7 * time.Second},
		{"a plugin not described yet counts", []Spec{{Name: "slow", CheckLimit: 9 * time.Second}, {Name: "claude", CheckLimit: 7 * time.Second}}, 9 * time.Second},
		{"no plugin that checks", []Spec{{Name: "ci", CheckLimit: 20 * time.Second}}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			set, _ := testSet(exec, tc.specs...)
			for _, p := range set.found() {
				p.descriptionBy(context.Background(), time.Now().Add(200*time.Millisecond))
			}
			if got := NewChecker(set).Limit(); got != tc.want {
				t.Errorf("limit = %v, want %v", got, tc.want)
			}
		})
	}
}
