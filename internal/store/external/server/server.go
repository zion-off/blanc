package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"sync"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store"
	"github.com/zion-off/blanc/internal/store/external/wire"
)

const DefaultName = "blanc-store"

type Server struct {
	Name string
	Open store.Factory
	Log  *slog.Logger
}

func Serve(ctx context.Context, r io.Reader, w io.Writer, open store.Factory, log *slog.Logger) error {
	return Server{Name: DefaultName, Open: open, Log: log}.Serve(ctx, r, w)
}

type inbound struct {
	line []byte
	err  error
}

func readLines(ctx context.Context, r io.Reader) <-chan inbound {
	out := make(chan inbound)
	go func() {
		defer close(out)
		reader := bufio.NewReader(r)
		for {
			line, err := reader.ReadBytes('\n')
			if len(line) > 0 && !send(ctx, out, inbound{line: line}) {
				return
			}
			if err != nil {
				send(ctx, out, inbound{err: err})
				return
			}
		}
	}()
	return out
}

func send(ctx context.Context, out chan<- inbound, in inbound) bool {
	select {
	case out <- in:
		return true
	case <-ctx.Done():
		return false
	}
}

func (srv Server) Serve(ctx context.Context, r io.Reader, w io.Writer) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	s := &session{
		name:    srv.Name,
		open:    srv.Open,
		log:     srv.Log.With("component", "store-server"),
		writer:  w,
		running: map[string]context.CancelFunc{},
	}
	defer s.close()
	return s.run(ctx, readLines(ctx, r))
}

type session struct {
	name string
	open store.Factory
	log  *slog.Logger

	writeMu sync.Mutex
	writer  io.Writer

	st       app.Store
	handlers table
	subs     *subscriptions
	inflight sync.WaitGroup

	runningMu sync.Mutex
	running   map[string]context.CancelFunc
}

func (s *session) run(ctx context.Context, lines <-chan inbound) error {
	for {
		select {
		case <-ctx.Done():
			s.log.Info("server stopping", "reason", ctx.Err())
			return nil
		case in, ok := <-lines:
			if !ok || in.err != nil {
				s.log.Info("host closed the connection")
				return nil
			}
			if finished := s.process(ctx, in.line); finished {
				return nil
			}
		}
	}
}

func (s *session) process(ctx context.Context, line []byte) bool {
	msg, err := wire.Decode(line)
	if err != nil {
		s.log.Warn("malformed message", "error", err)
		s.replyError(nil, &wire.RPCError{Code: wire.CodeParse, Message: "parse error: " + err.Error()})
		return false
	}
	switch {
	case !msg.IsRequest() && !msg.IsNotification():
		s.log.Warn("ignoring unexpected message from host")
	case msg.IsRequest() && msg.Method == wire.MethodInitialize:
		s.initialize(ctx, msg)
	case msg.IsNotification() && msg.Method == wire.MethodCancel:
		s.cancel(msg)
	case s.st == nil:
		s.rejectUninitialized(msg)
	case msg.IsRequest() && msg.Method == wire.MethodShutdown:
		return s.shutdown(msg)
	default:
		s.dispatch(ctx, msg)
	}
	return false
}

func (s *session) rejectUninitialized(msg wire.Message) {
	if msg.IsNotification() {
		s.log.Debug("ignoring notification before initialize", "method", msg.Method)
		return
	}
	s.log.Warn("request before initialize", "method", msg.Method)
	s.replyError(msg.ID, &wire.RPCError{Code: wire.CodeNotInitialized, Message: "initialize must be called first"})
}

func (s *session) dispatch(ctx context.Context, msg wire.Message) {
	h, ok := s.handlers[msg.Method]
	if !ok {
		s.log.Warn("unknown method", "method", msg.Method, "request", msg.IsRequest())
		s.reject(msg, &wire.RPCError{Code: wire.CodeMethodNotFound, Message: "method not found: " + msg.Method})
		return
	}
	if inOrder(msg.Method) {
		s.execute(ctx, msg, h)
		return
	}
	reqCtx, done := s.track(ctx, msg)
	s.inflight.Add(1)
	go func() {
		defer s.inflight.Done()
		defer done()
		s.execute(reqCtx, msg, h)
	}()
}

// inOrder reports whether a method is handled before the next message is
// read, rather than alongside the others: a subscription and a watch take
// effect before anything the host sends after them.
func inOrder(method string) bool {
	return method == wire.MethodChangesSubscribe || method == wire.MethodChangesWatch
}

func (s *session) reject(msg wire.Message, e *wire.RPCError) {
	if msg.IsRequest() {
		s.replyError(msg.ID, e)
	}
}

