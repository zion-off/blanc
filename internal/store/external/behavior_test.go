package external_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store"
	"github.com/zion-off/blanc/internal/store/external"
	"github.com/zion-off/blanc/internal/store/external/wire"
	"github.com/zion-off/blanc/internal/store/sqlite"
	"github.com/zion-off/blanc/internal/testsupport"
	"github.com/zion-off/blanc/internal/xdg"
)

type syncBuffer struct {
	mu  sync.Mutex
	buf strings.Builder
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func spawnFake(t *testing.T, mode string, cfg external.Config, log *slog.Logger) (*external.Store, error) {
	t.Helper()
	t.Setenv(fakeModeEnv, mode)
	return external.Spawn(context.Background(), os.Args[0], cfg, log)
}

func TestHandshake_VersionMismatch(t *testing.T) {
	_, err := spawnFake(t, "bad-version", external.Config{}, discard())
	if err == nil || !strings.Contains(err.Error(), "protocol version 99") {
		t.Fatalf("got %v, want a protocol version mismatch error", err)
	}
}

func TestHandshake_SendsTheConfiguredBuiltinStatuses(t *testing.T) {
	builtins := []domain.Status{{Key: "triage", Name: "Triage", Category: domain.CategoryOpen, Builtin: true}, {Key: "finished", Name: "Finished", Category: domain.CategoryClosed, Builtin: true, Position: 1}}
	st, err := spawnFake(t, "echo-builtins", external.Config{Builtins: builtins}, discard())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if name := st.Name(); name != "triage,finished" {
		t.Errorf("backend received built-in statuses %q, want triage,finished", name)
	}
}

func TestAMissingMethodIsNamed(t *testing.T) {
	st, err := spawnFake(t, "ok", external.Config{}, discard())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_, err = st.Items().ByLists(context.Background(), domain.ListsOf(1), domain.ItemFilter{})
	if !strings.Contains(err.Error(), "does not implement") || !strings.Contains(err.Error(), wire.MethodItemsByLists) {
		t.Errorf("got %v, want a missing method naming %s", err, wire.MethodItemsByLists)
	}
}

func TestAReplyShortOfTheRequestIsAProtocolError(t *testing.T) {
	st, err := spawnFake(t, "short-replies", external.Config{}, discard())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	draft, _ := domain.NewItem(1, domain.ItemDraft{Title: "task"}, domain.UserAuthor, time.Now())
	_, createErr := st.Items().Create(ctx, 1, domain.PlaceBottom(), []domain.ItemInput{draft.Input()})
	draft.ID = 5
	_, updateErr := st.Items().Update(ctx, []domain.ItemUpdate{{Item: draft, ReadAt: draft.UpdatedAt}})
	_, fewerErr := st.Items().ByLists(ctx, domain.ListsOf(1, 2, 1, 3), domain.ItemFilter{})
	_, otherErr := st.Items().ByLists(ctx, domain.ListsOf(1), domain.ItemFilter{})
	for name, err := range map[string]error{
		"items.create with no items":       createErr,
		"items.update with no items":       updateErr,
		"items.by_lists with fewer lists":  fewerErr,
		"items.by_lists with another list": otherErr,
	} {
		if err == nil || !strings.Contains(err.Error(), "protocol") || errors.Is(err, domain.ErrInvalid) || errors.Is(err, domain.ErrNotFound) {
			t.Errorf("%s: got %v, want an internal protocol error", name, err)
		}
	}
	if lists, err := st.Items().ByLists(ctx, domain.ListsOf(2, 2), domain.ItemFilter{}); err != nil || len(lists) != 1 {
		t.Errorf("items.by_lists with one entry per distinct id = %+v, %v; want it accepted", lists, err)
	}
}

func TestHandshake_Timeout(t *testing.T) {
	start := time.Now()
	_, err := spawnFake(t, "silent", external.Config{HandshakeTimeout: 200 * time.Millisecond}, discard())
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("got %v, want a handshake timeout", err)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("handshake failure took %s; the silent child should be killed promptly", took)
	}
}

func TestHandshake_UnstartableCommand(t *testing.T) {
	_, err := external.Spawn(context.Background(), filepath.Join(t.TempDir(), "missing"), external.Config{}, discard())
	if err == nil || !strings.Contains(err.Error(), "start backend") {
		t.Fatalf("got %v, want a start failure", err)
	}
}

