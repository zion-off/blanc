package app

import (
	"context"
	"log/slog"
	"slices"
	"time"
)

const (
	LoadingGrace = 150 * time.Millisecond
	storeSource  = "(store)"
)

type SuggestionUpdate struct {
	All      []Suggestion
	Loading  bool
	Progress Report
	Err      error
}

func (u SuggestionUpdate) same(v SuggestionUpdate) bool {
	return u.Loading == v.Loading && u.Progress == v.Progress && u.Err == v.Err && slices.Equal(u.All, v.All)
}

type knownAnswer struct {
	names  []string
	active activity
	err    error
}

type streamStats struct {
	started        time.Time
	updates        int
	first          time.Duration
	pendingAtGrace []string
}

func (s *streamStats) sent() {
	if s.updates == 0 {
		s.first = time.Since(s.started)
	}
	s.updates++
}

func (s *streamStats) answered(source string, afterGrace bool) {
	if afterGrace {
		s.pendingAtGrace = append(s.pendingAtGrace, source)
	}
}

func (s *streamStats) attrs() []any {
	return []any{"updates", s.updates, "first_update", s.first, "took", time.Since(s.started), "pending_at_grace", s.pendingAtGrace}
}

type suggestionStream struct {
	offers   <-chan Offer
	progress *Progress
	known    <-chan knownAnswer
	out      chan<- SuggestionUpdate
	log      *slog.Logger
	stats    streamStats
	released bool
	received []Offer
	names    []string
	active   activity
	err      error
	last     SuggestionUpdate
}

func (st *suggestionStream) run(ctx context.Context) {
	defer close(st.out)
	grace := time.NewTimer(LoadingGrace)
	defer grace.Stop()
	for st.pending() && ctx.Err() == nil {
		select {
		case <-ctx.Done():
		case <-grace.C:
			st.released = true
		case o, ok := <-st.offers:
			st.takeOffer(o, ok)
		case <-st.progress.Fresh():
		case a := <-st.known:
			st.takeKnown(a)
		}
		if st.released {
			st.publish(ctx)
		}
	}
	if ctx.Err() != nil || !st.publish(ctx) {
		pending := st.drain()
		st.log.DebugContext(ctx, "assignee suggestions cancelled", append(st.stats.attrs(), "pending_at_cancel", pending)...)
		return
	}
	st.finished(ctx)
}

func (st *suggestionStream) drain() []string {
	var pending []string
	if st.offers != nil {
		for o := range st.offers {
			st.stats.answered(o.Source, st.released)
			pending = append(pending, o.Source)
		}
	}
	if st.known != nil {
		<-st.known
		st.stats.answered(storeSource, st.released)
		pending = append(pending, storeSource)
	}
	return pending
}

func (st *suggestionStream) pending() bool { return st.offers != nil || st.known != nil }

func (st *suggestionStream) takeOffer(o Offer, ok bool) {
	if !ok {
		st.offers = nil
		return
	}
	st.received = append(st.received, o)
	st.progress.Forget(o.Source)
	st.stats.answered(o.Source, st.released)
}

func (st *suggestionStream) takeKnown(a knownAnswer) {
	st.known = nil
	st.names, st.active, st.err = a.names, a.active, a.err
	st.stats.answered(storeSource, st.released)
}

func (st *suggestionStream) update() SuggestionUpdate {
	u := SuggestionUpdate{All: mergeSuggestions(inSourceOrder(st.received), st.names, st.active), Loading: st.pending(), Progress: st.progress.Newest()}
	if !u.Loading {
		u.Err = st.err
	}
	return u
}

func (st *suggestionStream) publish(ctx context.Context) bool {
	u := st.update()
	if st.stats.updates > 0 && u.same(st.last) {
		return true
	}
	select {
	case st.out <- u:
	case <-ctx.Done():
		return false
	}
	st.stats.sent()
	st.last = u
	return true
}

func (st *suggestionStream) finished(ctx context.Context) {
	offered := 0
	for _, o := range st.received {
		offered += len(o.Suggestions)
	}
	attrs := []any{"known", len(st.names), "active_authors", len(st.active), "offered", offered, "merged", len(st.last.All)}
	st.log.DebugContext(ctx, "assignee suggestions streamed", append(attrs, st.stats.attrs()...)...)
}
