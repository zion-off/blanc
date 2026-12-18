package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"syscall"
	"unicode"

	"github.com/zion-off/blanc/internal/domain"
)

const (
	ExitOK          = 0
	ExitFailure     = 1
	ExitUsage       = 2
	ExitInterrupted = 130
)

var (
	errCancelled    = errors.New("cancelled")
	errUsagePrinted = errors.New("usage printed")
)

type usageError struct{ msg string }

func (e *usageError) Error() string { return e.msg }

func usagef(format string, args ...any) error {
	return &usageError{msg: fmt.Sprintf(format, args...)}
}

type hintedError struct {
	err  error
	hint string
}

func (e *hintedError) Error() string { return e.err.Error() + "; " + e.hint }

func (e *hintedError) Unwrap() error { return e.err }

func withHint(err error, hint string) error {
	if err == nil || !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	return &hintedError{err: err, hint: hint}
}

func exitCode(ctx context.Context, err error) int {
	var usage *usageError
	switch {
	case err == nil:
		if ctx.Err() != nil {
			return ExitInterrupted
		}
		return ExitOK
	case errors.Is(err, syscall.EPIPE):
		return ExitOK
	case errors.Is(err, errCancelled), errors.Is(err, context.Canceled), ctx.Err() != nil:
		return ExitInterrupted
	case errors.Is(err, errUsagePrinted), errors.As(err, &usage), errors.Is(err, domain.ErrInvalid):
		return ExitUsage
	}
	return ExitFailure
}

func silent(err error) bool {
	return errors.Is(err, syscall.EPIPE) || errors.Is(err, errUsagePrinted) || errors.Is(err, context.Canceled)
}

func message(err error) string {
	return lowerFirst(err.Error())
}

func lowerFirst(s string) string {
	runes := []rune(s)
	if len(runes) > 1 && unicode.IsUpper(runes[0]) && unicode.IsLower(runes[1]) {
		runes[0] = unicode.ToLower(runes[0])
	}
	return strings.TrimSpace(string(runes))
}
