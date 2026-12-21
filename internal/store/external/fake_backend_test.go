package external_test

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/zion-off/blanc/internal/store/external/wire"
)

const (
	fakeModeEnv    = "BLANC_FAKE_BACKEND_MODE"
	fakePIDFileEnv = "BLANC_FAKE_BACKEND_PID_FILE"
	fakeDirEnv     = "BLANC_FAKE_BACKEND_DIR"
)

type fakeBackend struct {
	mode string
	dir  string
	run  int
}

func runFakeBackend(mode string) {
	f := &fakeBackend{mode: mode, dir: os.Getenv(fakeDirEnv)}
	f.run = f.countRun()
	if path := os.Getenv(fakePIDFileEnv); path != "" {
		os.WriteFile(path, []byte(fmt.Sprint(os.Getpid())), 0o600)
	}
	f.startup()
	f.serve()
}

func (f *fakeBackend) countRun() int {
	if f.dir == "" {
		return 1
	}
	path := filepath.Join(f.dir, "starts")
	raw, _ := os.ReadFile(path)
	n, _ := strconv.Atoi(strings.TrimSpace(string(raw)))
	n++
	os.WriteFile(path, []byte(strconv.Itoa(n)), 0o600)
	return n
}

func (f *fakeBackend) startup() {
	switch f.mode {
	case "silent":
		time.Sleep(time.Hour)
	case "stderr":
		fmt.Fprintln(os.Stderr, "first diagnostic line")
		fmt.Fprintln(os.Stderr, "second diagnostic line")
	case "crash-then-dead", "sub-crash-then-dead":
		if f.run > 1 {
			fmt.Fprintln(os.Stderr, "refusing to start again")
			os.Exit(1)
		}
	case "slow-restart":
		if f.run > 1 {
			time.Sleep(400 * time.Millisecond)
		}
	}
}

func (f *fakeBackend) serve() {
	reader := bufio.NewReader(os.Stdin)
	for {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			if f.mode == "hang" {
				time.Sleep(time.Hour)
			}
			return
		}
		msg, err := wire.Decode(line)
		if err != nil {
			continue
		}
		f.record(msg)
		if msg.IsRequest() {
			f.respond(msg)
		}
	}
}

