package external

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store/external/wire"
)

const (
	exitWaitGrace   = 2 * time.Second
	writeFailWindow = 500 * time.Millisecond
)

type conn struct {
	tr             Transport
	log            *slog.Logger
	slow           time.Duration
	onNotification func(wire.Message)

	writeMu sync.Mutex
	nextID  atomic.Int64

	mu      sync.Mutex
	pending map[int64]chan wire.Message
	closing bool

	done    chan struct{}
	exitErr error
	handled sync.Once
}

func newConn(tr Transport, slow time.Duration, onNotification func(wire.Message), log *slog.Logger) *conn {
	c := &conn{
		tr:             tr,
		log:            log,
		slow:           slow,
		onNotification: onNotification,
		pending:        map[int64]chan wire.Message{},
		done:           make(chan struct{}),
	}
	go c.readLoop()
	return c
}

func (c *conn) readLoop() {
	defer close(c.done)
	reader := bufio.NewReader(c.tr)
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			c.handleLine(line)
		}
		if err != nil {
			c.exitErr = c.exitError()
			return
		}
	}
}

func (c *conn) handleLine(line []byte) {
	msg, err := wire.Decode(line)
	if err != nil {
		c.log.Warn("ignoring malformed message from backend", "error", err)
		return
	}
	switch {
	case msg.IsResponse():
		c.deliver(msg)
	case msg.IsNotification():
		c.onNotification(msg)
	default:
		c.log.Warn("ignoring request sent by backend; the protocol only lets the host send requests", "method", msg.Method)
	}
}

func (c *conn) deliver(msg wire.Message) {
	var id int64
	if err := json.Unmarshal(msg.ID, &id); err != nil {
		c.log.Warn("ignoring response with unusable id", "id", string(msg.ID))
		return
	}
	c.mu.Lock()
	reply, ok := c.pending[id]
	c.mu.Unlock()
	if !ok {
		c.log.Debug("dropping response for a request that is no longer waiting", "id", id)
		return
	}
	select {
	case reply <- msg:
	default:
		c.log.Warn("ignoring duplicate response", "id", id)
	}
}

func (c *conn) exitError() error {
	status := c.tr.Wait(exitWaitGrace)
	c.mu.Lock()
	closing := c.closing
	c.mu.Unlock()
	if closing {
		c.log.Debug("backend exited after shutdown", "status", describeStatus(status))
		return ErrClosed
	}
	err := fmt.Errorf("%w (%s)", ErrBackendExited, describeStatus(status))
	if tail := c.tr.StderrTail(); tail != "" {
		err = fmt.Errorf("%w: last output: %s", err, tail)
	}
	c.log.Error("backend exited unexpectedly", "status", describeStatus(status), "error", err)
	return err
}

func describeStatus(err error) string {
	if err == nil {
		return "exit status 0"
	}
	return err.Error()
}

func (c *conn) call(ctx context.Context, method string, params, result any) error {
	p, err := c.send(method, params)
	if err != nil {
		return err
	}
	return p.wait(ctx, result)
}

// pendingCall is a request written to the backend whose reply has not been
// read yet.
type pendingCall struct {
	c      *conn
	id     int64
	method string
	start  time.Time
	reply  chan wire.Message
}

// send writes a request and returns without waiting for its reply.
func (c *conn) send(method string, params any) (*pendingCall, error) {
	select {
	case <-c.done:
		return nil, fmt.Errorf("%w: %w", errNotSent, c.exitErr)
	default:
	}
	p := &pendingCall{c: c, id: c.nextID.Add(1), method: method, reply: make(chan wire.Message, 1)}
	req, err := wire.NewRequest(p.id, method, params)
	if err != nil {
		return nil, fmt.Errorf("encode %s request: %w", method, err)
	}
	c.register(p.id, p.reply)
	p.start = time.Now()
	if err := c.write(req); err != nil {
		c.forget(p.id)
		return nil, c.writeFailure(method, err)
	}
	return p, nil
}