func TestBackendCrashMidCall(t *testing.T) {
	st, err := spawnFake(t, "crash", external.Config{MaxRestarts: external.NoRestarts}, discard())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })

	_, err = st.Lists().All(context.Background())
	if !errors.Is(err, external.ErrBackendExited) {
		t.Fatalf("got %v, want ErrBackendExited", err)
	}
	for _, want := range []string{"exit status 3", "disk on fire"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q should mention %q", err, want)
		}
	}

	start := time.Now()
	_, err = st.Lists().Get(context.Background(), 1)
	if !errors.Is(err, external.ErrBackendExited) || time.Since(start) > time.Second {
		t.Errorf("later calls must fail fast with the same error, got %v after %s", err, time.Since(start))
	}
}

func TestCloseKillsHungChild(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pid")
	t.Setenv(fakePIDFileEnv, pidFile)
	st, err := spawnFake(t, "hang", external.Config{ShutdownGrace: 200 * time.Millisecond}, discard())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, _ := strconv.Atoi(string(raw))

	start := time.Now()
	st.Close()
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("Close took %s with a 200ms grace", took)
	}
	testsupport.AssertProcessGone(t, pid)
	if _, err := st.Lists().All(context.Background()); !errors.Is(err, external.ErrClosed) {
		t.Errorf("call after Close = %v, want ErrClosed", err)
	}
	st.Close()
}

func TestCloseKillsBackendThatStoppedReading(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pid")
	t.Setenv(fakePIDFileEnv, pidFile)
	st, err := spawnFake(t, "deaf", external.Config{ShutdownGrace: 200 * time.Millisecond, RequestTimeout: 100 * time.Millisecond}, discard())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, _ := strconv.Atoi(string(raw))

	notes := strings.Repeat("\U0001F600", domain.MaxNotesLen)
	readAt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	var stuck chan error
	for i := 1; i <= 64 && stuck == nil; i++ {
		res := make(chan error, 1)
		go func() {
			_, err := st.Items().Update(context.Background(), []domain.ItemUpdate{{Item: domain.Item{ID: int64(i), ListID: 1, Title: "t", Notes: notes, Status: "todo"}, ReadAt: readAt}})
			res <- err
		}()
		select {
		case <-res:
		case <-time.After(time.Second):
			stuck = res
		}
	}
	if stuck == nil {
		t.Fatal("standard input never filled up")
	}

	closed := make(chan struct{})
	go func() {
		st.Close()
		close(closed)
	}()
	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		if p, err := os.FindProcess(pid); err == nil {
			p.Kill()
		}
		t.Fatal("Close did not return within 3s with a 200ms grace")
	}
	testsupport.AssertProcessGone(t, pid)
	select {
	case err := <-stuck:
		if err == nil {
			t.Error("update blocked on a full pipe succeeded")
		}
	case <-time.After(3 * time.Second):
		t.Error("update blocked on a full pipe never returned after Close")
	}
}

func TestCloseDoesNotWaitForAShutdownReply(t *testing.T) {
	for _, tc := range []struct{ name, mode string }{
		{"backend exits on end of input without replying", "mute-shutdown"},
		{"backend replies and exits", "replying"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GORACE", "atexit_sleep_ms=0")
			st, err := spawnFake(t, tc.mode, external.Config{}, discard())
			if err != nil {
				t.Fatal(err)
			}
			start := time.Now()
			st.Close()
			if took := time.Since(start); took > time.Second {
				t.Errorf("Close took %s", took)
			}
			if _, err := st.Lists().All(context.Background()); !errors.Is(err, external.ErrClosed) {
				t.Errorf("call after Close = %v, want ErrClosed", err)
			}
		})
	}
}

func TestCallContextCancellationAbandonsRequest(t *testing.T) {
	st, err := spawnFake(t, "hang", external.Config{ShutdownGrace: 100 * time.Millisecond}, discard())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	if _, err := st.Lists().All(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v, want DeadlineExceeded", err)
	}
}

