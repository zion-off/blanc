package app

import (
	"context"
	"sync"
)

type Report struct {
	Source string
	Text   string
}

func (r Report) String() string { return r.Source + ": " + r.Text }

type progressKey struct{}

func WithProgress(ctx context.Context, to func(Report)) context.Context {
	return context.WithValue(ctx, progressKey{}, to)
}

func ReportProgress(ctx context.Context, r Report) {
	if to, ok := ctx.Value(progressKey{}).(func(Report)); ok {
		to(r)
	}
}

type Progress struct {
	mu     sync.Mutex
	seq    int
	newest map[string]stampedReport
	fresh  chan struct{}
}

type stampedReport struct {
	report Report
	seq    int
}

func NewProgress() *Progress {
	return &Progress{newest: map[string]stampedReport{}, fresh: make(chan struct{}, 1)}
}

func (p *Progress) Report(r Report) {
	p.mu.Lock()
	p.seq++
	p.newest[r.Source] = stampedReport{report: r, seq: p.seq}
	p.mu.Unlock()
	select {
	case p.fresh <- struct{}{}:
	default:
	}
}

func (p *Progress) Forget(source string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.newest, source)
}

func (p *Progress) Newest() Report {
	p.mu.Lock()
	defer p.mu.Unlock()
	var newest stampedReport
	for _, s := range p.newest {
		if s.seq > newest.seq {
			newest = s
		}
	}
	return newest.report
}

func (p *Progress) Fresh() <-chan struct{} { return p.fresh }
