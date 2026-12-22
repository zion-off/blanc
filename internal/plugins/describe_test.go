package plugins

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

type describeFixture struct {
	dir   string
	state string
	exec  *fakeExecutor
}

func newDescribeFixture(t *testing.T, reply func(ctx context.Context) (fakeReply, error)) *describeFixture {
	t.Helper()
	f := &describeFixture{dir: t.TempDir(), state: filepath.Join(t.TempDir(), "state", "blanc")}
	f.exec = &fakeExecutor{reply: func(ctx context.Context, _ string, args []string, _ []byte) (fakeReply, error) {
		if args[0] != "describe" {
			return fakeReply{}, nil
		}
		return reply(ctx)
	}}
	if err := os.WriteFile(filepath.Join(f.dir, "blanc-plugin-ci"), []byte("v1"), 0o755); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *describeFixture) plugin(t *testing.T) (*plugin, *logBuffer) {
	t.Helper()
	log, logs := newLog()
	return newSet([]Spec{{Name: "ci"}}, Settings{StateDir: f.state}, log, f.exec, foundAt(f.dir)).plugins[0], logs
}

func (f *describeFixture) describes() int {
	return len(f.exec.verbs(filepath.Join(f.dir, "blanc-plugin-ci")))
}

func answering(stdout string) func(context.Context) (fakeReply, error) {
	return func(context.Context) (fakeReply, error) { return fakeReply{stdout: stdout}, nil }
}

func TestDescribe_ParsesTheAnswerAndCachesItForTheNextProcess(t *testing.T) {
	f := newDescribeFixture(t, answering(`{"protocol_version":1,"version":"0.3.1","subscribe":["list.updated","item.exploded","item.created"],"check":["item.updated","item.vanished","status.created"]}`))
	p, logs := f.plugin(t)
	d := p.description(context.Background())
	if !d.supported() || d.version != "0.3.1" || !slices.Equal(d.subscribe, []string{"list.updated", "item.created"}) || !slices.Equal(d.check, []string{"item.updated", "status.created"}) {
		t.Errorf("description = %+v", d)
	}
	if lines := logs.lines("plugin called"); len(lines) != 1 || !strings.Contains(lines[0], "verb=describe") || !strings.Contains(lines[0], "version=0.3.1") {
		t.Errorf("describe log = %q", lines)
	}
	if !strings.Contains(logs.String(), `msg="plugin subscription ignored: unknown event" component=plugins plugin=ci event=item.exploded`) {
		t.Errorf("unknown event not logged:\n%s", logs)
	}
	if !strings.Contains(logs.String(), `msg="plugin check ignored: unknown event" component=plugins plugin=ci event=item.vanished`) {
		t.Errorf("unknown checked event not logged:\n%s", logs)
	}
	if _, err := os.Stat(filepath.Join(f.state, "plugins.json")); err != nil {
		t.Fatalf("no cache file: %v", err)
	}

	next, _ := f.plugin(t)
	if d := next.description(context.Background()); d.version != "0.3.1" || len(d.subscribe) != 2 || len(d.check) != 2 {
		t.Errorf("cached description = %+v", d)
	}
	if got := f.describes(); got != 1 {
		t.Errorf("described %d times, want once: the second process reads the cache", got)
	}
}

func TestDescribe_AsksAgainWhenTheExecutableChanges(t *testing.T) {
	f := newDescribeFixture(t, answering(`{"version":"1"}`))
	p, _ := f.plugin(t)
	p.description(context.Background())
	path := filepath.Join(f.dir, "blanc-plugin-ci")
	if err := os.WriteFile(path, []byte("version two"), 0o755); err != nil {
		t.Fatal(err)
	}
	next, _ := f.plugin(t)
	next.description(context.Background())
	if got := f.describes(); got != 2 {
		t.Errorf("described %d times, want 2 after the executable changed", got)
	}
}

func TestDescribe_AsksAgainWhenTheExecutableChangesMidProcess(t *testing.T) {
	version := "1"
	f := newDescribeFixture(t, func(context.Context) (fakeReply, error) {
		return fakeReply{stdout: `{"version":"` + version + `","subscribe":["item.created"]}`}, nil
	})
	p, _ := f.plugin(t)
	for range 3 {
		if d := p.description(context.Background()); d.version != "1" {
			t.Fatalf("description = %+v", d)
		}
	}
	version = "2"
	if err := os.WriteFile(filepath.Join(f.dir, "blanc-plugin-ci"), []byte("upgraded"), 0o755); err != nil {
		t.Fatal(err)
	}
	if d, ok := p.known(); ok {
		t.Errorf("known = %+v after the executable changed; the answer belongs to the old executable", d)
	}
	for range 3 {
		if d := p.description(context.Background()); d.version != "2" {
			t.Fatalf("description after the upgrade = %+v", d)
		}
	}
	if got := f.describes(); got != 2 {
		t.Errorf("described %d times, want once per executable version", got)
	}
	if d, ok := p.known(); !ok || d.version != "2" {
		t.Errorf("known = %+v, %v", d, ok)
	}
}

