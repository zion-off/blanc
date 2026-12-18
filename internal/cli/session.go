package cli

import (
	"context"
	"errors"
	"io"
	"sync"
)

type session struct {
	opener ServiceOpener
	req    OpenRequest

	once   sync.Once
	rt     Runtime
	closer io.Closer
	err    error
}

func newSession(opener ServiceOpener, global Global, mirrorLogs bool) *session {
	return &session{opener: opener, req: OpenRequest{Global: global, MirrorLogs: mirrorLogs}}
}

func (s *session) Runtime(ctx context.Context) (Runtime, error) {
	s.once.Do(func() {
		s.rt, s.closer, s.err = s.opener.Open(ctx, s.req)
	})
	return s.rt, s.err
}

func (s *session) Close() error {
	if s.closer == nil {
		return nil
	}
	return s.closer.Close()
}

func (s *session) closeInto(err *error) {
	if closeErr := s.Close(); closeErr != nil {
		*err = errors.Join(*err, closeErr)
	}
}
