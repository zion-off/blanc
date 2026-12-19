package app

import "context"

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
