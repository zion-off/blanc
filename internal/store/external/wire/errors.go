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

// ErrorData is the data of a domain error. Index and ID name the entry of
// a batch write that failed; Index is a pointer so that entry 0 is sent.
type ErrorData struct {
	Kind  string `json:"kind"`
	Index *int   `json:"index,omitempty"`
	ID    int64  `json:"id,omitempty"`
}

// missingMethod is the message of a request the backend answered with
// -32601: it does not implement the method.
const missingMethod = "the backend does not implement a method blanc needs"

func (e *RPCError) Error() string { return e.Message }

func ErrorFor(err error) *RPCError {
	var rpc *RPCError
	if errors.As(err, &rpc) {
		return rpc
	}
	data := &ErrorData{Kind: kindOf(err)}
	var entry *domain.BatchError
	if errors.As(err, &entry) {
		index := entry.Index
		data.Index, data.ID = &index, entry.ID
	}
	return &RPCError{Code: CodeServer, Message: err.Error(), Data: data}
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
	switch {
	case e.Code == CodeMethodNotFound:
		return fmt.Errorf("%s (%s)", missingMethod, e.Message)
	case e.Code != CodeServer || e.Data == nil:
		return fmt.Errorf("backend protocol error %d: %s", e.Code, e.Message)
	}
	err := e.domainError()
	if e.Data.Index != nil {
		return domain.InEntry(*e.Data.Index, e.Data.ID, err)
	}
	return err
}

func (e *RPCError) domainError() error {
	for _, k := range kinds {
		if k.kind == e.Data.Kind {
			return domain.WithKind(k.sentinel, e.Message)
		}
	}
	return fmt.Errorf("backend error: %s", e.Message)
}
