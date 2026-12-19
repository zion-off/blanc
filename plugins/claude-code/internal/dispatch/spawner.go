package dispatch

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/zion-off/blanc/plugins/claude-code/internal/notice"
)

type SessionPlanner interface {
	Plan(ctx context.Context, n notice.Notice) (Plan, error)
}

type SessionLauncher interface {
	Launch(ctx context.Context, plan Plan) (string, error)
}

type Spawner struct {
	planner  SessionPlanner
	launcher SessionLauncher
	assigner Assigner
	recorder Recorder
	log      *slog.Logger
}

func NewSpawner(planner SessionPlanner, launcher SessionLauncher, assigner Assigner, recorder Recorder, log *slog.Logger) *Spawner {
	return &Spawner{planner: planner, launcher: launcher, assigner: assigner, recorder: recorder, log: log}
}

func (s *Spawner) Spawn(ctx context.Context, n notice.Notice) error {
	plan, err := s.planner.Plan(ctx, n)
	if err != nil {
		return s.fail(ctx, n, err)
	}
	id, err := s.launcher.Launch(ctx, plan)
	if err != nil {
		return s.fail(ctx, n, err)
	}
	identity := n.WithSession(id).Identity
	if err := s.assigner.Assign(ctx, refOf(n), identity); err != nil {
		return s.fail(ctx, n, &stageError{reason: "the session started but the assignee could not be updated", err: err})
	}
	s.log.Info("session started", "target", ref(n), "session", id, "cwd", plan.Cwd, "name", plan.Name, "assignee", identity)
	return nil
}

func (s *Spawner) fail(ctx context.Context, n notice.Notice, err error) error {
	why := "the session could not be started"
	var r reasoned
	if errors.As(err, &r) {
		why = r.Reason()
	}
	s.recorder.Record(ctx, refOf(n), n.Record.Meta, "failed: "+why)
	return fmt.Errorf("start a session for %s: %w", ref(n), err)
}
