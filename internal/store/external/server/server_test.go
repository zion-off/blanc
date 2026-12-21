package server_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store"
	"github.com/zion-off/blanc/internal/store/external/server"
	"github.com/zion-off/blanc/internal/store/external/wire"
	"github.com/zion-off/blanc/internal/store/sqlite"
	"github.com/zion-off/blanc/internal/xdg"
)

type closeSpy struct {
	app.Store
	closed atomic.Bool
}

func (c *closeSpy) Close() error {
	c.closed.Store(true)
	return c.Store.Close()
}

type harness struct {
	t      *testing.T
	in     *io.PipeWriter
	out    *bufio.Reader
	done   chan error
	spy    *closeSpy
	spec   store.Spec
	nextID int
	// held keeps the messages that arrived while call waited for its
	// reply, for read to return first.
	held []wire.Message
}

func start(t *testing.T) *harness {
	t.Helper()
	return startWrapped(t, func(st app.Store) app.Store { return st })
}

func startWrapped(t *testing.T, wrap func(app.Store) app.Store) *harness {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := &harness{t: t, done: make(chan error, 1)}
	open := func(ctx context.Context, spec store.Spec, l *slog.Logger) (app.Store, error) {
		h.spec = spec
		st, err := sqlite.Factory(xdg.System())(ctx, spec, l)
		if err != nil {
			return nil, err
		}
		h.spy = &closeSpy{Store: wrap(st)}
		return h.spy, nil
	}
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	h.in, h.out = inW, bufio.NewReader(outR)
	go func() {
		err := server.Serve(context.Background(), inR, outW, open, log)
		outW.Close()
		h.done <- err
	}()
	t.Cleanup(func() { inW.Close() })
	return h
}

func (h *harness) sendRaw(line string) {
	h.t.Helper()
	if _, err := io.WriteString(h.in, line+"\n"); err != nil {
		h.t.Fatal(err)
	}
}

// read returns the next message the server sent, notifications included.
func (h *harness) read() wire.Message {
	h.t.Helper()
	if len(h.held) > 0 {
		msg := h.held[0]
		h.held = h.held[1:]
		return msg
	}
	return h.readLine()
}

func (h *harness) readLine() wire.Message {
	h.t.Helper()
	type result struct {
		line []byte
		err  error
	}
	ch := make(chan result, 1)
	go func() { l, err := h.out.ReadBytes('\n'); ch <- result{l, err} }()
	select {
	case r := <-ch:
		if r.err != nil {
			h.t.Fatalf("read: %v", r.err)
		}
		msg, err := wire.Decode(r.line)
		if err != nil {
			h.t.Fatalf("decode %q: %v", r.line, err)
		}
		return msg
	case <-time.After(10 * time.Second):
		h.t.Fatal("timed out waiting for a message")
		return wire.Message{}
	}
}

// call sends a request and returns the reply to it. Messages that arrive
// before the reply, such as change notifications, are held for read.
func (h *harness) call(method string, params any) wire.Message {
	h.t.Helper()
	h.nextID++
	req, err := wire.NewRequest(int64(h.nextID), method, params)
	if err != nil {
		h.t.Fatal(err)
	}
	line, _ := wire.Encode(req)
	h.sendRaw(string(line[:len(line)-1]))
	id := strconv.Itoa(h.nextID)
	for {
		msg := h.readLine()
		if msg.IsResponse() && string(msg.ID) == id {
			return msg
		}
		h.held = append(h.held, msg)
	}
}

func (h *harness) initialize() {
	h.t.Helper()
	path := filepath.Join(h.t.TempDir(), "blanc.db")
	res := h.call(wire.MethodInitialize, wire.InitializeParams{
		ProtocolVersion: wire.ProtocolVersion,
		Client:          wire.ClientInfo{Name: "test"},
		Options:         map[string]string{"path": path},
		BuiltinStatuses: wire.StatusesFromDomain(domain.BuiltinStatuses()),
	})
	if res.Error != nil {
		h.t.Fatalf("initialize: %v", res.Error)
	}
}

func wantError(t *testing.T, msg wire.Message, code int, kind string) {
	t.Helper()
	if msg.Error == nil {
		t.Fatalf("want error %d, got result %s", code, msg.Result)
	}
	if msg.Error.Code != code {
		t.Errorf("code = %d (%s), want %d", msg.Error.Code, msg.Error.Message, code)
	}
	if kind != "" && (msg.Error.Data == nil || msg.Error.Data.Kind != kind) {
		t.Errorf("kind = %+v, want %s", msg.Error.Data, kind)
	}
}

func TestRequestBeforeInitialize(t *testing.T) {
	h := start(t)
	wantError(t, h.call(wire.MethodListsAll, nil), wire.CodeNotInitialized, "")
}

