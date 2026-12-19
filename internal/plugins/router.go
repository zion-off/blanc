package plugins

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

type Router struct {
	set       *Set
	log       *slog.Logger
	interrupt <-chan struct{}

	mu     sync.Mutex
	closed bool
	queues map[*plugin]*queue
	wg     sync.WaitGroup
}

type queue struct {
	pending []queued
	running bool
}

type queued struct {
	ctx      context.Context
	delivery delivery
}

type RouterOption func(*Router)

func WithInterrupt(done <-chan struct{}) RouterOption {
	return func(r *Router) { r.interrupt = done }
}

func NewRouter(set *Set, opts ...RouterOption) *Router {
	r := &Router{set: set, log: set.log, queues: map[*plugin]*queue{}}
	for _, opt := range opts {
		opt(r)
	}
	return r
}

func (r *Router) Publish(ctx context.Context, event domain.Event) {
	d := newDelivery(event)
	var targets []*plugin
	for _, p := range r.set.found() {
		if p.mayWant(d) {
			targets = append(targets, p)
		}
	}
	if len(targets) == 0 {
		return
	}
	detached := context.WithoutCancel(ctx)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		r.log.WarnContext(ctx, "plugin events skipped: event published after shutdown", "event", event.Name, "plugins", len(targets))
		return
	}
	for _, p := range targets {
		r.enqueue(p, queued{ctx: detached, delivery: d})
	}
}

func (p *plugin) mayWant(d delivery) bool {
	desc, known := p.known()
	if known && !desc.supported() {
		return false
	}
	_, _, ok := p.route(d, !known || desc.subscribes(d.name))
	return ok
}

func (r *Router) enqueue(p *plugin, q queued) {
	line, ok := r.queues[p]
	if !ok {
		line = &queue{}
		r.queues[p] = line
	}
	line.pending = append(line.pending, q)
	if !line.running {
		line.running = true
		r.wg.Add(1)
		go r.drain(p, line)
	}
}

func (r *Router) drain(p *plugin, line *queue) {
	defer r.wg.Done()
	for {
		r.mu.Lock()
		if len(line.pending) == 0 {
			line.running = false
			r.mu.Unlock()
			return
		}
		next := line.pending[0]
		line.pending[0] = queued{}
		line.pending = line.pending[1:]
		r.mu.Unlock()
		r.deliver(next.ctx, p, next.delivery)
	}
}

func (r *Router) deliver(ctx context.Context, p *plugin, d delivery) {
	if r.interrupted() {
		if p.mayWant(d) {
			r.skipped(ctx, p, d)
		}
		return
	}
	if !p.ready(ctx) {
		return
	}
	assigneeID, beforeID, ok := p.route(d, p.description(ctx).subscribes(d.name))
	if !ok {
		return
	}
	if r.interrupted() {
		r.skipped(ctx, p, d)
		return
	}
	input := d.payload
	input.AssigneeID, input.BeforeAssigneeID = assigneeID, beforeID
	p.call(ctx, exchange{
		verb:  "event",
		limit: p.spec.CallTimeout(),
		input: input,
		attrs: []any{"event", d.name, "waited", time.Since(d.queued)},
	})
}

func (r *Router) skipped(ctx context.Context, p *plugin, d delivery) {
	r.log.WarnContext(ctx, "plugin event skipped: interrupted before it started", "plugin", p.spec.Name, "event", d.name, "waited", time.Since(d.queued))
}

func (r *Router) interrupted() bool {
	select {
	case <-r.interrupt:
		return true
	default:
		return false
	}
}

func (r *Router) Close() error {
	r.mu.Lock()
	r.closed = true
	r.mu.Unlock()
	r.wg.Wait()
	return nil
}
