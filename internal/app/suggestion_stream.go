package app

import (
	"context"
	"log/slog"
	"slices"
	"time"
)

type SuggestionUpdate struct {
	All     []Suggestion
	Loading bool
	Err     error
}

func (u SuggestionUpdate) same(v SuggestionUpdate) bool {
	return u.Loading == v.Loading && u.Err == v.Err && slices.Equal(u.All, v.All)
}

type knownAnswer struct {
	names []string
	err   error
}

type streamStats struct {
	started time.Time
	updates int
	first   time.Duration
}

func (s *streamStats) sent() {
	if s.updates == 0 {
		s.first = time.Since(s.started)
	}
	s.updates++
}

func (s *streamStats) attrs() []any {
	return []any{"updates", s.updates, "first_update", s.first, "took", time.Since(s.started)}
}

type suggestionStream struct {
	offers   <-chan Offer
	known    <-chan knownAnswer
	out      chan<- SuggestionUpdate
	log      *slog.Logger
	stats    streamStats
	received []Offer
	names    []string
	err      error
	last     SuggestionUpdate
}

func (st *suggestionStream) run(ctx context.Context) {
	defer close(st.out)
	for st.pending() && ctx.Err() == nil {
		select {
		case <-ctx.Done():
		case o, ok := <-st.offers:
			st.takeOffer(o, ok)
		case a := <-st.known:
			st.takeKnown(a)
		}
		st.publish(ctx)
	}
	if ctx.Err() != nil || !st.publish(ctx) {
		st.drain()
		st.log.DebugContext(ctx, "assignee suggestions cancelled", st.stats.attrs()...)
		return
	}
	st.finished(ctx)
}

func (st *suggestionStream) drain() {
	if st.offers != nil {
		for range st.offers {
		}
	}
	if st.known != nil {
		<-st.known
	}
}

func (st *suggestionStream) pending() bool { return st.offers != nil || st.known != nil }

func (st *suggestionStream) takeOffer(o Offer, ok bool) {
	if !ok {
		st.offers = nil
		return
	}
	st.received = append(st.received, o)
}

func (st *suggestionStream) takeKnown(a knownAnswer) {
	st.known = nil
	st.names, st.err = a.names, a.err
}

func (st *suggestionStream) update() SuggestionUpdate {
	u := SuggestionUpdate{All: mergeSuggestions(inSourceOrder(st.received), st.names), Loading: st.pending()}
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
	attrs := []any{"known", len(st.names), "offered", offered, "merged", len(st.last.All)}
	st.log.DebugContext(ctx, "assignee suggestions streamed", append(attrs, st.stats.attrs()...)...)
}
