package external

import (
	"bufio"
	"context"
	"fmt"
	"log/slog"
	"strconv"

	"github.com/zion-off/blanc/internal/store/external/wire"
)

// Probe is a backend program started on its own and spoken to one message
// at a time, for checks of the protocol itself that a Store hides: the
// version check of initialize and the replies to malformed or out of order
// messages.
type Probe struct {
	tr     *processTransport
	out    *bufio.Reader
	cfg    Config
	nextID int64
}

// StartProbe starts command with cfg.Args. Nothing is sent until the
// caller sends it.
func StartProbe(command string, cfg Config, log *slog.Logger) (*Probe, error) {
	cfg = cfg.withDefaults()
	tr, err := startProcess(command, cfg.Args, log.With("component", "external-probe", "command", command))
	if err != nil {
		return nil, fmt.Errorf("start backend %q: %w", command, err)
	}
	return &Probe{tr: tr, out: bufio.NewReader(tr), cfg: cfg}, nil
}

// Initialize sends initialize with the given protocol version and the
// options and built-in statuses blanc would send, and returns the reply.
func (p *Probe) Initialize(ctx context.Context, version int) (wire.Message, error) {
	return p.Call(ctx, wire.MethodInitialize, initializeParams(p.cfg, version))
}

// Call sends a request and returns the reply to it, skipping any
// notification that comes first.
func (p *Probe) Call(ctx context.Context, method string, params any) (wire.Message, error) {
	p.nextID++
	req, err := wire.NewRequest(p.nextID, method, params)
	if err != nil {
		return wire.Message{}, err
	}
	line, err := wire.Encode(req)
	if err != nil {
		return wire.Message{}, err
	}
	if _, err := p.tr.Write(line); err != nil {
		return wire.Message{}, fmt.Errorf("send %s: %w", method, err)
	}
	id := strconv.FormatInt(p.nextID, 10)
	for {
		msg, err := p.Receive(ctx)
		if err != nil || (msg.IsResponse() && string(msg.ID) == id) {
			return msg, err
		}
	}
}

// Send writes line as it is, followed by a newline.
func (p *Probe) Send(line string) error {
	_, err := p.tr.Write([]byte(line + "\n"))
	return err
}

// Receive returns the next message the backend sends.
func (p *Probe) Receive(ctx context.Context) (wire.Message, error) {
	type result struct {
		line []byte
		err  error
	}
	got := make(chan result, 1)
	go func() {
		line, err := p.out.ReadBytes('\n')
		got <- result{line, err}
	}()
	select {
	case r := <-got:
		if r.err != nil {
			return wire.Message{}, fmt.Errorf("read from backend: %w", r.err)
		}
		return wire.Decode(r.line)
	case <-ctx.Done():
		return wire.Message{}, ctx.Err()
	}
}

// Close closes the program's input and waits for it to exit, killing it
// after the shutdown grace.
func (p *Probe) Close() error {
	p.tr.CloseInput()
	p.tr.Wait(p.cfg.ShutdownGrace)
	return nil
}
