package plugins

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

const (
	ProtocolVersion = 1
	describeTimeout = 2 * time.Second
)

type answer struct {
	ProtocolVersion *int     `json:"protocol_version,omitempty"`
	Version         string   `json:"version,omitempty"`
	Subscribe       []string `json:"subscribe,omitempty"`
	Check           []string `json:"check,omitempty"`
	Identify        bool     `json:"identify,omitempty"`
}

type description struct {
	protocolVersion int
	version         string
	subscribe       []string
	check           []string
	identify        bool
}

func (d description) supported() bool { return d.protocolVersion == ProtocolVersion }

func (d description) unsupported() error {
	if d.supported() {
		return nil
	}
	return fmt.Errorf("protocol version %d is not supported", d.protocolVersion)
}

func (d description) subscribes(event string) bool { return slices.Contains(d.subscribe, event) }

func (d description) checks(events []string) bool {
	return slices.ContainsFunc(events, func(event string) bool { return slices.Contains(d.check, event) })
}

func (p *plugin) ready(ctx context.Context) bool {
	return p.missing == nil && p.description(ctx).supported()
}

var errNotDescribed = errors.New("not yet described")

func (p *plugin) description(ctx context.Context) description {
	d := p.describing(ctx)
	<-d.done
	return d.result
}

func (p *plugin) descriptionBy(ctx context.Context, deadline time.Time) (description, error) {
	d := p.describing(ctx)
	if d.finished() {
		return d.result, nil
	}
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	select {
	case <-d.done:
		return d.result, nil
	case <-timer.C:
		return description{}, errNotDescribed
	case <-ctx.Done():
		return description{}, ctx.Err()
	}
}

type describing struct {
	key    cacheKey
	done   chan struct{}
	result description
}

func (d *describing) finished() bool {
	select {
	case <-d.done:
		return true
	default:
		return false
	}
}

func (p *plugin) describing(ctx context.Context) *describing {
	key := p.cacheKey()
	p.mu.Lock()
	defer p.mu.Unlock()
	if d := p.latest; d != nil && (!d.finished() || d.key == key) {
		return d
	}
	d := &describing{key: key, done: make(chan struct{})}
	p.latest = d
	if !p.calls.begin() {
		p.log.InfoContext(ctx, "plugin call skipped", "plugin", p.spec.Name, "verb", "describe", "outcome", outcomeClosed)
		close(d.done)
		return d
	}
	go func() {
		defer p.calls.end()
		d.result = p.describe(context.WithoutCancel(ctx), key)
		close(d.done)
	}()
	return d
}

func (p *plugin) known() (description, bool) {
	p.mu.Lock()
	d := p.latest
	p.mu.Unlock()
	if d == nil || !d.finished() || d.key != p.cacheKey() {
		return description{}, false
	}
	return d.result, true
}

func (p *plugin) describe(ctx context.Context, key cacheKey) description {
	if key.known() {
		if a, ok := p.cache.lookup(key); ok {
			d := p.accept(ctx, a)
			p.log.DebugContext(ctx, "plugin description cached", "plugin", p.spec.Name, "version", d.version)
			return d
		}
	}
	var a answer
	err := p.call(ctx, exchange{verb: "describe", limit: describeTimeout, decode: func(value []byte) ([]any, error) {
		parsed, err := parseAnswer(value)
		if err != nil {
			return nil, err
		}
		a = parsed
		attrs := []any{"protocol_version", protocolOf(a)}
		if version := firstLine(a.Version); version != "" {
			attrs = append(attrs, "version", version)
		}
		return attrs, nil
	}})
	if err != nil {
		return description{protocolVersion: ProtocolVersion}
	}
	if key.known() {
		p.cache.store(key, a)
	}
	return p.accept(ctx, a)
}

func (p *plugin) accept(ctx context.Context, a answer) description {
	d := description{
		protocolVersion: protocolOf(a),
		version:         firstLine(a.Version),
		subscribe:       p.knownEvents(ctx, "subscription", a.Subscribe),
		check:           p.knownEvents(ctx, "check", a.Check),
		identify:        a.Identify,
	}
	if !d.supported() {
		p.log.WarnContext(ctx, "plugin not run: protocol version not supported", "plugin", p.spec.Name, "version", d.version, "protocol_version", d.protocolVersion, "supported", ProtocolVersion)
	}
	return d
}

func (p *plugin) knownEvents(ctx context.Context, field string, names []string) []string {
	var known []string
	for _, name := range names {
		if slices.Contains(domain.EventNames(), name) {
			known = append(known, name)
			continue
		}
		p.log.DebugContext(ctx, "plugin "+field+" ignored: unknown event", "plugin", p.spec.Name, "event", name)
	}
	return known
}

func parseAnswer(out []byte) (answer, error) {
	var head struct {
		ProtocolVersion *int `json:"protocol_version"`
	}
	if err := decodeJSON(out, &head); err != nil {
		return answer{}, err
	}
	a := answer{ProtocolVersion: head.ProtocolVersion}
	if protocolOf(a) == ProtocolVersion {
		if err := decodeJSON(out, &a); err != nil {
			return answer{}, err
		}
	}
	return a, nil
}

func protocolOf(a answer) int {
	if a.ProtocolVersion == nil {
		return ProtocolVersion
	}
	return *a.ProtocolVersion
}

func (p *plugin) cacheKey() cacheKey {
	abs, err := filepath.Abs(p.path)
	if err != nil {
		return cacheKey{}
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return cacheKey{}
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return cacheKey{}
	}
	return cacheKey{path: resolved, size: info.Size(), modTime: info.ModTime().UnixNano()}
}

func decodeJSON(out []byte, v any) error {
	if len(bytes.TrimSpace(out)) == 0 {
		return nil
	}
	return json.Unmarshal(out, v)
}
