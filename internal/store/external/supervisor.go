package external

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"sync"
	"time"

	"github.com/zion-off/blanc/internal/store/external/wire"
)

type dialFunc func() (Transport, error)

type supervisor struct {
	cfg  Config
	dial dialFunc
	feed *feedClient
	log  *slog.Logger

	closed  chan struct{}
	pending sync.WaitGroup

	mu         sync.Mutex
	cur        *conn
	restarting bool
	ready      chan struct{}
	perm       error
	closing    bool
	name       string
}

func newSupervisor(cfg Config, dial dialFunc, feed *feedClient, log *slog.Logger) *supervisor {
	return &supervisor{cfg: cfg, dial: dial, feed: feed, log: log, closed: make(chan struct{})}
}

func (s *supervisor) start(ctx context.Context, tr Transport) error {
	c := s.newConn(tr)
	res, err := s.handshake(ctx, c)
	if err != nil {
		c.abort()
		return err
	}
	s.mu.Lock()
	s.cur = c
	s.name = res.Name
	s.mu.Unlock()
	s.feed.setSupported(res.Capabilities.Changes)
	go s.watch(c)
	return nil
}

func (s *supervisor) newConn(tr Transport) *conn {
	return newConn(tr, s.cfg.SlowRequest, s.feed.route, s.log)
}

func (s *supervisor) backendName() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.name
}

func (s *supervisor) handshake(ctx context.Context, c *conn) (wire.InitializeResult, error) {
	ctx, cancel := context.WithTimeout(ctx, s.cfg.HandshakeTimeout)
	defer cancel()
	var res wire.InitializeResult
	if err := c.call(ctx, wire.MethodInitialize, initializeParams(s.cfg, wire.ProtocolVersion), &res); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return res, fmt.Errorf("backend handshake timed out after %s", s.cfg.HandshakeTimeout)
		}
		return res, fmt.Errorf("backend handshake failed: %w", err)
	}
	if res.ProtocolVersion != wire.ProtocolVersion {
		return res, fmt.Errorf("backend %q speaks protocol version %d, but this blanc requires version %d", res.Name, res.ProtocolVersion, wire.ProtocolVersion)
	}
	s.log.Info("backend handshake complete", "backend_name", res.Name, "protocol_version", res.ProtocolVersion, "changes", res.Capabilities.Changes)
	return res, nil
}

// initializeParams is what blanc sends in initialize: the protocol
// version, who it is, the store options and its built-in statuses.
func initializeParams(cfg Config, version int) wire.InitializeParams {
	options := make(map[string]string, len(cfg.Options))
	maps.Copy(options, cfg.Options)
	return wire.InitializeParams{
		ProtocolVersion: version,
		Client:          wire.ClientInfo{Name: clientName, Version: ClientVersion},
		Options:         options,
		BuiltinStatuses: wire.StatusesFromDomain(cfg.Builtins),
	}
}

func (s *supervisor) watch(c *conn) {
	<-c.done
	s.handleDeath(c)
}

func (s *supervisor) handleDeath(c *conn) {
	c.handled.Do(func() {
		s.mu.Lock()
		if s.closing || s.cur != c {
			s.mu.Unlock()
			return
		}
		cause := c.exitErr
		if s.dial == nil || s.cfg.MaxRestarts == 0 {
			s.perm = cause
			s.cur = nil
			s.mu.Unlock()
			s.log.Error("backend is gone and restarts are disabled", "error", cause)
			s.feed.closeAll()
			return
		}
		s.restarting = true
		s.ready = make(chan struct{})
		s.pending.Add(1)
		s.mu.Unlock()
		go s.restart(cause)
	})
}

func (s *supervisor) restart(cause error) {
	defer s.pending.Done()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-s.closed:
			cancel()
		case <-ctx.Done():
		}
	}()

	backoff := initialBackoff
	lastErr := cause
	for attempt := 1; attempt <= s.cfg.MaxRestarts; attempt++ {
		s.log.Warn("restarting backend", "attempt", attempt, "max_restarts", s.cfg.MaxRestarts, "backoff", backoff, "reason", lastErr)
		if !s.sleep(ctx, backoff) {
			s.finishRestart(nil, ErrClosed)
			return
		}
		c, err := s.tryStart(ctx)
		if err == nil {
			s.finishRestart(c, nil)
			return
		}
		lastErr = err
		s.log.Warn("backend restart attempt failed", "attempt", attempt, "error", err)
		backoff = min(backoff*2, maxBackoff)
	}
	s.finishRestart(nil, fmt.Errorf("%w; gave up restarting after %d attempts (last error: %v)", cause, s.cfg.MaxRestarts, lastErr))
}

func (s *supervisor) sleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-time.After(d):
		return true
	case <-ctx.Done():
		return false
	}
}

