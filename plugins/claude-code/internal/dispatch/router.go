package dispatch

import (
	"context"
	"log/slog"

	"github.com/zion-off/blanc/plugins/claude-code/internal/notice"
	"github.com/zion-off/blanc/plugins/claude-code/internal/session"
)

type Delivery interface {
	Deliver(ctx context.Context, n notice.Notice) error
}

type Spawning interface {
	Spawn(ctx context.Context, n notice.Notice) error
}

type Router struct {
	delivery Delivery
	spawning Spawning
	log      *slog.Logger
}

func NewRouter(delivery Delivery, spawning Spawning, log *slog.Logger) Router {
	return Router{delivery: delivery, spawning: spawning, log: log}
}

func (r Router) Dispatch(ctx context.Context, n notice.Notice) error {
	if n.Target != session.NewID {
		return r.delivery.Deliver(ctx, n)
	}
	if n.Kind != notice.Assigned {
		r.log.Debug("notice for a session that is not started yet", "notice", string(n.Kind), "target", ref(n))
		return nil
	}
	return r.spawning.Spawn(ctx, n)
}
