package inbox

import (
	"context"
	"fmt"
	"net"
	"time"
)

const (
	dialTimeout  = 5 * time.Second
	writeTimeout = 5 * time.Second
	maxBytes     = 900_000
)

type Sender interface {
	Send(ctx context.Context, socketPath string, m Message) (int, error)
}

type SocketSender struct{}

func (SocketSender) Send(ctx context.Context, socketPath string, m Message) (int, error) {
	line, err := m.wire()
	if err != nil {
		return 0, err
	}
	if len(line) > maxBytes {
		return 0, fmt.Errorf("message %s is %d bytes, over the %d byte limit", m.ID, len(line), maxBytes)
	}
	dialer := net.Dialer{Timeout: dialTimeout}
	conn, err := dialer.DialContext(ctx, "unix", socketPath)
	if err != nil {
		return 0, fmt.Errorf("connect to %s: %w", socketPath, err)
	}
	defer conn.Close()
	if err := conn.SetWriteDeadline(time.Now().Add(writeTimeout)); err != nil {
		return 0, fmt.Errorf("set write deadline: %w", err)
	}
	written, err := conn.Write(line)
	if err != nil {
		return written, fmt.Errorf("write to %s: %w", socketPath, err)
	}
	return written, nil
}