func TestStderrIsForwardedToLog(t *testing.T) {
	var buf syncBuffer
	log := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	st, err := spawnFake(t, "stderr", external.Config{}, log)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Lists().All(context.Background()); err != nil {
		t.Fatal(err)
	}
	st.Close()

	logs := buf.String()
	for _, want := range []string{"backend_stderr=", "first diagnostic line", "second diagnostic line", "backend started", "backend handshake complete"} {
		if !strings.Contains(logs, want) {
			t.Errorf("log output is missing %q:\n%s", want, logs)
		}
	}
}

func TestErrorKindsSurviveTheProcessBoundary(t *testing.T) {
	st, err := spawnFake(t, "errors", external.Config{}, discard())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })

	cases := []struct {
		id      int64
		is      error
		message string
	}{
		{1, domain.ErrNotFound, "fake message for not_found"},
		{2, domain.ErrAlreadyExists, "fake message for already_exists"},
		{3, domain.ErrInvalid, "fake message for invalid"},
		{4, domain.ErrInUse, "fake message for in_use"},
	}
	for _, tc := range cases {
		_, err := st.Lists().Get(context.Background(), tc.id)
		if !errors.Is(err, tc.is) || err.Error() != tc.message {
			t.Errorf("id %d: got %v, want %v with message %q", tc.id, err, tc.is, tc.message)
		}
	}

	_, err = st.Lists().Get(context.Background(), 5)
	if err == nil || errors.Is(err, domain.ErrNotFound) || errors.Is(err, domain.ErrInvalid) {
		t.Errorf("internal errors must not look like domain errors: %v", err)
	}
	_, err = st.Lists().Get(context.Background(), 6)
	if err == nil || !strings.Contains(err.Error(), "protocol error") || errors.Is(err, domain.ErrInvalid) {
		t.Errorf("protocol faults must be reported as such: %v", err)
	}
}

func TestChangesUnsupportedIsReported(t *testing.T) {
	st, err := spawnFake(t, "ok", external.Config{}, discard())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if _, err := st.Changes().Subscribe(context.Background()); err == nil || !strings.Contains(err.Error(), "does not support") {
		t.Errorf("got %v, want an unsupported error", err)
	}
}

func TestFactoryForwardsOptionsExceptCommand(t *testing.T) {
	t.Setenv(fakeModeEnv, "echo-options")
	st, err := external.Factory(os.Args[0])(context.Background(), store.Spec{Options: store.Options{"command": "ignored", "path": "/x", "host": "h"}}, discard())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if name := st.(*external.Store).Name(); name != "host=h,path=/x" {
		t.Errorf("backend received options %q, want host=h,path=/x", name)
	}
}

func TestConcurrentCalls(t *testing.T) {
	path := filepath.Join(t.TempDir(), "blanc.db")
	tr := newPipeTransport(sqlite.Factory(xdg.System()))
	st, err := external.Connect(context.Background(), tr, external.Config{Options: store.Options{"path": path}, Builtins: domain.BuiltinStatuses()}, discard())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })

	ctx := context.Background()
	list, _ := domain.NewList("busy", "", domain.UserAuthor, time.Now())
	if err := st.Lists().Create(ctx, &list); err != nil {
		t.Fatal(err)
	}

	const workers, perWorker = 8, 25
	var wg sync.WaitGroup
	errs := make(chan error, workers*perWorker)
	for w := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range perWorker {
				item, err := domain.NewItem(list.ID, domain.ItemDraft{Title: fmt.Sprintf("w%d-%d", w, i)}, domain.UserAuthor, time.Now())
				if err != nil {
					errs <- err
					continue
				}
				written, err := st.Items().Create(ctx, list.ID, domain.PlaceBottom(), []domain.ItemInput{item.Input()})
				if err != nil {
					errs <- err
					continue
				}
				id := written.Items[0].ID
				got, err := st.Items().Get(ctx, []int64{id})
				if err != nil || len(got) != 1 || got[0].Title != item.Title {
					errs <- fmt.Errorf("get %d = %+v, %v", id, got, err)
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	lists, err := st.Items().ByLists(ctx, domain.ListsOf(list.ID), domain.ItemFilter{})
	if err != nil || len(lists[0].Items) != workers*perWorker {
		t.Errorf("stored %+v, %v; want %d items", lists, err, workers*perWorker)
	}
	ranks := map[string]bool{}
	for _, it := range lists[0].Items {
		if ranks[it.Rank] {
			t.Errorf("concurrent creates gave two items rank %q", it.Rank)
		}
		ranks[it.Rank] = true
	}
}

func TestResolver(t *testing.T) {
	found := map[string]string{"blanc-store-pg": "/usr/bin/blanc-store-pg", "mycmd": "/opt/mycmd"}
	lookPath := func(name string) (string, error) {
		if p, ok := found[name]; ok {
			return p, nil
		}
		return "", fmt.Errorf("%s: not found", name)
	}
	resolve := external.Resolver(lookPath)

	if f, err := resolve("pg", store.Options{}); err != nil || f == nil {
		t.Errorf("PATH discovery: %v", err)
	}
	if f, err := resolve("anything", store.Options{"command": "mycmd"}); err != nil || f == nil {
		t.Errorf("command option: %v", err)
	}

	_, err := resolve("x", store.Options{})
	want := `unknown backend "x": not built in and "blanc-store-x" was not found on PATH; install it or set store.x.command (BLANC_STORE_COMMAND)`
	if err == nil || err.Error() != want || !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("not found: got %v, want %q", err, want)
	}

	_, err = resolve("x", store.Options{"command": "nope"})
	if err == nil || !strings.Contains(err.Error(), `command "nope"`) || !strings.Contains(err.Error(), "store.x.command") {
		t.Errorf("bad command option: got %v", err)
	}
}