func TestMalformedLine(t *testing.T) {
	h := start(t)
	h.sendRaw("{not json")
	msg := h.read()
	wantError(t, msg, wire.CodeParse, "")
	if string(msg.ID) != "null" {
		t.Errorf("id = %s, want null", msg.ID)
	}
}

func TestUnknownMethodAndBadParams(t *testing.T) {
	h := start(t)
	h.initialize()
	wantError(t, h.call("nope.nothing", nil), wire.CodeMethodNotFound, "")
	h.nextID++
	h.sendRaw(`{"jsonrpc":"2.0","id":99,"method":"lists.get","params":"not an object"}`)
	wantError(t, h.read(), wire.CodeInvalidParams, "")
}

func TestInitializeRules(t *testing.T) {
	h := start(t)
	bad := h.call(wire.MethodInitialize, wire.InitializeParams{ProtocolVersion: 42})
	wantError(t, bad, wire.CodeServer, wire.KindInvalid)

	h.initialize()
	again := h.call(wire.MethodInitialize, wire.InitializeParams{ProtocolVersion: wire.ProtocolVersion})
	wantError(t, again, wire.CodeInvalidRequest, "")
}

func TestOpenFailureIsReported(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	go server.Serve(context.Background(), inR, outW, func(context.Context, store.Spec, *slog.Logger) (app.Store, error) {
		return nil, io.ErrUnexpectedEOF
	}, log)
	h := &harness{t: t, in: inW, out: bufio.NewReader(outR)}
	t.Cleanup(func() { inW.Close(); outR.Close() })
	wantError(t, h.call(wire.MethodInitialize, wire.InitializeParams{ProtocolVersion: wire.ProtocolVersion}), wire.CodeServer, wire.KindInternal)
}

func TestDomainErrorsCarryKinds(t *testing.T) {
	h := start(t)
	h.initialize()
	wantError(t, h.call(wire.MethodListsGet, wire.IDParams{ID: 404}), wire.CodeServer, wire.KindNotFound)
	wantError(t, h.call(wire.MethodStatusesDelete, wire.KeyParams{Key: "ghost"}), wire.CodeServer, wire.KindNotFound)
}

func TestSubscriptionRules(t *testing.T) {
	h := start(t)
	h.initialize()
	wantError(t, h.call(wire.MethodChangesWatch, wire.WatchParams{SubscriptionID: "nope"}), wire.CodeServer, wire.KindNotFound)
	wantError(t, h.call(wire.MethodChangesSubscribe, wire.SubscribeParams{}), wire.CodeServer, wire.KindInvalid)
	if res := h.call(wire.MethodChangesSubscribe, wire.SubscribeParams{SubscriptionID: "s1"}); res.Error != nil {
		t.Fatalf("subscribe: %v", res.Error)
	}
	wantError(t, h.call(wire.MethodChangesSubscribe, wire.SubscribeParams{SubscriptionID: "s1"}), wire.CodeServer, wire.KindAlreadyExists)
	if res := h.call(wire.MethodChangesUnsubscribe, wire.UnsubscribeParams{SubscriptionID: "s1"}); res.Error != nil {
		t.Fatalf("unsubscribe: %v", res.Error)
	}
}

func TestShutdownClosesStoreAndReturns(t *testing.T) {
	h := start(t)
	h.initialize()
	res := h.call(wire.MethodShutdown, nil)
	if res.Error != nil || string(res.Result) != "null" {
		t.Fatalf("shutdown reply = %+v", res)
	}
	select {
	case err := <-h.done:
		if err != nil {
			t.Errorf("Serve returned %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve did not return after shutdown")
	}
	if !h.spy.closed.Load() {
		t.Error("store was not closed")
	}
}

func TestEOFClosesStoreAndReturns(t *testing.T) {
	h := start(t)
	h.initialize()
	h.in.Close()
	select {
	case err := <-h.done:
		if err != nil {
			t.Errorf("Serve returned %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve did not return after EOF")
	}
	if !h.spy.closed.Load() {
		t.Error("store was not closed on EOF")
	}
}

func TestContextCancelStopsServer(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	inR, inW := io.Pipe()
	defer inW.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- server.Serve(ctx, inR, io.Discard, nil, log) }()
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Serve returned %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve ignored context cancellation")
	}
}

