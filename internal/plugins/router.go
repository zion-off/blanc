package plugins

import (
	"context"
	"log/slog"
	"slices"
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

// queued is one change waiting for a plugin: the deliveries of all the
// events the change published, of which the plugin receives at most one.
type queued struct {
	ctx    context.Context
	change []delivery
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

// Publish hands the events of one change to the plugins that may want
// them. Each plugin is started at most once for the change.
func (r *Router) Publish(ctx context.Context, events ...domain.Event) {
	if len(events) == 0 {
		return
	}
	change := make([]delivery, len(events))
	for i, e := range events {
		change[i] = newDelivery(e)
	}
	var targets []*plugin
	for _, p := range r.set.found() {
		if slices.ContainsFunc(change, p.mayWant) {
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
		r.log.WarnContext(ctx, "plugin events skipped: event published after shutdown", "event", events[0].Name, "plugins", len(targets))
		return
	}
	for _, p := range targets {
		r.enqueue(p, queued{ctx: detached, change: change})
	}
}

func (p *plugin) mayWant(d delivery) bool {
	desc, known := p.known()
	if known && !desc.supported() {
		return false
	}
	return p.wants(d, !known || desc.subscribes(d.name))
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
		r.deliver(next.ctx, p, next.change)
	}
}

func (r *Router) deliver(ctx context.Context, p *plugin, change []delivery) {
	if r.interrupted() {
		if i := slices.IndexFunc(change, p.mayWant); i >= 0 {
			r.skipped(ctx, p, change[i])
		}
		return
	}
	if !p.ready(ctx) {
		return
	}
	d, ok := p.pick(change, p.description(ctx))
	if !ok {
		return
	}
	if r.interrupted() {
		r.skipped(ctx, p, d)
		return
	}
	p.call(ctx, exchange{
		verb:  "event",
		limit: p.spec.CallTimeout(),
		input: p.payload(d),
		attrs: []any{"event", d.name, "waited", time.Since(d.queued)},
	})
}

// pick chooses the one event of a change the plugin receives: the first
// one it subscribed to, or else the first one it gets because it owns the
// record.
func (p *plugin) pick(change []delivery, desc description) (delivery, bool) {
	for _, d := range change {
		if desc.subscribes(d.name) && p.wants(d, true) {
			return d, true
		}
	}
	for _, d := range change {
		if p.wants(d, false) {
			return d, true
		}
	}
	return delivery{}, false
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
