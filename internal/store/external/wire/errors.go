package wire

import (
	"errors"
	"fmt"

	"github.com/zion-off/blanc/internal/domain"
)

const (
	KindNotFound      = "not_found"
	KindAlreadyExists = "already_exists"
	KindInvalid       = "invalid"
	KindInUse         = "in_use"
	KindConflict      = "conflict"
	KindInternal      = "internal"
)

var kinds = []struct {
	sentinel error
	kind     string
}{
	{domain.ErrNotFound, KindNotFound},
	{domain.ErrAlreadyExists, KindAlreadyExists},
	{domain.ErrInvalid, KindInvalid},
	{domain.ErrInUse, KindInUse},
	{domain.ErrConflict, KindConflict},
}

type RPCError struct {
	Code    int        `json:"code"`
	Message string     `json:"message"`
	Data    *ErrorData `json:"data,omitempty"`
}

type ErrorData struct {
	Kind string `json:"kind"`
}

func (e *RPCError) Error() string { return e.Message }

func ErrorFor(err error) *RPCError {
	var rpc *RPCError
	if errors.As(err, &rpc) {
		return rpc
	}
	return &RPCError{Code: CodeServer, Message: err.Error(), Data: &ErrorData{Kind: kindOf(err)}}
}

func kindOf(err error) string {
	for _, k := range kinds {
		if errors.Is(err, k.sentinel) {
			return k.kind
		}
	}
	return KindInternal
}

func (e *RPCError) ToError() error {
	if e.Code != CodeServer || e.Data == nil {
		return fmt.Errorf("backend protocol error %d: %s", e.Code, e.Message)
	}
	for _, k := range kinds {
		if k.kind == e.Data.Kind {
			return domain.WithKind(k.sentinel, e.Message)
		}
	}
	return fmt.Errorf("backend error: %s", e.Message)
}
