package dispatch

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/zion-off/blanc/plugins/claude-code/internal/inbox"
	"github.com/zion-off/blanc/plugins/claude-code/internal/notice"
	"github.com/zion-off/blanc/plugins/claude-code/internal/session"
)

type Messenger interface {
	Send(ctx context.Context, sessionID, body string) (inbox.Receipt, error)
}

type Deliverer struct {
	messenger Messenger
	renderer  Renderer
	recorder  Recorder
	log       *slog.Logger
}

func NewDeliverer(messenger Messenger, renderer Renderer, recorder Recorder, log *slog.Logger) *Deliverer {
	return &Deliverer{messenger: messenger, renderer: renderer, recorder: recorder, log: log}
}

func (d *Deliverer) Deliver(ctx context.Context, n notice.Notice) error {
	body, err := d.renderer.Render(n)
	if err != nil {
		return d.fail(ctx, n, "the message could not be built", err)
	}
	receipt, err := d.messenger.Send(ctx, n.Target, body)
	if err != nil {
		return d.fail(ctx, n, reason(err), err)
	}
	d.log.Info("notice delivered", "notice", string(n.Kind), "target", ref(n), "session", n.Target, "msg_id", receipt.MsgID)
	d.record(ctx, n, writtenState(receipt.Session))
	return nil
}

func (d *Deliverer) fail(ctx context.Context, n notice.Notice, why string, err error) error {
	d.record(ctx, n, "failed: "+why)
	return fmt.Errorf("deliver the %s notice for %s to session %s (%s): %w", n.Kind, ref(n), n.Target, why, err)
}

func (d *Deliverer) record(ctx context.Context, n notice.Notice, state string) {
	if n.Kind == notice.Assigned || n.Kind == notice.Changed {
		d.recorder.Record(ctx, refOf(n), n.Record.Meta, state)
	}
}

type reasoned interface{ Reason() string }

func reason(err error) string {
	var r reasoned
	if errors.As(err, &r) {
		return r.Reason()
	}
	return "the message could not be delivered"
}

func writtenState(target session.Session) string {
	switch target.Status {
	case "busy":
		return "written, the session is busy and will read it after its current step"
	case "waiting":
		return "written, the session is waiting for an answer and will read it afterwards"
	}
	return "written"
}

func ref(n notice.Notice) string { return refOf(n).String() }
