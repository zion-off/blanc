package plugins

import (
	"context"
	"sync"
	"time"
)

type Status struct {
	Name            string
	Path            string
	Timeout         time.Duration
	MenuTimeout     time.Duration
	CheckTimeout    time.Duration
	Version         string
	ProtocolVersion int
	Subscribe       []string
	Check           []string
	Identify        bool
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
	st := Status{Name: p.spec.Name, Path: p.path, Timeout: p.spec.CallTimeout(), MenuTimeout: p.spec.MenuTimeout(), CheckTimeout: p.spec.CheckTimeout()}
	if p.missing != nil {
		st.Problem = p.missing.Error()
		return st
	}
	d := p.description(ctx)
	st.Version, st.ProtocolVersion, st.Subscribe, st.Check = d.version, d.protocolVersion, d.subscribe, d.check
	st.Identify = d.identify
	if err := d.unsupported(); err != nil {
		st.Problem = err.Error()
	}
	return st
}
