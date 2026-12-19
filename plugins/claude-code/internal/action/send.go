package action

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/zion-off/blanc/plugins/claude-code/internal/inbox"
	"github.com/zion-off/blanc/plugins/claude-code/internal/protocol"
	"github.com/zion-off/blanc/plugins/claude-code/internal/text"
)

const sendID = "send"

var errEmptyMessage = errors.New("the message is empty")

type Messenger interface {
	Send(ctx context.Context, sessionID, body string) (inbox.Receipt, error)
}

type SendMessage struct{ messenger Messenger }

func NewSendMessage(messenger Messenger) SendMessage { return SendMessage{messenger: messenger} }

func (SendMessage) Definition() protocol.Action {
	return protocol.Action{ID: sendID, Label: "Send message", Input: &protocol.ActionInput{Prompt: "Message to the session"}}
}

func (SendMessage) Available(subject protocol.Subject) bool { return available(subject) }

func (a SendMessage) Execute(ctx context.Context, req protocol.RunRequest) (string, error) {
	id, err := target(req.Subject)
	if err != nil {
		return "", err
	}
	body := strings.TrimSpace(req.Input)
	if body == "" {
		return "", errEmptyMessage
	}
	receipt, err := a.messenger.Send(ctx, id, body)
	if err != nil {
		return "", fmt.Errorf("send the message: %w", err)
	}
	label := text.OneLine(receipt.Session.Name, 40)
	if label == "" {
		label = receipt.Session.ID
	}
	return fmt.Sprintf("Message written to %s", label), nil
}
