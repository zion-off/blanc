package domain

import (
	"errors"
	"fmt"
)

var (
	ErrNotFound      = errors.New("not found")
	ErrAlreadyExists = errors.New("already exists")
	ErrInvalid       = errors.New("invalid input")
	ErrInUse         = errors.New("in use")
	ErrConflict      = errors.New("conflict")
)

type Error struct {
	kind error
	msg  string
}

func (e *Error) Error() string { return e.msg }

func (e *Error) Unwrap() error { return e.kind }

func WithKind(kind error, msg string) error {
	return &Error{kind: kind, msg: msg}
}

func NotFound(entity, ref string) error {
	return &Error{kind: ErrNotFound, msg: fmt.Sprintf("%s %q not found", entity, ref)}
}

func AlreadyExists(entity, ref string) error {
	return &Error{kind: ErrAlreadyExists, msg: fmt.Sprintf("%s %q already exists", entity, ref)}
}

func InUse(entity, ref, reason string) error {
	return &Error{kind: ErrInUse, msg: fmt.Sprintf("%s %q is in use: %s", entity, ref, reason)}
}

func Conflict(entity, ref string) error {
	return &Error{kind: ErrConflict, msg: fmt.Sprintf("%s %q was changed concurrently; try again", entity, ref)}
}

func Invalid(format string, args ...any) error {
	return &Error{kind: ErrInvalid, msg: fmt.Sprintf(format, args...)}
}
