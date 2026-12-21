package action

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/zion-off/blanc/plugins/claude-code/internal/protocol"
	"github.com/zion-off/blanc/plugins/claude-code/internal/session"
	"github.com/zion-off/blanc/plugins/claude-code/internal/terminal"
)

const openID = "open"

type Directories interface {
	ForSession(ctx context.Context, id string, subject protocol.Subject) (string, error)
}

type OpenSession struct {
	sessions session.Finder
	focuser  terminal.Focuser
	resumer  terminal.Resumer
	dirs     Directories
	log      *slog.Logger
}

func NewOpenSession(sessions session.Finder, focuser terminal.Focuser, resumer terminal.Resumer, dirs Directories, log *slog.Logger) OpenSession {
	return OpenSession{sessions: sessions, focuser: focuser, resumer: resumer, dirs: dirs, log: log}
}

func (OpenSession) Definition() protocol.Action {
	return protocol.Action{ID: openID, Label: "Open session"}
}

func (OpenSession) Available(subject protocol.Subject) bool { return available(subject) }

func (a OpenSession) Execute(ctx context.Context, req protocol.RunRequest) (string, error) {
	id, err := target(req.Subject)
	if err != nil {
		return "", err
	}
	found, err := a.sessions.Find(id)
	switch {
	case err == nil || errors.Is(err, session.ErrNoInbox):
		return a.focus(ctx, found)
	case errors.Is(err, session.ErrNotLive) || errors.Is(err, session.ErrNotFound):
		return a.resume(ctx, id, found.Cwd, req.Subject)
	}
	return "", fmt.Errorf("find session %s: %w", id, err)
}

func (a OpenSession) focus(ctx context.Context, found session.Session) (string, error) {
	if err := a.focuser.Focus(ctx, found); err != nil {
		return "", fmt.Errorf("open session %s: %w", found.ID, err)
	}
	return "Switched to the session", nil
}

func (a OpenSession) resume(ctx context.Context, id, cwd string, subject protocol.Subject) (string, error) {
	if cwd == "" {
		var err error
		if cwd, err = a.dirs.ForSession(ctx, id, subject); err != nil {
			return "", fmt.Errorf("resume session %s: %w", id, err)
		}
	}
	if err := a.resumer.Resume(ctx, terminal.ResumeSpec{SessionID: id, Cwd: cwd}); err != nil {
		return "", fmt.Errorf("resume session %s: %w", id, err)
	}
	a.log.Info("session resumed", "session", id, "cwd", cwd)
	return "The session was not running, so it was resumed in a new window", nil
}
