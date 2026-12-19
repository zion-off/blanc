package dispatch

import (
	"context"

	"github.com/zion-off/blanc/plugins/claude-code/internal/blanc"
	"github.com/zion-off/blanc/plugins/claude-code/internal/notice"
)

type Renderer interface {
	Render(n notice.Notice) (string, error)
}

type Recorder interface {
	Record(ctx context.Context, ref blanc.Ref, current map[string]string, state string)
}

type Assigner interface {
	Assign(ctx context.Context, ref blanc.Ref, assignee string) error
}

type ListSource interface {
	Lists(ctx context.Context) ([]blanc.List, error)
}

type MetaWriter interface {
	SetMeta(ctx context.Context, ref blanc.Ref, key, value string) error
}

func refOf(n notice.Notice) blanc.Ref {
	return blanc.Ref{Kind: n.RecordKind, ID: n.Record.ID}
}