func (f *fakeBackend) record(msg wire.Message) {
	if f.dir == "" {
		return
	}
	entry := fmt.Sprintf("run%d %s", f.run, msg.Method)
	if msg.Method == wire.MethodChangesWatch {
		entry += " " + string(msg.Params)
	}
	if msg.Method == wire.MethodCancel {
		entry += " " + string(msg.Params)
	}
	file, err := os.OpenFile(filepath.Join(f.dir, "requests.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer file.Close()
	fmt.Fprintln(file, entry)
}

func (f *fakeBackend) crashing() bool {
	switch f.mode {
	case "crash", "sub-crash":
		return true
	case "crash-once", "slow-restart", "crash-then-dead", "sub-crash-once", "sub-crash-then-dead":
		return f.run == 1
	}
	return false
}

func (f *fakeBackend) hasChanges() bool { return strings.HasPrefix(f.mode, "sub-") }

func isLifecycle(method string) bool {
	return method == wire.MethodInitialize || method == wire.MethodShutdown || strings.HasPrefix(method, "changes.")
}

func (f *fakeBackend) respond(msg wire.Message) {
	if !isLifecycle(msg.Method) && f.crashing() {
		fmt.Fprintln(os.Stderr, "fatal: disk on fire")
		os.Exit(3)
	}
	switch {
	case msg.Method == wire.MethodInitialize:
		replyFake(msg, f.initialize(msg))
		if f.mode == "deaf" {
			time.Sleep(time.Hour)
		}
	case f.mode == "hang":
	case f.mode == "mute-shutdown" && msg.Method == wire.MethodShutdown:
	case msg.Method == wire.MethodShutdown:
		replyFake(msg, nil)
		os.Exit(0)
	case msg.Method == wire.MethodChangesSubscribe:
		f.subscribe(msg)
	case msg.Method == wire.MethodChangesUnsubscribe:
		replyFake(msg, nil)
	case f.mode == "errors" && msg.Method == wire.MethodListsGet:
		writeFake(wire.NewErrorResponse(msg.ID, fakeError(msg)))
	case f.mode == "short-replies" && (msg.Method == wire.MethodItemsCreate || msg.Method == wire.MethodItemsUpdate):
		replyFake(msg, wire.ItemsWrittenResult{Items: []wire.Item{}, Respaced: []wire.Item{}})
	case f.mode == "short-replies" && msg.Method == wire.MethodItemsByLists:
		replyFake(msg, wire.ByListsResult{Lists: []wire.ListItems{{ListID: 2, Items: []wire.Item{}}}})
	case msg.Method == wire.MethodListsAll:
		replyFake(msg, wire.ListsResult{Lists: []wire.List{}})
	case msg.Method == wire.MethodListsCreate:
		f.createList(msg)
	default:
		writeFake(wire.NewErrorResponse(msg.ID, &wire.RPCError{Code: wire.CodeMethodNotFound, Message: "method not found: " + msg.Method}))
	}
}

func (f *fakeBackend) initialize(msg wire.Message) wire.InitializeResult {
	var params wire.InitializeParams
	wire.DecodeParams(msg.Params, &params)
	res := wire.InitializeResult{
		ProtocolVersion: wire.ProtocolVersion,
		Name:            "fake",
		Capabilities:    wire.Capabilities{Changes: f.hasChanges()},
	}
	if f.mode == "bad-version" {
		res.ProtocolVersion = 99
	}
	if f.mode == "echo-options" {
		res.Name = describeOptions(params.Options)
	}
	if f.mode == "echo-builtins" {
		keys := make([]string, len(params.BuiltinStatuses))
		for i, s := range params.BuiltinStatuses {
			keys[i] = s.Key
		}
		res.Name = strings.Join(keys, ",")
	}
	return res
}

func (f *fakeBackend) subscribe(msg wire.Message) {
	var params wire.SubscribeParams
	wire.DecodeParams(msg.Params, &params)
	replyFake(msg, wire.SubscribeResult{SubscriptionID: params.SubscriptionID})
	if f.run > 1 {
		event, _ := wire.NewNotification(wire.MethodChangesEvent, wire.EventParams{
			SubscriptionID: params.SubscriptionID,
			Change:         wire.Change{Entity: "item", Op: "created", ListID: 7, Ref: "1"},
		})
		writeFake(event)
	}
}

func (f *fakeBackend) createList(msg wire.Message) {
	var params wire.ListParams
	wire.DecodeParams(msg.Params, &params)
	params.List.ID = int64(f.run)
	replyFake(msg, wire.ListResult{List: params.List})
}

func describeOptions(opts map[string]string) string {
	pairs := make([]string, 0, len(opts))
	for k, v := range opts {
		pairs = append(pairs, k+"="+v)
	}
	sort.Strings(pairs)
	return strings.Join(pairs, ",")
}

func fakeError(msg wire.Message) *wire.RPCError {
	var params wire.IDParams
	wire.DecodeParams(msg.Params, &params)
	kinds := map[int64]string{1: wire.KindNotFound, 2: wire.KindAlreadyExists, 3: wire.KindInvalid, 4: wire.KindInUse, 5: wire.KindInternal}
	if params.ID == 6 {
		return &wire.RPCError{Code: wire.CodeInvalidParams, Message: "invalid params: from fake"}
	}
	kind := kinds[params.ID]
	return &wire.RPCError{Code: wire.CodeServer, Message: "fake message for " + kind, Data: &wire.ErrorData{Kind: kind}}
}

func replyFake(msg wire.Message, result any) {
	res, _ := wire.NewResult(msg.ID, result)
	writeFake(res)
}

func writeFake(msg wire.Message) {
	line, _ := wire.Encode(msg)
	os.Stdout.Write(line)
}
