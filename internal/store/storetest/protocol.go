package storetest

import (
	"context"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/store/external/wire"
)

// replyAfterNotifications is the id of the request sent right after
// notifications, whose reply must be the next message.
const replyAfterNotifications = 4242

// testProtocol checks the framing and lifecycle rules: the protocol faults
// and their codes, and that notifications never get a reply.
func testProtocol(t *testing.T, h Harness) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	probe := startProbe(t, h)

	expectFault(t, "a request before initialize", call(t, ctx, probe, wire.MethodListsAll), wire.CodeNotInitialized)

	if err := probe.Send("{not json"); err != nil {
		t.Fatal(err)
	}
	malformed := receive(t, ctx, probe)
	expectFault(t, "a line that is not JSON", malformed, wire.CodeParse)
	if string(malformed.ID) != "null" {
		t.Errorf("the reply to a line that is not JSON has id %s, want null", malformed.ID)
	}

	if reply, err := probe.Initialize(ctx, wire.ProtocolVersion); err != nil || reply.Error != nil {
		t.Fatalf("initialize: %v, %s", err, describeReply(reply))
	}
	second, err := probe.Initialize(ctx, wire.ProtocolVersion)
	if err != nil {
		t.Fatal(err)
	}
	expectFault(t, "a second initialize", second, wire.CodeInvalidRequest)
	expectFault(t, "an unknown method", call(t, ctx, probe, "storetest.no_such_method"), wire.CodeMethodNotFound)

	for _, line := range []string{
		`{"jsonrpc":"2.0","method":"storetest/no_such_notification","params":{"x":1}}`,
		`{"jsonrpc":"2.0","method":"$/cancel","params":{"id":999999}}`,
		fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"lists.all"}`, replyAfterNotifications),
	} {
		if err := probe.Send(line); err != nil {
			t.Fatal(err)
		}
	}
	next := receive(t, ctx, probe)
	if !next.IsResponse() || string(next.ID) != strconv.Itoa(replyAfterNotifications) || next.Error != nil {
		t.Errorf("after two notifications the next message must be the reply to request %d, got %+v", replyAfterNotifications, next)
	}
}

func call(t *testing.T, ctx context.Context, probe Probe, method string) wire.Message {
	t.Helper()
	reply, err := probe.Call(ctx, method, nil)
	if err != nil {
		t.Fatalf("%s: %v", method, err)
	}
	return reply
}

func receive(t *testing.T, ctx context.Context, probe Probe) wire.Message {
	t.Helper()
	msg, err := probe.Receive(ctx)
	if err != nil {
		t.Fatalf("read from the backend: %v", err)
	}
	return msg
}

func expectFault(t *testing.T, what string, reply wire.Message, code int) {
	t.Helper()
	if reply.Error == nil || reply.Error.Code != code {
		t.Errorf("%s: got %s, want error %d", what, describeReply(reply), code)
	}
}
