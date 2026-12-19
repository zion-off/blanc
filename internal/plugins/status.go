package plugins

import (
	"context"
	"fmt"
	"sync"
	"time"
)

type Status struct {
	Name            string
	Path            string
	Timeout         time.Duration
	MenuTimeout     time.Duration
	Version         string
	ProtocolVersion int
	Subscribe       []string
	Problem         string
}

func (s *Set) Status(ctx context.Context) []Status {
	statuses := make([]Status, len(s.plugins))
	var wg sync.WaitGroup
	for i, p := range s.plugins {
		wg.Go(func() { statuses[i] = p.status(ctx) })
	}
	wg.Wait()
	return statuses
}

func (p *plugin) status(ctx context.Context) Status {
	st := Status{Name: p.spec.Name, Path: p.path, Timeout: p.spec.CallTimeout(), MenuTimeout: p.spec.MenuTimeout()}
	if p.missing != nil {
		st.Problem = p.missing.Error()
		return st
	}
	d := p.description(ctx)
	st.Version, st.ProtocolVersion, st.Subscribe = d.version, d.protocolVersion, d.subscribe
	if !d.supported() {
		st.Problem = fmt.Sprintf("protocol version %d is not supported", d.protocolVersion)
	}
	return st
}
