package terminal

import (
	"context"
	"errors"

	"github.com/zion-off/blanc/plugins/claude-code/internal/session"
)

var (
	ErrUnavailable = errors.New("terminal is not available")
	ErrUnsupported = errors.New("terminal does not support this")
)

type Prompt func(sessionID string) (string, error)

type StartSpec struct {
	SessionID string
	Name      string
	Cwd       string
	Prompt    Prompt
}

type ResumeSpec struct {
	SessionID string
	Cwd       string
}

type Started struct {
	SessionID       string
	PromptDelivered bool
}

type Starter interface {
	Start(ctx context.Context, spec StartSpec) (Started, error)
}

type Resumer interface {
	Resume(ctx context.Context, spec ResumeSpec) error
}

type Focuser interface {
	Focus(ctx context.Context, target session.Session) error
}

type Terminal interface {
	Starter
	Resumer
}

type Selected struct {
	Starter
	Resumer
	Focuser
}
