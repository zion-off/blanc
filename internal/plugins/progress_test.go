package plugins

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/testsupport"
)

type releasingListener struct {
	dir  string
	mu   sync.Mutex
	seen []app.Report
}

func (l *releasingListener) hear(r app.Report) {
	l.mu.Lock()
	l.seen = append(l.seen, r)
	l.mu.Unlock()
	os.WriteFile(filepath.Join(l.dir, r.Text), nil, 0o600)
}

func (l *releasingListener) heard() []app.Report {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.seen)
}

func TestCalls_PassEachReportToTheListenerWhileThePluginRuns(t *testing.T) {
	testsupport.RequirePOSIX(t)
	subject := app.ItemSubject(domain.Item{ID: 1, Title: "Write the report", Assignee: "ci:abc"})
	cases := []struct {
		verb string
		call func(ctx context.Context, set *Set) error
	}{
		{"suggest", func(ctx context.Context, set *Set) error {
			for range NewSuggester(set).Suggest(ctx, subject, "") {
			}
			return nil
		}},
		{"actions", func(ctx context.Context, set *Set) error {
			_, err := NewActions(set).Actions(ctx, subject)
			return err
		}},
		{"run", func(ctx context.Context, set *Set) error {
			_, err := NewActions(set).Run(ctx, subject, app.Action{Source: "ci", ID: "go", Label: "Go"}, "")
			return err
		}},
		{"check", func(ctx context.Context, set *Set) error {
			NewChecker(set).Check(ctx, []domain.Event{{Name: domain.EventItemUpdated, Author: domain.UserAuthor, Item: subject.Item, PreviousItem: subject.Item}})
			return nil
		}},
	}
	for _, tc := range cases {
		t.Run(tc.verb, func(t *testing.T) {
			release := t.TempDir()
			t.Setenv("RELEASE", release)
			path := testsupport.InstallPlugin(t, t.TempDir(), "ci", testsupport.ReportingPlugin)
			log, logs := newLog()
			set := newSet([]Spec{{Name: "ci", Timeout: 5 * time.Second, MenuLimit: 5 * time.Second, CheckLimit: 5 * time.Second}}, Settings{}, log, processExecutor{}, func(string) (string, error) { return path, nil })
			listener := &releasingListener{dir: release}
			if err := tc.call(app.WithProgress(context.Background(), listener.hear), set); err != nil {
				t.Fatalf("%s failed: %v; a report that waits for the plugin to exit never releases it", tc.verb, err)
			}
			want := []app.Report{{Source: "ci", Text: tc.verb + " one"}, {Source: "ci", Text: tc.verb + " two"}}
			if got := listener.heard(); !slices.Equal(got, want) {
				t.Errorf("listener heard %+v, want %+v", got, want)
			}
			if described := logs.lines("plugin reported progress"); !slices.ContainsFunc(described, func(line string) bool { return strings.Contains(line, "verb=describe") }) {
				t.Fatalf("describe did not report during the call, so the test cannot show it stays in the log: %s", logs)
			}
		})
	}
}

func TestRouter_KeepsTheReportsOfAnEventInTheLog(t *testing.T) {
	exec := &fakeExecutor{reply: func(_ context.Context, _ string, args []string, _ []byte) (fakeReply, error) {
		if args[0] == "event" {
			return fakeReply{stdout: `{"progress":"Telling the session"}`}, nil
		}
		return fakeReply{}, nil
	}}
	log, logs := newLog()
	set := newSet([]Spec{{Name: "ci"}}, Settings{}, log, exec, foundAt("/p"))
	router := NewRouter(set)
	var heard []app.Report
	ctx := app.WithProgress(context.Background(), func(r app.Report) { heard = append(heard, r) })
	item := domain.Item{ID: 1, Title: "Write the report", Assignee: "ci:abc"}
	router.Publish(ctx, domain.Event{Name: domain.EventItemUpdated, Author: domain.UserAuthor, Item: &item, PreviousItem: &domain.Item{ID: 1}})
	router.Close()
	if lines := logs.lines("plugin reported progress"); len(lines) != 1 || !strings.Contains(lines[0], "verb=event") {
		t.Fatalf("the event's report is not in the log: %s", logs)
	}
	if len(heard) != 0 {
		t.Errorf("the listener heard %+v; nobody waits for an event", heard)
	}
}