func (s *session) track(ctx context.Context, msg wire.Message) (context.Context, func()) {
	reqCtx, cancel := context.WithCancel(ctx)
	if !msg.IsRequest() {
		return reqCtx, cancel
	}
	key := string(msg.ID)
	s.runningMu.Lock()
	s.running[key] = cancel
	s.runningMu.Unlock()
	return reqCtx, func() {
		s.runningMu.Lock()
		delete(s.running, key)
		s.runningMu.Unlock()
		cancel()
	}
}

func (s *session) cancel(msg wire.Message) {
	var params wire.CancelParams
	if err := wire.DecodeParams(msg.Params, &params); err != nil {
		s.log.Warn("ignoring malformed cancel", "error", err)
		return
	}
	s.runningMu.Lock()
	cancel, ok := s.running[params.Key()]
	s.runningMu.Unlock()
	if !ok {
		s.log.Debug("cancel for a request that already finished", "id", params.Key())
		return
	}
	s.log.Info("cancelling request", "id", params.Key())
	cancel()
}

func (s *session) execute(ctx context.Context, msg wire.Message, h handler) {
	result, err := h(ctx, msg.Params)
	if err != nil {
		s.fail(ctx, msg, err)
		return
	}
	if msg.IsRequest() {
		s.replyResult(msg.ID, result)
	}
}

func (s *session) fail(ctx context.Context, msg wire.Message, err error) {
	if errors.Is(ctx.Err(), context.Canceled) {
		s.log.Info("request cancelled", "method", msg.Method, "error", err)
		s.reject(msg, &wire.RPCError{Code: wire.CodeCancelled, Message: "request cancelled"})
		return
	}
	s.log.Debug("request failed", "method", msg.Method, "error", err)
	s.reject(msg, wire.ErrorFor(err))
}

func (s *session) initialize(ctx context.Context, msg wire.Message) {
	if s.st != nil {
		s.replyError(msg.ID, &wire.RPCError{Code: wire.CodeInvalidRequest, Message: "already initialized"})
		return
	}
	var params wire.InitializeParams
	if err := wire.DecodeParams(msg.Params, &params); err != nil {
		s.replyError(msg.ID, wire.ErrorFor(err))
		return
	}
	if params.ProtocolVersion != wire.ProtocolVersion {
		s.log.Warn("unsupported protocol version", "requested", params.ProtocolVersion, "supported", wire.ProtocolVersion)
		s.replyError(msg.ID, wire.ErrorFor(domain.Invalid("protocol version %d is not supported; this store speaks version %d", params.ProtocolVersion, wire.ProtocolVersion)))
		return
	}
	st, err := s.open(ctx, store.Spec{Options: params.Options, Builtins: wire.StatusesToDomain(params.BuiltinStatuses)}, s.log)
	if err != nil {
		s.log.Error("opening the store failed", "error", err)
		s.replyError(msg.ID, wire.ErrorFor(err))
		return
	}
	s.install(ctx, st)
	s.log.Info("initialized", "client", params.Client.Name, "client_version", params.Client.Version)
	s.replyResult(msg.ID, wire.InitializeResult{
		ProtocolVersion: wire.ProtocolVersion,
		Name:            s.name,
		Capabilities:    wire.Capabilities{Changes: true},
	})
}

func (s *session) install(ctx context.Context, st app.Store) {
	s.st = st
	s.subs = newSubscriptions(ctx, st.Changes(), s, s.log)
	s.handlers = merge(
		listHandlers(st.Lists()),
		itemHandlers(st.Items()),
		statusHandlers(st.Statuses()),
		retentionHandlers(st.Retention()),
		s.subs.handlers(),
	)
}

func (s *session) shutdown(msg wire.Message) bool {
	s.log.Info("shutdown requested")
	s.inflight.Wait()
	s.replyResult(msg.ID, nil)
	return true
}

func (s *session) close() {
	s.inflight.Wait()
	if s.subs != nil {
		s.subs.closeAll()
	}
	if s.st != nil {
		if err := s.st.Close(); err != nil {
			s.log.Error("closing the store failed", "error", err)
		}
		s.log.Info("store closed")
	}
}

func (s *session) replyResult(id json.RawMessage, result any) {
	msg, err := wire.NewResult(id, result)
	if err != nil {
		s.log.Error("encoding result failed", "error", err)
		s.replyError(id, wire.ErrorFor(err))
		return
	}
	s.write(msg)
}

func (s *session) replyError(id json.RawMessage, e *wire.RPCError) {
	s.write(wire.NewErrorResponse(id, e))
}

func (s *session) notify(method string, params any) error {
	msg, err := wire.NewNotification(method, params)
	if err != nil {
		return err
	}
	return s.write(msg)
}

func (s *session) write(msg wire.Message) error {
	line, err := wire.Encode(msg)
	if err != nil {
		s.log.Error("encoding message failed", "error", err)
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if _, err := s.writer.Write(line); err != nil {
		s.log.Warn("writing to host failed", "error", err)
		return err
	}
	return nil
}