func TestInitializeOpensTheStoreWithTheHostsBuiltinStatuses(t *testing.T) {
	h := start(t)
	builtins := []domain.Status{{Key: "triage", Name: "Triage", Category: domain.CategoryOpen, Builtin: true, Position: 0}}
	path := filepath.Join(t.TempDir(), "blanc.db")
	res := h.call(wire.MethodInitialize, wire.InitializeParams{ProtocolVersion: wire.ProtocolVersion, Options: map[string]string{"path": path}, BuiltinStatuses: wire.StatusesFromDomain(builtins)})
	if res.Error != nil {
		t.Fatal(res.Error)
	}
	if len(h.spec.Builtins) != 1 || h.spec.Builtins[0] != builtins[0] || h.spec.Options["path"] != path {
		t.Errorf("store opened with %+v, want the options and built-in statuses of initialize", h.spec)
	}
	var all wire.StatusesResult
	if err := json.Unmarshal(h.call(wire.MethodStatusesAll, nil).Result, &all); err != nil || len(all.Statuses) != 1 || all.Statuses[0].Key != "triage" {
		t.Errorf("statuses.all = %+v, %v; want only the host's built-in status", all, err)
	}
}

func TestInitializeResultAdvertisesChanges(t *testing.T) {
	h := start(t)
	path := filepath.Join(t.TempDir(), "blanc.db")
	res := h.call(wire.MethodInitialize, wire.InitializeParams{ProtocolVersion: wire.ProtocolVersion, Options: map[string]string{"path": path}})
	var out wire.InitializeResult
	if err := json.Unmarshal(res.Result, &out); err != nil {
		t.Fatal(err)
	}
	if !out.Capabilities.Changes || out.ProtocolVersion != wire.ProtocolVersion || out.Name == "" {
		t.Errorf("result = %+v", out)
	}
}

type blockingLists struct {
	app.ListRepository
	started chan struct{}
}

func (b *blockingLists) All(ctx context.Context) ([]domain.List, error) {
	b.started <- struct{}{}
	<-ctx.Done()
	return nil, ctx.Err()
}

type blockingStore struct {
	app.Store
	lists *blockingLists
}

func (b *blockingStore) Lists() app.ListRepository { return b.lists }

func TestCancelStopsTheHandlerAndAnswersCancelled(t *testing.T) {
	lists := &blockingLists{started: make(chan struct{}, 1)}
	h := startWrapped(t, func(st app.Store) app.Store {
		lists.ListRepository = st.Lists()
		return &blockingStore{Store: st, lists: lists}
	})
	h.initialize()

	h.sendRaw(`{"jsonrpc":"2.0","id":50,"method":"lists.all"}`)
	<-lists.started
	h.sendRaw(`{"jsonrpc":"2.0","method":"$/cancel","params":{"id":50}}`)

	reply := h.read()
	wantError(t, reply, wire.CodeCancelled, "")
	if string(reply.ID) != "50" {
		t.Errorf("reply id = %s, want 50", reply.ID)
	}
}

func TestNotificationsNeverGetReplies(t *testing.T) {
	h := start(t)
	h.sendRaw(`{"jsonrpc":"2.0","method":"nope/before-init"}`)
	h.initialize()
	h.sendRaw(`{"jsonrpc":"2.0","method":"nope/after-init","params":{"x":1}}`)
	h.sendRaw(`{"jsonrpc":"2.0","method":"$/cancel","params":{"id":12345}}`)
	h.sendRaw(`{"jsonrpc":"2.0","method":"$/cancel","params":"garbage"}`)
	h.sendRaw(`{"jsonrpc":"2.0","method":"changes.watch","params":{"subscription_id":"ghost"}}`)

	reply := h.call(wire.MethodListsAll, nil)
	if reply.Error != nil || len(h.held) != 0 {
		t.Fatalf("the next message must be the reply to the request, got %+v after %+v", reply, h.held)
	}
}

func TestUpdatesCompareTheReadUpdatedAt(t *testing.T) {
	h := start(t)
	h.initialize()
	stamp := time.Date(2026, 3, 4, 5, 6, 7, 123456000, time.UTC)
	var list wire.ListResult
	created := h.call(wire.MethodListsCreate, wire.ListParams{List: wire.List{Name: "Work", CreatedAt: stamp, UpdatedAt: stamp}})
	if err := json.Unmarshal(created.Result, &list); err != nil {
		t.Fatalf("lists.create: %s, %v", created.Result, created.Error)
	}
	var made wire.ItemsWrittenResult
	created = h.call(wire.MethodItemsCreate, wire.ItemsCreateParams{ListID: list.List.ID, Items: []wire.ItemInput{{Title: "task", Status: "todo", CreatedAt: stamp, UpdatedAt: stamp}}})
	if err := json.Unmarshal(created.Result, &made); err != nil || len(made.Items) != 1 {
		t.Fatalf("items.create: %s, %v", created.Result, created.Error)
	}
	item := made.Items[0]

	next := stamp.Add(time.Second)
	renamed := list.List
	renamed.Name, renamed.UpdatedAt = "Office", next
	retitle := func(expected time.Time) wire.ItemsUpdateParams {
		return wire.ItemsUpdateParams{Updates: []wire.ItemUpdate{{ID: item.ID, ExpectedUpdatedAt: expected, Title: "retitled", Status: item.Status, Authorship: item.Authorship, UpdatedAt: next}}}
	}
	stale := stamp.Add(-time.Microsecond)
	wantError(t, h.call(wire.MethodListsUpdate, wire.ListUpdateParams{List: renamed, ExpectedUpdatedAt: stale}), wire.CodeServer, wire.KindConflict)
	wantError(t, h.call(wire.MethodItemsUpdate, retitle(stale)), wire.CodeServer, wire.KindConflict)
	if res := h.call(wire.MethodListsUpdate, wire.ListUpdateParams{List: renamed, ExpectedUpdatedAt: stamp}); res.Error != nil {
		t.Errorf("lists.update with the read updated_at: %v", res.Error)
	}
	if res := h.call(wire.MethodItemsUpdate, retitle(stamp)); res.Error != nil {
		t.Errorf("items.update with the read updated_at: %v", res.Error)
	}
	wantError(t, h.call(wire.MethodItemsUpdate, retitle(stamp)), wire.CodeServer, wire.KindConflict)

	var got wire.ItemsResult
	json.Unmarshal(h.call(wire.MethodItemsGet, wire.IDsParams{IDs: []int64{item.ID}}).Result, &got)
	if len(got.Items) != 1 || got.Items[0].Title != "retitled" || !got.Items[0].UpdatedAt.Equal(next) {
		t.Errorf("item after update = %+v", got.Items)
	}
}

