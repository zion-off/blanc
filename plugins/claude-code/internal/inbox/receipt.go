package inbox

import "github.com/zion-off/blanc/plugins/claude-code/internal/session"

type Receipt struct {
	Session session.Session
	MsgID   string
	Bytes   int
}