func TestDescribe_FailureIsRememberedUntilTheExecutableChanges(t *testing.T) {
	f := newDescribeFixture(t, func(context.Context) (fakeReply, error) {
		return fakeReply{stderr: "boom", exitCode: 1}, &exitError{1}
	})
	p, logs := f.plugin(t)
	for range 5 {
		if d := p.description(context.Background()); !d.supported() || d.version != "" {
			t.Fatalf("description = %+v", d)
		}
	}
	if got := f.describes(); got != 1 {
		t.Errorf("described %d times; a failed describe is not retried while the executable is unchanged", got)
	}
	if len(logs.lines("plugin call failed")) != 1 {
		t.Errorf("log = %s", logs)
	}
	if err := os.WriteFile(filepath.Join(f.dir, "blanc-plugin-ci"), []byte("fixed build"), 0o755); err != nil {
		t.Fatal(err)
	}
	p.description(context.Background())
	if got := f.describes(); got != 2 {
		t.Errorf("described %d times, want a new describe after the executable changed", got)
	}
}

func TestDescribe_EmptyAnswerIsCachedAndMeansProtocolOne(t *testing.T) {
	f := newDescribeFixture(t, answering(""))
	p, _ := f.plugin(t)
	if d := p.description(context.Background()); !d.supported() || d.version != "" || d.subscribe != nil {
		t.Errorf("description = %+v", d)
	}
	next, _ := f.plugin(t)
	next.description(context.Background())
	if got := f.describes(); got != 1 {
		t.Errorf("described %d times, want 1", got)
	}
}

func TestDescribe_FailureCountsAsEmptyAndIsNotCached(t *testing.T) {
	for name, reply := range map[string]func(context.Context) (fakeReply, error){
		"exit": func(context.Context) (fakeReply, error) {
			return fakeReply{stderr: "unknown verb", exitCode: 2}, &exitError{2}
		},
		"late": func(ctx context.Context) (fakeReply, error) {
			<-ctx.Done()
			return fakeReply{exitCode: -1}, errors.New("signal: killed")
		},
		"garbage": answering("not json"),
	} {
		t.Run(name, func(t *testing.T) {
			f := newDescribeFixture(t, reply)
			p, logs := f.plugin(t)
			if d := p.description(context.Background()); !d.supported() || d.subscribe != nil || !p.ready(context.Background()) {
				t.Errorf("description = %+v; a failed describe is an empty answer", d)
			}
			if len(logs.lines("plugin call failed")) != 1 {
				t.Errorf("failure not logged:\n%s", logs)
			}
			next, _ := f.plugin(t)
			next.description(context.Background())
			if got := f.describes(); got != 2 {
				t.Errorf("described %d times, want 2: a failure is not cached", got)
			}
		})
	}
}

func TestDescribe_HasATwoSecondDeadline(t *testing.T) {
	var left time.Duration
	f := newDescribeFixture(t, func(ctx context.Context) (fakeReply, error) {
		deadline, _ := ctx.Deadline()
		left = time.Until(deadline)
		return fakeReply{}, nil
	})
	p, _ := f.plugin(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p.description(ctx)
	if left <= time.Second || left > describeTimeout {
		t.Errorf("describe had %v left, want about %v", left, describeTimeout)
	}
	if got := f.describes(); got != 1 {
		t.Errorf("a cancelled caller stopped the describe: %d calls", got)
	}
}

func TestDescribe_RunsOnceForConcurrentCallers(t *testing.T) {
	f := newDescribeFixture(t, func(context.Context) (fakeReply, error) {
		time.Sleep(20 * time.Millisecond)
		return fakeReply{stdout: `{"version":"2"}`}, nil
	})
	p, _ := f.plugin(t)
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if d := p.description(context.Background()); d.version != "2" {
				t.Errorf("description = %+v", d)
			}
		})
	}
	wg.Wait()
	if got := f.describes(); got != 1 {
		t.Errorf("described %d times, want once per process", got)
	}
}

