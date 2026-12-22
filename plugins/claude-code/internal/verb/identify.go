package verb

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strconv"

	"github.com/zion-off/blanc/plugins/claude-code/internal/protocol"
	"github.com/zion-off/blanc/plugins/claude-code/internal/session"
)

const (
	sessionIDEnv = "CLAUDE_CODE_SESSION_ID"
	claudePIDEnv = "CLAUDE_PID"
)

type Lineage interface {
	Descends(ctx context.Context, pid, ancestor int) (bool, error)
}

type ProcessSessions interface {
	ByPID(pid int) (session.Session, error)
}

type Identify struct {
	getenv   func(string) string
	pid      int
	lineage  Lineage
	sessions ProcessSessions
	log      *slog.Logger
}

func NewIdentify(getenv func(string) string, pid int, lineage Lineage, sessions ProcessSessions, log *slog.Logger) Identify {
	return Identify{getenv: getenv, pid: pid, lineage: lineage, sessions: sessions, log: log}
}

func (i Identify) Run(ctx context.Context, _ []string, _ io.Reader, out io.Writer) error {
	id, rawPID := i.getenv(sessionIDEnv), i.getenv(claudePIDEnv)
	if id == "" || rawPID == "" {
		i.log.Debug("caller is not a claude session", "session_id_set", id != "", "claude_pid_set", rawPID != "")
		return nil
	}
	claudePID, err := strconv.Atoi(rawPID)
	if err != nil || claudePID < 1 {
		return fmt.Errorf("%s %q is not a process id", claudePIDEnv, rawPID)
	}
	descends, err := i.lineage.Descends(ctx, i.pid, claudePID)
	if err != nil {
		return fmt.Errorf("check that process %d descends from %d: %w", i.pid, claudePID, err)
	}
	if !descends {
		i.log.Info("caller not claimed: the session variables are inherited from a process that is not an ancestor", "session", id, "claude_pid", claudePID)
		return nil
	}
	found, err := i.sessions.ByPID(claudePID)
	if err != nil {
		return fmt.Errorf("read the session of process %d: %w", claudePID, err)
	}
	if found.ID != id {
		i.log.Warn("caller not claimed: the session registry names another session", "session", id, "registered", found.ID, "claude_pid", claudePID)
		return nil
	}
	i.log.Info("caller claimed", "session", id, "claude_pid", claudePID)
	return protocol.Encode(out, protocol.Identity{ID: id})
}