// wait waits for the reply and decodes it into result. When ctx ends first
// it sends the backend a cancellation.
func (p *pendingCall) wait(ctx context.Context, result any) error {
	c := p.c
	defer c.forget(p.id)
	var msg wire.Message
	select {
	case msg = <-p.reply:
	case <-ctx.Done():
		c.log.Debug("request abandoned", "method", p.method, "error", ctx.Err())
		go c.cancel(p.id, p.method)
		return ctx.Err()
	case <-c.done:
		return c.exitErr
	}
	err := decodeReply(msg, result)
	c.observe(p.method, time.Since(p.start), err)
	return err
}

func (c *conn) cancel(id int64, method string) {
	msg, err := wire.NewCancel(id)
	if err != nil {
		return
	}
	if err := c.write(msg); err != nil {
		c.log.Debug("could not send cancellation", "method", method, "id", id, "error", err)
		return
	}
	c.log.Debug("cancellation sent", "method", method, "id", id)
}

func decodeReply(msg wire.Message, result any) error {
	if msg.Error != nil {
		return msg.Error.ToError()
	}
	if result == nil || len(msg.Result) == 0 {
		return nil
	}
	if err := json.Unmarshal(msg.Result, result); err != nil {
		return fmt.Errorf("decode backend response: %w", err)
	}
	return nil
}

func (c *conn) observe(method string, took time.Duration, err error) {
	switch {
	case err != nil && isDomainError(err):
		c.log.Debug("backend request rejected", "method", method, "took", took, "error", err)
	case err != nil:
		c.log.Warn("backend request failed", "method", method, "took", took, "error", err)
	case c.slow > 0 && took > c.slow:
		c.log.Warn("slow backend request", "method", method, "took", took)
	default:
		c.log.Debug("backend request", "method", method, "took", took)
	}
}

func isDomainError(err error) bool {
	for _, target := range []error{domain.ErrNotFound, domain.ErrAlreadyExists, domain.ErrInvalid, domain.ErrInUse} {
		if errors.Is(err, target) {
			return true
		}
	}
	return false
}

func (c *conn) notify(method string, params any) error {
	msg, err := wire.NewNotification(method, params)
	if err != nil {
		return fmt.Errorf("encode %s notification: %w", method, err)
	}
	if err := c.write(msg); err != nil {
		return c.writeFailure(method, err)
	}
	return nil
}

func (c *conn) write(msg wire.Message) error {
	line, err := wire.Encode(msg)
	if err != nil {
		return err
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_, err = c.tr.Write(line)
	return err
}

func (c *conn) writeFailure(method string, err error) error {
	select {
	case <-c.done:
		return c.exitErr
	case <-time.After(writeFailWindow):
		return fmt.Errorf("send %s to backend: %w", method, err)
	}
}

func (c *conn) register(id int64, reply chan wire.Message) {
	c.mu.Lock()
	c.pending[id] = reply
	c.mu.Unlock()
}

func (c *conn) forget(id int64) {
	c.mu.Lock()
	delete(c.pending, id)
	c.mu.Unlock()
}

func (c *conn) markClosing() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	already := c.closing
	c.closing = true
	return already
}

func (c *conn) shutdown(grace time.Duration) {
	if c.markClosing() {
		<-c.done
		return
	}
	id := c.nextID.Add(1)
	reply := make(chan wire.Message, 1)
	c.register(id, reply)
	defer c.forget(id)
	timer := time.NewTimer(grace)
	defer timer.Stop()
	go func() {
		c.requestShutdown(id)
		c.tr.CloseInput()
	}()
	select {
	case <-c.done:
	case <-timer.C:
		c.log.Warn("backend did not exit after shutdown; killing it", "grace", grace)
		c.tr.Kill()
		<-c.done
	}
	c.checkShutdownReply(reply)
}

func (c *conn) requestShutdown(id int64) {
	req, err := wire.NewRequest(id, wire.MethodShutdown, nil)
	if err == nil {
		err = c.write(req)
	}
	if err != nil {
		c.log.Debug("could not send shutdown", "error", err)
	}
}

func (c *conn) checkShutdownReply(reply <-chan wire.Message) {
	select {
	case msg := <-reply:
		if msg.Error != nil {
			c.log.Warn("backend rejected shutdown", "error", msg.Error.ToError())
		}
	default:
		c.log.Debug("backend exited without acknowledging shutdown")
	}
}

func (c *conn) abort() {
	c.markClosing()
	c.tr.Kill()
	<-c.done
}
