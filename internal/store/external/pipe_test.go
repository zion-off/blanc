package external_test

import (
	"context"
	"io"
	"log/slog"
	"time"

	"github.com/zion-off/blanc/internal/store"
	"github.com/zion-off/blanc/internal/store/external/server"
)

func discard() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

type pipeTransport struct {
	toServer   *io.PipeWriter
	fromServer *io.PipeReader
	serverIn   *io.PipeReader
	done       chan struct{}
}

func newPipeTransport(open store.Factory) *pipeTransport {
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	p := &pipeTransport{toServer: inW, fromServer: outR, serverIn: inR, done: make(chan struct{})}
	go func() {
		defer close(p.done)
		server.Serve(context.Background(), inR, outW, open, discard())
		outW.Close()
	}()
	return p
}

func (p *pipeTransport) Read(b []byte) (int, error) { return p.fromServer.Read(b) }

func (p *pipeTransport) Write(b []byte) (int, error) { return p.toServer.Write(b) }

func (p *pipeTransport) CloseInput() error { return p.toServer.Close() }

func (p *pipeTransport) Kill() error {
	p.toServer.Close()
	return p.serverIn.Close()
}

func (p *pipeTransport) StderrTail() string { return "" }

func (p *pipeTransport) Wait(grace time.Duration) error {
	select {
	case <-p.done:
	case <-time.After(grace):
		p.Kill()
		<-p.done
	}
	return nil
}
