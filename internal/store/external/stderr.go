package external

import (
	"bytes"
	"log/slog"
	"strings"
	"sync"
)

const stderrTailLines = 10

type stderrSink struct {
	log *slog.Logger

	mu      sync.Mutex
	partial []byte
	tail    []string
}

func newStderrSink(log *slog.Logger) *stderrSink {
	return &stderrSink{log: log}
}

func (s *stderrSink) Write(p []byte) (int, error) {
	s.mu.Lock()
	s.partial = append(s.partial, p...)
	var lines []string
	for {
		i := bytes.IndexByte(s.partial, '\n')
		if i < 0 {
			break
		}
		lines = append(lines, strings.TrimRight(string(s.partial[:i]), "\r"))
		s.partial = s.partial[i+1:]
	}
	s.mu.Unlock()
	for _, line := range lines {
		s.record(line)
	}
	return len(p), nil
}

func (s *stderrSink) Flush() {
	s.mu.Lock()
	rest := strings.TrimSpace(string(s.partial))
	s.partial = nil
	s.mu.Unlock()
	if rest != "" {
		s.record(rest)
	}
}

func (s *stderrSink) record(line string) {
	s.mu.Lock()
	s.tail = append(s.tail, line)
	if len(s.tail) > stderrTailLines {
		s.tail = s.tail[len(s.tail)-stderrTailLines:]
	}
	s.mu.Unlock()
	s.log.Info("backend output", "backend_stderr", line)
}

func (s *stderrSink) Tail() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.Join(s.tail, " | ")
}
