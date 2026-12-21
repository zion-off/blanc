package dispatch

import (
	"context"
	"errors"
	"log/slog"

	"github.com/zion-off/blanc/plugins/claude-code/internal/protocol"
	"github.com/zion-off/blanc/plugins/claude-code/internal/session"
)

type TranscriptSource interface {
	Cwd(id string) (string, error)
}

type RecordDirectory interface {
	ForRecord(ctx context.Context, kind protocol.Kind, record protocol.Record) (string, error)
}

type ResumeDirectory struct {
	transcripts TranscriptSource
	fallback    RecordDirectory
	isDir       func(string) bool
	log         *slog.Logger
}

func NewResumeDirectory(transcripts TranscriptSource, fallback RecordDirectory, isDir func(string) bool, log *slog.Logger) ResumeDirectory {
	return ResumeDirectory{transcripts: transcripts, fallback: fallback, isDir: isDir, log: log}
}

func (r ResumeDirectory) ForSession(ctx context.Context, id string, subject protocol.Subject) (string, error) {
	if cwd, ok := r.recorded(id); ok {
		return cwd, nil
	}
	kind, record, err := subject.Record()
	if err != nil {
		return "", err
	}
	cwd, err := r.fallback.ForRecord(ctx, kind, record)
	if err != nil {
		return "", err
	}
	r.log.Info("resume directory taken from the configuration", "session", id, "cwd", cwd)
	return cwd, nil
}

func (r ResumeDirectory) recorded(id string) (string, bool) {
	cwd, err := r.transcripts.Cwd(id)
	switch {
	case errors.Is(err, session.ErrNoTranscript):
		r.log.Debug("no transcript to resume from", "session", id, "reason", err)
		return "", false
	case err != nil:
		r.log.Warn("transcript unreadable", "session", id, "error", err)
		return "", false
	case !r.isDir(cwd):
		r.log.Warn("directory of the transcript no longer exists", "session", id, "cwd", cwd)
		return "", false
	}
	r.log.Info("resume directory taken from the transcript", "session", id, "cwd", cwd)
	return cwd, true
}
