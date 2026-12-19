package inbox

import (
	"encoding/json"
	"fmt"
	"strings"
)

const (
	closingTag = "</cross-session-message"
	safeTag    = "<\\/cross-session-message"
)

type Message struct {
	ID       string
	FromName string
	Body     string
}

type envelope struct {
	MsgV     int         `json:"msgV"`
	MsgID    string      `json:"msg_id"`
	Type     string      `json:"type"`
	Message  chatMessage `json:"message"`
	Priority string      `json:"priority"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func sanitizeName(name string) string {
	replacer := strings.NewReplacer(`"`, "", `\`, "", "<", "", ">", "", "\n", " ", "\r", " ")
	return strings.TrimSpace(replacer.Replace(name))
}

func (m Message) wire() ([]byte, error) {
	body := strings.ReplaceAll(m.Body, closingTag, safeTag)
	content := fmt.Sprintf("<cross-session-message from-name=\"%s\">\n%s\n</cross-session-message>", sanitizeName(m.FromName), body)
	line, err := json.Marshal(envelope{
		MsgV: 1, MsgID: m.ID, Type: "user", Priority: "next",
		Message: chatMessage{Role: "user", Content: content},
	})
	if err != nil {
		return nil, fmt.Errorf("encode message %s: %w", m.ID, err)
	}
	return append(line, '\n'), nil
}
