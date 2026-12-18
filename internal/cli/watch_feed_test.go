package cli_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/cli"
	"github.com/zion-off/blanc/internal/domain"
)

type scriptedFeed struct {
	changes []domain.Change
	endsOn  func(ctx context.Context, sub *scriptedSubscription)
}

func (f scriptedFeed) Subscribe(ctx context.Context) (app.Subscription, error) {
	sub := &scriptedSubscription{out: make(chan domain.Change, len(f.changes))}
	for _, c := range f.changes {
		sub.out <- c
	}
	f.endsOn(ctx, sub)
	return sub, nil
}

func feedDies(_ context.Context, sub *scriptedSubscription) { sub.Close() }

func feedClosedByInterrupt(ctx context.Context, sub *scriptedSubscription) {
	<-ctx.Done()
	sub.Close()
}

type scriptedSubscription struct {
	out  chan domain.Change
	once sync.Once
}

func (s *scriptedSubscription) Changes() <-chan domain.Change { return s.out }
func (s *scriptedSubscription) Watch(domain.ChangeScope)      {}
func (s *scriptedSubscription) Close() error {
	s.once.Do(func() { close(s.out) })
	return nil
}

type feedOpener struct {
	feed app.ChangeFeed
	log  *syncBuffer
}

func (o feedOpener) Open(context.Context, cli.OpenRequest) (cli.Runtime, io.Closer, error) {
	log := slog.New(slog.NewTextHandler(o.log, nil))
	return cli.Runtime{Services: &app.Services{Changes: o.feed}, Log: log}, io.NopCloser(nil), nil
}

type feedRun struct {
	code           int
	stdout, stderr string
	log            string
}

func runWatch(ctx context.Context, feed app.ChangeFeed, tty bool, args ...string) feedRun {
	out, errOut, log := &syncBuffer{}, &syncBuffer{}, &syncBuffer{}
	opener := feedOpener{feed: feed, log: log}
	deps := cli.Deps{
		Env:      cli.Env{Stdin: strings.NewReader(""), Stdout: out, Stderr: errOut, StdoutTTY: tty, Getenv: func(string) string { return "" }},
		Opener:   opener,
		Registry: cli.DefaultRegistry(),
		Version:  "1.2.3",
	}
	code := cli.Run(ctx, deps, append([]string{"watch"}, args...))
	return feedRun{code: code, stdout: out.String(), stderr: errOut.String(), log: log.String()}
}

var sampleChange = domain.Change{Entity: domain.EntityItem, Op: domain.OpCreated, ListID: 1, Ref: "7"}

func TestWatchFailsWhenTheChangeFeedDies(t *testing.T) {
	got := runWatch(context.Background(), scriptedFeed{changes: []domain.Change{sampleChange}, endsOn: feedDies}, false)
	if got.code != cli.ExitFailure {
		t.Errorf("exit = %d, want %d", got.code, cli.ExitFailure)
	}
	if got.stdout != "item\tcreated\t1\t7\n" {
		t.Errorf("stdout = %q", got.stdout)
	}
	if strings.Count(got.stderr, "\n") != 1 || !strings.HasPrefix(got.stderr, "blanc: watch: ") {
		t.Errorf("stderr = %q, want one line", got.stderr)
	}
	if !strings.Contains(got.log, "change feed closed") {
		t.Errorf("log = %q", got.log)
	}
}

func TestWatchInterruptIsNotReportedAsAFeedFailure(t *testing.T) {
	for range 50 {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		got := runWatch(ctx, scriptedFeed{endsOn: feedClosedByInterrupt}, false)
		if got.code != cli.ExitInterrupted || got.stderr != "" {
			t.Fatalf("exit = %d, stderr = %q; want %d and nothing on stderr", got.code, got.stderr, cli.ExitInterrupted)
		}
	}
}

func TestWatchJSONIsOneObjectPerLineOnATerminal(t *testing.T) {
	changes := []domain.Change{sampleChange, {Entity: domain.EntityList, Op: domain.OpUpdated, ListID: 1, Ref: "1"}}
	got := runWatch(context.Background(), scriptedFeed{changes: changes, endsOn: feedDies}, true, "--json")
	lines := strings.Split(strings.TrimSuffix(got.stdout, "\n"), "\n")
	if len(lines) != len(changes) {
		t.Fatalf("stdout = %q, want %d lines", got.stdout, len(changes))
	}
	for _, line := range lines {
		var change map[string]any
		if err := json.Unmarshal([]byte(line), &change); err != nil {
			t.Errorf("line %q is not a JSON object: %v", line, err)
		}
	}
}

func TestOtherJSONStaysIndentedOnATerminal(t *testing.T) {
	h := newHarness(t).terminal()
	h.must("list", "add", "Work")
	if out := h.must("list", "ls", "--json"); !strings.Contains(out, "\n    \"name\": \"Work\"") {
		t.Errorf("list ls --json on a terminal = %q", out)
	}
}
