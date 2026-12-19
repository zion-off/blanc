package action

import (
	"errors"

	"github.com/zion-off/blanc/plugins/claude-code/internal/protocol"
	"github.com/zion-off/blanc/plugins/claude-code/internal/session"
)

var (
	errNotAssigned = errors.New("this is not assigned to a Claude session")
	errNotStarted  = errors.New("the Claude session has not started yet")
)

func available(subject protocol.Subject) bool {
	return subject.AssigneeID != "" && subject.AssigneeID != session.NewID
}

func target(subject protocol.Subject) (string, error) {
	switch subject.AssigneeID {
	case "":
		return "", errNotAssigned
	case session.NewID:
		return "", errNotStarted
	}
	return subject.AssigneeID, nil
}
