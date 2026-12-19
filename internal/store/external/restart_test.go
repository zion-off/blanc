package external_test

import (
	"context"
	"errors"
	"github.com/zion-off/blanc/internal/testsupport"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store/external"
)

func fakeStateDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv(fakeDirEnv, dir)
	return dir
}

func startsOf(t *testing.T, dir string) int {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "starts"))
	if err != nil {
		t.Fatal(err)
	}
	n, _ := strconv.Atoi(strings.TrimSpace(string(raw)))
	return n
}

func requestLog(dir string) []string {
	raw, _ := os.ReadFile(filepath.Join(dir, "requests.log"))
	return strings.Split(strings.TrimSpace(string(raw)), "\n")
}

func countContaining(lines []string, needle string) int {
	n := 0
	for _, l := range lines {
		if strings.Contains(l, needle) {
			n++
		}
	}
	return n
}

func waitForLog(t *testing.T, dir, needle string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if countContaining(requestLog(dir), needle) > 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("backend never logged %q; log:\n%s", needle, strings.Join(requestLog(dir), "\n"))
}

func capturingLogger() (*slog.Logger, *syncBuffer) {
	var buf syncBuffer
	return slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})), &buf
}

func newList(t *testing.T) domain.List {
	t.Helper()
	l, err := domain.NewList("restart", "", domain.UserAuthor, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestRestart_ReadIsRetriedTransparently(t *testing.T) {
	dir := fakeStateDir(t)
	log, logs := capturingLogger()
	st, err := spawnFake(t, "crash-once", external.Config{}, log)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })

	lists, err := st.Lists().All(context.Background())
	if err != nil || len(lists) != 0 {
		t.Fatalf("read across a crash = %v, %v; want it to succeed transparently", lists, err)
	}
	if n := countContaining(requestLog(dir), "lists.all"); n != 2 {
		t.Errorf("lists.all reached the backends %d times, want 2 (the crashed run and the retry)", n)
	}
	if startsOf(t, dir) != 2 {
		t.Errorf("backend started %d times, want 2", startsOf(t, dir))
	}
	for _, want := range []string{"level=WARN", "restarting backend", "attempt=1", "backoff=100ms", "exit status 3", "backend restarted"} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("log is missing %q:\n%s", want, logs.String())
		}
	}
}

func TestRestart_InFlightMutationIsNotRetried(t *testing.T) {
	dir := fakeStateDir(t)
	st, err := spawnFake(t, "crash-once", external.Config{}, discard())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })

	first := newList(t)
	err = st.Lists().Create(context.Background(), &first)
	if !errors.Is(err, external.ErrBackendRestarted) || !errors.Is(err, external.ErrBackendExited) {
		t.Fatalf("mutation in flight: got %v, want ErrBackendRestarted wrapping ErrBackendExited", err)
	}
	if n := countContaining(requestLog(dir), "run2 lists.create"); n != 0 {
		t.Fatalf("the interrupted mutation was silently retried %d times", n)
	}

	second := newList(t)
	if err := st.Lists().Create(context.Background(), &second); err != nil {
		t.Fatalf("explicit retry after restart: %v", err)
	}
	if second.ID != 2 {
		t.Errorf("second create was served by run %d, want run 2", second.ID)
	}
	if n := countContaining(requestLog(dir), "lists.create"); n != 2 {
		t.Errorf("lists.create reached the backends %d times, want exactly 2", n)
	}
}

func TestRestart_CallsDuringRestartWaitBoundedByContext(t *testing.T) {
	fakeStateDir(t)
	st, err := spawnFake(t, "slow-restart", external.Config{}, discard())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })

	l := newList(t)
	if err := st.Lists().Create(context.Background(), &l); !errors.Is(err, external.ErrBackendRestarted) {
		t.Fatalf("got %v, want ErrBackendRestarted", err)
	}

	short, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if _, err := st.Lists().All(short); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("call during restart with a short deadline: got %v, want DeadlineExceeded", err)
	}

	start := time.Now()
	if _, err := st.Lists().All(context.Background()); err != nil {
		t.Fatalf("call waiting for the restart: %v", err)
	}
	if time.Since(start) < 100*time.Millisecond {
		t.Errorf("call returned after %s; it should have waited for the slow restart", time.Since(start))
	}
}

