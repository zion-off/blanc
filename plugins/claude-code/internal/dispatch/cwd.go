package dispatch

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/zion-off/blanc/plugins/claude-code/internal/notice"
	"github.com/zion-off/blanc/plugins/claude-code/internal/protocol"
)

const CwdKey = "claude.cwd"

var errNoCwd = errors.New("no working directory: set claude.cwd on the list or session.default_cwd in the plugin configuration")

type WorkingDirectory struct {
	lists  ListSource
	fixed  string
	expand func(string) string
}

func NewWorkingDirectory(lists ListSource, fixed string, expand func(string) string) WorkingDirectory {
	return WorkingDirectory{lists: lists, fixed: fixed, expand: expand}
}

func (w WorkingDirectory) For(ctx context.Context, n notice.Notice) (string, error) {
	return w.ForRecord(ctx, n.RecordKind, n.Record)
}

func (w WorkingDirectory) ForRecord(ctx context.Context, kind protocol.Kind, record protocol.Record) (string, error) {
	configured, err := w.listSetting(ctx, kind, record)
	if err != nil {
		return "", err
	}
	for _, candidate := range []string{configured, w.fixed} {
		if candidate != "" {
			return w.expand(candidate), nil
		}
	}
	return "", errNoCwd
}

func (w WorkingDirectory) listSetting(ctx context.Context, kind protocol.Kind, record protocol.Record) (string, error) {
	if kind == protocol.KindList {
		return strings.TrimSpace(record.Meta[CwdKey]), nil
	}
	lists, err := w.lists.Lists(ctx)
	if err != nil {
		return "", fmt.Errorf("find the list of item %d: %w", record.ID, err)
	}
	for _, list := range lists {
		if list.ID == record.ListID {
			return strings.TrimSpace(list.Meta[CwdKey]), nil
		}
	}
	return "", nil
}
