package external_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/store/external"
	"github.com/zion-off/blanc/internal/store/external/wire"
)

type voidBackend struct {
	void json.RawMessage
	in   *io.PipeReader
	out  *io.PipeWriter

	mu      sync.Mutex
	partial []byte
}

func newVoidBackend(void string) *voidBackend {
	r, w := io.Pipe()
	return &voidBackend{void: json.RawMessage(void), in: r, out: w}
}

func (b *voidBackend) Read(p []byte) (int, error) { return b.in.Read(p) }

func (b *voidBackend) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.partial = append(b.partial, p...)
	for {
		end := bytes.IndexByte(b.partial, '\n')
		if end < 0 {
			return len(p), nil
		}
		line := b.partial[:end+1]
		b.partial = b.partial[end+1:]
		if err := b.answer(line); err != nil {
			return 0, err
		}
	}
}

func (b *voidBackend) answer(line []byte) error {
	msg, err := wire.Decode(line)
	if err != nil || !msg.IsRequest() {
		return nil
	}
	var reply wire.Message
	switch msg.Method {
	case wire.MethodInitialize:
		reply, err = wire.NewResult(msg.ID, wire.InitializeResult{ProtocolVersion: wire.ProtocolVersion, Name: "void", Capabilities: wire.Capabilities{Changes: true}})
	case wire.MethodChangesSubscribe:
		var params wire.SubscribeParams
		wire.DecodeParams(msg.Params, &params)
		reply, err = wire.NewResult(msg.ID, wire.SubscribeResult{SubscriptionID: params.SubscriptionID})
	case wire.MethodShutdown:
		reply, err = wire.NewResult(msg.ID, nil)
	default:
		reply = wire.Message{JSONRPC: wire.JSONRPCVersion, ID: msg.ID, Result: b.void}
	}
	if err != nil {
		return err
	}
	encoded, err := wire.Encode(reply)
	if err != nil {
		return err
	}
	_, err = b.out.Write(encoded)
	return err
}

func (b *voidBackend) CloseInput() error { return b.out.Close() }

func (b *voidBackend) Wait(time.Duration) error { return nil }

func (b *voidBackend) Kill() error { return b.out.Close() }

func (b *voidBackend) StderrTail() string { return "" }

func TestVoidResultsAcceptNullAndEmptyObject(t *testing.T) {
	for _, void := range []string{"null", "{}"} {
		t.Run(void, func(t *testing.T) {
			ctx := context.Background()
			log, buf := capturingLogger()
			st, err := external.Connect(ctx, newVoidBackend(void), external.Config{}, log)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { st.Close() })

			for name, call := range map[string]func() error{
				wire.MethodListsDelete:    func() error { return st.Lists().Delete(ctx, 1) },
				wire.MethodItemsDelete:    func() error { return st.Items().Delete(ctx, []int64{2}) },
				wire.MethodStatusesDelete: func() error { return st.Statuses().Delete(ctx, "someday") },
			} {
				if err := call(); err != nil {
					t.Errorf("%s with result %s: %v", name, void, err)
				}
			}

			sub, err := st.Changes().Subscribe(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if err := sub.Close(); err != nil {
				t.Fatal(err)
			}
			if logged := buf.String(); strings.Contains(logged, "unsubscribe not acknowledged") {
				t.Errorf("%s with result %s was rejected:\n%s", wire.MethodChangesUnsubscribe, void, logged)
			}
		})
	}
}