func TestRestart_ExhaustedAttemptsFailPermanently(t *testing.T) {
	dir := fakeStateDir(t)
	log, logs := capturingLogger()
	st, err := spawnFake(t, "crash-then-dead", external.Config{MaxRestarts: 2}, log)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })

	_, err = st.Lists().All(context.Background())
	if !errors.Is(err, external.ErrBackendExited) || errors.Is(err, external.ErrBackendRestarted) {
		t.Fatalf("got %v, want the permanent backend exited error", err)
	}
	if !strings.Contains(err.Error(), "gave up restarting after 2 attempts") || !strings.Contains(err.Error(), "disk on fire") {
		t.Errorf("error should explain the give-up and the original crash: %v", err)
	}

	start := time.Now()
	if _, err := st.Lists().Get(context.Background(), 1); !errors.Is(err, external.ErrBackendExited) || time.Since(start) > time.Second {
		t.Errorf("later calls must fail fast with the permanent error, got %v after %s", err, time.Since(start))
	}
	if got := startsOf(t, dir); got != 3 {
		t.Errorf("backend started %d times, want 3 (original plus two failed restarts)", got)
	}
	for _, want := range []string{"attempt=1", "attempt=2", "backoff=100ms", "backoff=200ms"} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("log is missing %q", want)
		}
	}
}

func TestRestart_DisabledByConfig(t *testing.T) {
	dir := fakeStateDir(t)
	st, err := spawnFake(t, "crash-once", external.Config{MaxRestarts: external.NoRestarts}, discard())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })

	_, err = st.Lists().All(context.Background())
	if !errors.Is(err, external.ErrBackendExited) || errors.Is(err, external.ErrBackendRestarted) {
		t.Fatalf("got %v, want plain ErrBackendExited", err)
	}
	if startsOf(t, dir) != 1 {
		t.Errorf("backend was restarted although restarts are disabled")
	}
}

func TestRestart_CleanShutdownDoesNotRestart(t *testing.T) {
	dir := fakeStateDir(t)
	log, logs := capturingLogger()
	st, err := spawnFake(t, "crash-once", external.Config{}, log)
	if err != nil {
		t.Fatal(err)
	}
	st.Close()
	time.Sleep(400 * time.Millisecond)
	if startsOf(t, dir) != 1 {
		t.Errorf("backend restarted after a clean Close")
	}
	if strings.Contains(logs.String(), "restarting backend") {
		t.Errorf("a clean Close must not log a restart:\n%s", logs.String())
	}
}

func TestRestart_CloseDuringRestartLeavesNoChild(t *testing.T) {
	fakeStateDir(t)
	pidFile := filepath.Join(t.TempDir(), "pid")
	t.Setenv(fakePIDFileEnv, pidFile)
	st, err := spawnFake(t, "slow-restart", external.Config{}, discard())
	if err != nil {
		t.Fatal(err)
	}
	l := newList(t)
	if err := st.Lists().Create(context.Background(), &l); !errors.Is(err, external.ErrBackendRestarted) {
		t.Fatalf("got %v", err)
	}

	start := time.Now()
	st.Close()
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("Close during a restart took %s", took)
	}
	time.Sleep(600 * time.Millisecond)
	raw, _ := os.ReadFile(pidFile)
	pid, _ := strconv.Atoi(string(raw))
	testsupport.AssertProcessGone(t, pid)
}

func TestRestart_SubscriptionIsReestablishedWithResync(t *testing.T) {
	dir := fakeStateDir(t)
	st, err := spawnFake(t, "sub-crash-once", external.Config{}, discard())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })

	sub, err := st.Changes().Subscribe(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	sub.Watch(domain.ChangeScope{ListIDs: []int64{7}})
	waitForLog(t, dir, "run1 changes.watch")

	if _, err := st.Lists().All(context.Background()); err != nil {
		t.Fatalf("read across the crash: %v", err)
	}
	waitForLog(t, dir, "run2 changes.subscribe")
	waitForLog(t, dir, "run2 changes.watch")
	if !strings.Contains(strings.Join(requestLog(dir), "\n"), `"list_ids":[7]`) {
		t.Errorf("scope was not restored; log:\n%s", strings.Join(requestLog(dir), "\n"))
	}

	var resync, event bool
	deadline := time.After(10 * time.Second)
	for !(resync && event) {
		select {
		case c, ok := <-sub.Changes():
			if !ok {
				t.Fatal("subscription closed during a successful restart")
			}
			resync = resync || c.Op == domain.OpResync
			event = event || (c.Entity == domain.EntityItem && c.ListID == 7)
		case <-deadline:
			t.Fatalf("after restart got resync=%v event=%v, want both", resync, event)
		}
	}
}

func TestRestart_SubscriptionsCloseWhenRestartsAreExhausted(t *testing.T) {
	fakeStateDir(t)
	st, err := spawnFake(t, "sub-crash-then-dead", external.Config{MaxRestarts: 2}, discard())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	sub, err := st.Changes().Subscribe(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Lists().All(context.Background()); !errors.Is(err, external.ErrBackendExited) {
		t.Fatalf("got %v", err)
	}
	select {
	case _, ok := <-sub.Changes():
		if ok {
			t.Error("unexpected change on a dead subscription")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("subscription still open after restarts were exhausted")
	}
}
