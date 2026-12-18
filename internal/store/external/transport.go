package external

import (
	"errors"
	"io"
	"time"
)

var (
	ErrBackendExited = errors.New("backend exited")
	ErrClosed        = errors.New("backend connection closed")

	ErrBackendRestarted = errors.New("backend restarted")
	ErrRequestTimeout   = errors.New("backend request timed out")

	errNotSent = errors.New("request was not sent")
)

type Transport interface {
	io.Reader
	io.Writer
	CloseInput() error
	Wait(grace time.Duration) error
	Kill() error
	StderrTail() string
}
