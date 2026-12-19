package proc

import (
	"bytes"
	"os/exec"
	"time"
)

func Contain(cmd *exec.Cmd, waitDelay time.Duration) {
	cmd.WaitDelay = waitDelay
	killGroupOnCancel(cmd)
}

type Buffer struct {
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func NewBuffer(limit int) *Buffer { return &Buffer{limit: limit} }

func (b *Buffer) Write(p []byte) (int, error) {
	room := max(b.limit-b.buf.Len(), 0)
	b.buf.Write(p[:min(room, len(p))])
	b.truncated = b.truncated || len(p) > room
	return len(p), nil
}

func (b *Buffer) Truncated() bool { return b.truncated }

func (b *Buffer) Bytes() []byte { return b.buf.Bytes() }

func (b *Buffer) String() string { return b.buf.String() }
