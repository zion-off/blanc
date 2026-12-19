package dispatch

import (
	"context"
	"log/slog"

	"github.com/zion-off/blanc/plugins/claude-code/internal/blanc"
	"github.com/zion-off/blanc/plugins/claude-code/internal/text"
)

const (
	DeliveryKey     = "claude.delivery"
	deliveryMaxText = 300
)

type DeliveryRecorder struct {
	meta MetaWriter
	log  *slog.Logger
}

func NewDeliveryRecorder(meta MetaWriter, log *slog.Logger) DeliveryRecorder {
	return DeliveryRecorder{meta: meta, log: log}
}

func (r DeliveryRecorder) Record(ctx context.Context, ref blanc.Ref, current map[string]string, state string) {
	state = text.OneLine(state, deliveryMaxText)
	if current[DeliveryKey] == state {
		return
	}
	if err := r.meta.SetMeta(ctx, ref, DeliveryKey, state); err != nil {
		r.log.Warn("delivery state not recorded", "target", ref.String(), "state", state, "error", err)
	}
}
