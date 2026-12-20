package external_test

import (
	"bufio"
	"context"
	"io"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store/external"
	"github.com/zion-off/blanc/internal/store/external/wire"
)

// heldSubscribeBackend speaks the protocol on pipes. It holds its answer to
// changes.subscribe until a read has arrived after it, then accepts or
// refuses the subscription, and records the methods in the order they
// arrive.
type heldSubscribeBackend struct {
	refuse   bool
	toServer *io.PipeWriter
	fromSrv  *io.PipeReader
	serverIn *io.PipeReader
	out      *io.PipeWriter
	done     chan struct{}

	mu      sync.Mutex
	methods []string
	held    *wire.Message
}

func newHeldSubscribeBackend(refuse bool) *heldSubscribeBackend {
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	b := &heldSubscribeBackend{refuse: refuse, toServer: inW, fromSrv: outR, serverIn: inR, out: outW, done: make(chan struct{})}
	go b.serve()
	return b
}

func (b *heldSubscribeBackend) serve() {
	defer close(b.done)
	defer b.out.Close()
	reader := bufio.NewReader(b.serverIn)
	for {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			return
		}
		msg, err := wire.Decode(line)
		if err != nil {
			continue
		}
		if b.answer(msg) {
			return
		}
	}
}

// answer handles one message and reports whether the backend shuts down.
func (b *heldSubscribeBackend) answer(msg wire.Message) (shutdown bool) {
	b.mu.Lock()
	b.methods = append(b.methods, msg.Method)
	b.mu.Unlock()
	switch msg.Method {
	case wire.MethodInitialize:
		b.reply(msg, wire.InitializeResult{ProtocolVersion: wire.ProtocolVersion, Name: "held", Capabilities: wire.Capabilities{Changes: true}})
	case wire.MethodChangesSubscribe:
		b.held = &msg
	case wire.MethodListsAll:
		b.reply(msg, wire.ListsResult{Lists: []wire.List{}})
		b.answerHeld()
	case wire.MethodChangesUnsubscribe:
		b.reply(msg, nil)
	case wire.MethodShutdown:
		b.reply(msg, nil)
		return true
	}
	return false
}

func (b *heldSubscribeBackend) answerHeld() {
	if b.held == nil {
		return
	}
	held := *b.held
	b.held = nil
	if b.refuse {
		b.write(wire.NewErrorResponse(held.ID, &wire.RPCError{Code: wire.CodeServer, Message: "no subscriptions today", Data: &wire.ErrorData{Kind: wire.KindInvalid}}))
		return
	}
	var params wire.SubscribeParams
	wire.DecodeParams(held.Params, &params)
	b.reply(held, wire.SubscribeResult{SubscriptionID: params.SubscriptionID})
}

func (b *heldSubscribeBackend) reply(msg wire.Message, result any) {
	res, _ := wire.NewResult(msg.ID, result)
	b.write(res)
}

func (b *heldSubscribeBackend) write(msg wire.Message) {
	line, _ := wire.Encode(msg)
	b.out.Write(line)
}

func (b *heldSubscribeBackend) seen() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.methods)
}

func (b *heldSubscribeBackend) Read(p []byte) (int, error)  { return b.fromSrv.Read(p) }
func (b *heldSubscribeBackend) Write(p []byte) (int, error) { return b.toServer.Write(p) }
func (b *heldSubscribeBackend) CloseInput() error           { return b.toServer.Close() }
func (b *heldSubscribeBackend) StderrTail() string          { return "" }

func (b *heldSubscribeBackend) Kill() error {
	b.toServer.Close()
	return b.serverIn.Close()
}

func (b *heldSubscribeBackend) Wait(grace time.Duration) error {
	select {
	case <-b.done:
	case <-time.After(grace):
		b.Kill()
		<-b.done
	}
	return nil
}

func connectHeldSubscribe(t *testing.T, refuse bool) (*external.Store, *heldSubscribeBackend) {
	t.Helper()
	backend := newHeldSubscribeBackend(refuse)
	st, err := external.Connect(context.Background(), backend, external.Config{}, discard())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st, backend
}

// subscribeWithin subscribes and fails the test when Subscribe waits for
// the backend's answer, which the backend holds until a read arrives.
func subscribeWithin(t *testing.T, st *external.Store) app.Subscription {
	t.Helper()
	type subscribed struct {
		sub app.Subscription
		err error
	}
	made := make(chan subscribed, 1)
	go func() {
		sub, err := st.Changes().Subscribe(context.Background())
		made <- subscribed{sub, err}
	}()
	select {
	case got := <-made:
		if got.err != nil {
			t.Fatalf("subscribe: %v", got.err)
		}
		return got.sub
	case <-time.After(2 * time.Second):
		t.Fatal("Subscribe waited for the answer to changes.subscribe, so the reads behind it wait a round trip")
		return nil
	}
}

func TestSubscribe_ReadsFollowTheSubscribeWithoutWaitingForItsAnswer(t *testing.T) {
	st, backend := connectHeldSubscribe(t, false)
	sub := subscribeWithin(t, st)
	sub.Watch(domain.ChangeScope{AllLists: true})
	if _, err := st.Lists().All(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := []string{wire.MethodInitialize, wire.MethodChangesSubscribe, wire.MethodChangesWatch, wire.MethodListsAll}
	if got := backend.seen(); !slices.Equal(got, want) {
		t.Errorf("the backend received %v, want %v", got, want)
	}
	select {
	case _, ok := <-sub.Changes():
		t.Errorf("an accepted subscription delivered a change or ended (open: %v)", ok)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestSubscribe_ARefusedSubscriptionEnds(t *testing.T) {
	st, _ := connectHeldSubscribe(t, true)
	sub := subscribeWithin(t, st)
	if _, err := st.Lists().All(context.Background()); err != nil {
		t.Fatal(err)
	}
	select {
	case _, ok := <-sub.Changes():
		if ok {
			t.Error("a refused subscription delivered a change")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a refused subscription is still open")
	}
}