func TestDescribe_ACallerThatStopsWaitingLeavesItRunningAndCloseWaitsForIt(t *testing.T) {
	release := make(chan struct{})
	f := newDescribeFixture(t, func(context.Context) (fakeReply, error) {
		<-release
		return fakeReply{stdout: `{"version":"3"}`}, nil
	})
	log, _ := newLog()
	set := newSet([]Spec{{Name: "ci"}}, Settings{StateDir: f.state}, log, f.exec, foundAt(f.dir))
	p := set.plugins[0]
	if _, err := p.descriptionBy(context.Background(), time.Now().Add(20*time.Millisecond)); !errors.Is(err, errNotDescribed) {
		t.Fatalf("descriptionBy = %v, want errNotDescribed while the describe runs", err)
	}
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
	<-closed
	if d, err := p.descriptionBy(context.Background(), time.Now()); err != nil || d.version != "3" {
		t.Errorf("descriptionBy after the describe finished = %+v, %v", d, err)
	}
	if got := f.describes(); got != 1 {
		t.Errorf("described %d times, want once", got)
	}
}

func TestDescribe_UnsupportedProtocolIsNeverRun(t *testing.T) {
	f := newDescribeFixture(t, answering(`{"protocol_version":2,"version":"9"}`))
	for range 2 {
		p, logs := f.plugin(t)
		if p.ready(context.Background()) {
			t.Error("a plugin speaking protocol 2 is ready")
		}
		if lines := logs.lines("plugin not run: protocol version not supported"); len(lines) != 1 || !strings.Contains(lines[0], "protocol_version=2") {
			t.Errorf("log = %s", logs)
		}
	}
	if got := f.describes(); got != 1 {
		t.Errorf("described %d times; an unsupported answer is still a successful one and is cached", got)
	}
}

func TestDescribe_AnotherProtocolVersionIsNotHeldToTheFieldsOfVersionOne(t *testing.T) {
	f := newDescribeFixture(t, answering(`{"protocol_version":2,"subscribe":[{"event":"item.created"}]}`))
	for range 2 {
		p, logs := f.plugin(t)
		if d := p.description(context.Background()); d.protocolVersion != 2 || d.supported() || p.ready(context.Background()) {
			t.Errorf("description = %+v; a version 2 answer is unsupported, whatever its other fields hold", d)
		}
		if len(logs.lines("plugin call failed")) != 0 || len(logs.lines("plugin not run: protocol version not supported")) != 1 {
			t.Errorf("log = %s", logs)
		}
	}
	if got := f.describes(); got != 1 {
		t.Errorf("described %d times; the unsupported answer is cached", got)
	}
}

func TestDescribe_VersionIsInTheLogLineOfLaterCalls(t *testing.T) {
	f := newDescribeFixture(t, answering(`{"version":"0.3.1"}`))
	p, logs := f.plugin(t)
	p.ready(context.Background())
	if err := p.call(context.Background(), exchange{verb: "event", limit: time.Second}); err != nil {
		t.Fatal(err)
	}
	if lines := logs.lines("plugin called"); len(lines) != 2 || !strings.Contains(lines[1], "verb=event version=0.3.1") {
		t.Errorf("log = %q", lines)
	}
}

func TestCache_ToleratesACorruptFileAndReplacesIt(t *testing.T) {
	f := newDescribeFixture(t, answering(`{"version":"1"}`))
	if err := os.MkdirAll(f.state, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.state, "plugins.json"), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	p, logs := f.plugin(t)
	if d := p.description(context.Background()); d.version != "1" {
		t.Errorf("description = %+v", d)
	}
	if !strings.Contains(logs.String(), "plugin cache ignored") {
		t.Errorf("corrupt cache not logged:\n%s", logs)
	}
	next, _ := f.plugin(t)
	next.description(context.Background())
	if got := f.describes(); got != 1 {
		t.Errorf("described %d times; the corrupt file must be replaced by a good one", got)
	}
	entries, _ := os.ReadDir(f.state)
	if len(entries) != 1 {
		t.Errorf("state directory holds %d entries, want only plugins.json", len(entries))
	}
}

func TestCache_WithoutAStateDirectoryDescribesEveryProcess(t *testing.T) {
	f := newDescribeFixture(t, answering(`{"version":"1"}`))
	f.state = ""
	for range 2 {
		p, _ := f.plugin(t)
		p.description(context.Background())
	}
	if got := f.describes(); got != 2 {
		t.Errorf("described %d times, want 2", got)
	}
}

func TestCache_IgnoresAnAnswerStoredInAnotherFormat(t *testing.T) {
	f := newDescribeFixture(t, answering(`{"identify":true}`))
	p, _ := f.plugin(t)
	p.description(context.Background())
	path := filepath.Join(f.state, "plugins.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	old := strings.NewReplacer(`"format":2,`, "", `"identify":true`, "").Replace(string(data))
	if err := os.WriteFile(path, []byte(strings.ReplaceAll(old, `{,`, `{`)), 0o600); err != nil {
		t.Fatal(err)
	}
	next, _ := f.plugin(t)
	if d := next.description(context.Background()); !d.identify {
		t.Errorf("description = %+v", d)
	}
	if got := f.describes(); got != 2 {
		t.Errorf("described %d times, want again after a change of format", got)
	}
}
