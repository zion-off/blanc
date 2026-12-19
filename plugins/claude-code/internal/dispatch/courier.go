package dispatch

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/zion-off/blanc/plugins/claude-code/internal/inbox"
	"github.com/zion-off/blanc/plugins/claude-code/internal/session"
)

type writeFailure struct{}

func (writeFailure) Error() string  { return "message could not be written to the session" }
func (writeFailure) Reason() string { return "the message could not be written to the session" }

var ErrWrite error = writeFailure{}

type Courier struct {
	sessions session.Finder
	sender   inbox.Sender
	newID    func() string
	fromName string
	log      *slog.Logger
}

func NewCourier(sessions session.Finder, sender inbox.Sender, newID func() string, fromName string, log *slog.Logger) *Courier {
	return &Courier{sessions: sessions, sender: sender, newID: newID, fromName: fromName, log: log}
}

func (c *Courier) Send(ctx context.Context, sessionID, body string) (inbox.Receipt, error) {
	target, err := c.sessions.Find(sessionID)
	if err != nil {
		return inbox.Receipt{}, fmt.Errorf("find session %s: %w", sessionID, err)
	}
	msgID := c.newID()
	written, err := c.sender.Send(ctx, target.SocketPath, inbox.Message{ID: msgID, FromName: c.fromName, Body: body})
	if err != nil {
		return inbox.Receipt{}, fmt.Errorf("%w: %w", ErrWrite, err)
	}
	c.log.Info("message written",
		"msg_id", msgID, "session", target.ID, "pid", target.PID, "session_status", target.Status,
		"claude_version", target.Version, "bytes", written, "result", "written")
	return inbox.Receipt{Session: target, MsgID: msgID, Bytes: written}, nil
}