func (s *supervisor) tryStart(ctx context.Context) (*conn, error) {
	tr, err := s.dial()
	if err != nil {
		return nil, fmt.Errorf("start backend: %w", err)
	}
	c := s.newConn(tr)
	if _, err := s.handshake(ctx, c); err != nil {
		c.abort()
		return nil, err
	}
	if err := s.feed.resubscribe(ctx, c); err != nil {
		c.abort()
		return nil, err
	}
	return c, nil
}

func (s *supervisor) finishRestart(c *conn, failure error) {
	s.mu.Lock()
	ready := s.ready
	if failure != nil || s.closing {
		s.restarting = false
		s.cur = nil
		if failure != nil && !s.closing {
			s.perm = failure
		}
		closing := s.closing
		close(ready)
		s.mu.Unlock()
		if c != nil {
			c.abort()
		}
		if closing {
			s.log.Debug("backend restart abandoned because the store is closing")
		} else {
			s.log.Error("backend could not be restarted", "error", failure)
		}
		s.feed.closeAll()
		return
	}
	s.cur = c
	s.restarting = false
	close(ready)
	s.mu.Unlock()
	go s.watch(c)
	s.feed.reapply(c)
	s.log.Warn("backend restarted", "backend_name", s.backendName())
}

func (s *supervisor) current(ctx context.Context) (*conn, error) {
	for {
		s.mu.Lock()
		switch {
		case s.closing:
			s.mu.Unlock()
			return nil, ErrClosed
		case s.perm != nil:
			err := s.perm
			s.mu.Unlock()
			return nil, err
		case !s.restarting && s.cur != nil:
			c := s.cur
			s.mu.Unlock()
			return c, nil
		}
		ready := s.ready
		s.mu.Unlock()
		if ready == nil {
			return nil, ErrClosed
		}
		select {
		case <-ready:
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-s.closed:
			return nil, ErrClosed
		}
	}
}

func (s *supervisor) recovering() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.closing && s.perm == nil
}

func (s *supervisor) call(ctx context.Context, method string, params, result any, retryable bool) (err error) {
	parent := ctx
	ctx, cancel, applied := s.withTimeout(ctx)
	defer cancel()
	defer func() { err = s.describeTimeout(parent, applied, method, err) }()

	for attempt := 0; ; attempt++ {
		c, cerr := s.current(ctx)
		if cerr != nil {
			return cerr
		}
		cerr = c.call(ctx, method, params, result)
		if !errors.Is(cerr, ErrBackendExited) {
			return cerr
		}
		s.handleDeath(c)
		if !s.recovering() {
			return cerr
		}
		if errors.Is(cerr, errNotSent) || (retryable && attempt == 0) {
			s.log.Debug("retrying request after backend restart", "method", method, "attempt", attempt+1)
			continue
		}
		return fmt.Errorf("%w while %s was in flight, so it may or may not have been applied: %w", ErrBackendRestarted, method, cerr)
	}
}

// send writes a request on the current connection and returns without
// waiting for its answer. A request the connection could not take is sent
// again once the backend is back.
func (s *supervisor) send(ctx context.Context, method string, params any) (*pendingCall, error) {
	for {
		c, err := s.current(ctx)
		if err != nil {
			return nil, err
		}
		p, err := c.send(method, params)
		if !errors.Is(err, errNotSent) {
			return p, err
		}
		s.handleDeath(c)
		if !s.recovering() {
			return nil, err
		}
	}
}

func (s *supervisor) withTimeout(ctx context.Context) (context.Context, context.CancelFunc, bool) {
	limit := s.cfg.RequestTimeout
	if limit <= 0 {
		return ctx, func() {}, false
	}
	if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= limit {
		return ctx, func() {}, false
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	return ctx, cancel, true
}

func (s *supervisor) describeTimeout(parent context.Context, applied bool, method string, err error) error {
	if err == nil || !applied || parent.Err() != nil || !errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	s.log.Warn("backend request timed out", "method", method, "timeout", s.cfg.RequestTimeout)
	return fmt.Errorf("%w: %s timed out after %s: %w", ErrRequestTimeout, method, s.cfg.RequestTimeout, context.DeadlineExceeded)
}

func (s *supervisor) notify(method string, params any) error {
	s.mu.Lock()
	c := s.cur
	if s.restarting || c == nil {
		s.mu.Unlock()
		return fmt.Errorf("%w: backend is not connected right now", ErrBackendRestarted)
	}
	s.mu.Unlock()
	return c.notify(method, params)
}

func (s *supervisor) close(grace time.Duration) {
	s.mu.Lock()
	if s.closing {
		s.mu.Unlock()
		return
	}
	s.closing = true
	close(s.closed)
	c := s.cur
	s.mu.Unlock()

	s.feed.closeAll()
	s.pending.Wait()
	if c != nil {
		c.shutdown(grace)
	}
}

func read[R any](ctx context.Context, s *supervisor, method string, params any) (R, error) {
	var result R
	err := s.call(ctx, method, params, &result, true)
	return result, err
}

func write[R any](ctx context.Context, s *supervisor, method string, params any) (R, error) {
	var result R
	err := s.call(ctx, method, params, &result, false)
	return result, err
}