func TestResolver_RejectsBackendNamesThatAreNotBareNames(t *testing.T) {
	var looked []string
	resolve := external.Resolver(func(name string) (string, error) {
		looked = append(looked, name)
		return "/usr/bin/" + name, nil
	})

	for _, backend := range []string{`x/payload`, `x\payload`, `/tmp/payload`, `../payload`, `.`, `..`} {
		f, err := resolve(backend, store.Options{})
		if f != nil || !errors.Is(err, domain.ErrInvalid) || !strings.Contains(err.Error(), "not a bare name") {
			t.Errorf("%s: factory %v, err %v; want an Invalid error saying it is not a bare name", backend, f != nil, err)
		}
	}
	if len(looked) != 0 {
		t.Errorf("looked up %q; a rejected name must never reach the program lookup", looked)
	}

	if f, err := resolve("pg", store.Options{}); err != nil || f == nil || !slices.Equal(looked, []string{"blanc-store-pg"}) {
		t.Errorf("bare name: factory %v, err %v, looked up %q", f != nil, err, looked)
	}
	if f, err := resolve("x/y", store.Options{"command": "mycmd"}); err != nil || f == nil {
		t.Errorf("explicit command keeps any backend label: %v", err)
	}
}

func TestRegistryDiscoversBackendOnPath(t *testing.T) {
	dir := t.TempDir()
	if err := os.Symlink(backendBinary, filepath.Join(dir, "blanc-store-discovered")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	registry := store.NewRegistry()
	registry.Fallback(external.Resolver(exec.LookPath))
	opts := store.Options{"path": filepath.Join(t.TempDir(), "blanc.db")}

	st, err := registry.Open(context.Background(), "discovered", store.Spec{Options: opts, Builtins: domain.BuiltinStatuses()}, discard())
	if err != nil {
		t.Fatalf("open discovered backend: %v", err)
	}
	list, _ := domain.NewList("via path", "", domain.UserAuthor, time.Now())
	if err := st.Lists().Create(context.Background(), &list); err != nil || list.ID == 0 {
		t.Errorf("create through discovered backend: %v", err)
	}
	st.Close()

	withCommand := store.Options{"path": opts["path"], "command": backendBinary}
	st, err = registry.Open(context.Background(), "whatever", store.Spec{Options: withCommand, Builtins: domain.BuiltinStatuses()}, discard())
	if err != nil {
		t.Fatalf("open with explicit command: %v", err)
	}
	if lists, err := st.Lists().All(context.Background()); err != nil || len(lists) != 1 {
		t.Errorf("explicit command sees %d lists, %v; want the list created earlier", len(lists), err)
	}
	st.Close()

	if _, err := registry.Open(context.Background(), "missing", store.Spec{Options: opts}, discard()); err == nil || !strings.Contains(err.Error(), "blanc-store-missing") {
		t.Errorf("missing backend: got %v", err)
	}
}