// readAtSpy records the read times the server hands the store.
type readAtSpy struct {
	app.Store
	lists []time.Time
	items []time.Time
}

func (s *readAtSpy) Lists() app.ListRepository { return spyLists{s.Store.Lists(), s} }

func (s *readAtSpy) Items() app.ItemRepository { return spyItems{s.Store.Items(), s} }

type spyLists struct {
	app.ListRepository
	spy *readAtSpy
}

func (l spyLists) Update(ctx context.Context, list domain.List, readAt time.Time) (domain.List, error) {
	l.spy.lists = append(l.spy.lists, readAt)
	return domain.List{}, domain.Invalid("spied")
}

type spyItems struct {
	app.ItemRepository
	spy *readAtSpy
}

func (i spyItems) Update(ctx context.Context, updates []domain.ItemUpdate) (domain.ItemsWritten, error) {
	for _, u := range updates {
		i.spy.items = append(i.spy.items, u.ReadAt)
	}
	return domain.ItemsWritten{}, domain.Invalid("spied")
}

func TestAMissingExpectedUpdatedAtIsLeftToTheStore(t *testing.T) {
	spy := &readAtSpy{}
	h := startWrapped(t, func(st app.Store) app.Store { spy.Store = st; return spy })
	h.initialize()
	h.call(wire.MethodListsUpdate, wire.ListParams{List: wire.List{ID: 1, Name: "Work"}})
	h.call(wire.MethodItemsUpdate, wire.ItemsUpdateParams{Updates: []wire.ItemUpdate{{ID: 1, Title: "t", Status: "todo"}}})
	if len(spy.lists) != 1 || !spy.lists[0].IsZero() || len(spy.items) != 1 || !spy.items[0].IsZero() {
		t.Errorf("the store saw list read times %v and item read times %v, want one zero time each, for it to reject", spy.lists, spy.items)
	}
}

func TestInitializeRejectsAnotherProtocolVersion(t *testing.T) {
	for _, version := range []int{wire.ProtocolVersion - 1, wire.ProtocolVersion + 1} {
		h := start(t)
		res := h.call(wire.MethodInitialize, wire.InitializeParams{ProtocolVersion: version, Options: map[string]string{"path": filepath.Join(t.TempDir(), "blanc.db")}})
		wantError(t, res, wire.CodeServer, wire.KindInvalid)
		if want := fmt.Sprintf("protocol version %d is not supported; this store speaks version %d", version, wire.ProtocolVersion); res.Error.Message != want {
			t.Errorf("message = %q, want %q", res.Error.Message, want)
		}
		wantError(t, h.call(wire.MethodListsAll, nil), wire.CodeNotInitialized, "")
	}
}

func TestUnknownPlacementIsInvalid(t *testing.T) {
	h := start(t)
	h.initialize()
	var list wire.ListResult
	json.Unmarshal(h.call(wire.MethodListsCreate, wire.ListParams{List: wire.List{Name: "Work"}}).Result, &list)
	res := h.call(wire.MethodItemsCreate, wire.ItemsCreateParams{ListID: list.List.ID, Placement: &wire.Placement{Position: "middle"}, Items: []wire.ItemInput{{Title: "t", Status: "todo"}}})
	wantError(t, res, wire.CodeServer, wire.KindInvalid)
	if !strings.Contains(res.Error.Message, `"middle"`) {
		t.Errorf("message = %q, want it to name the position sent", res.Error.Message)
	}
}
