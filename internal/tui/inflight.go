package tui

import (
	"log/slog"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"
)

type inflight struct {
	wg      sync.WaitGroup
	pending atomic.Int64
}

type settled struct {
	msg       tea.Msg
	panicked  bool
	recovered any
}

func (f *inflight) start(log *slog.Logger, op string, work func() tea.Msg) tea.Cmd {
	result := make(chan settled, 1)
	f.wg.Add(1)
	f.pending.Add(1)
	go func() {
		defer f.wg.Done()
		defer f.pending.Add(-1)
		result <- settle(log, op, work)
	}()
	return func() tea.Msg {
		r := <-result
		if r.panicked {
			panic(r.recovered)
		}
		return r.msg
	}
}

func settle(log *slog.Logger, op string, work func() tea.Msg) (s settled) {
	defer func() {
		if r := recover(); r != nil {
			log.Error("operation panicked", "op", op, "panic", r, "stack", string(debug.Stack()))
			s = settled{panicked: true, recovered: r}
		}
	}()
	return settled{msg: work()}
}

func (f *inflight) wait(log *slog.Logger) {
	pending := f.pending.Load()
	if pending == 0 {
		f.wg.Wait()
		return
	}
	log.Info("waiting for operations to finish", "pending", pending)
	started := time.Now()
	f.wg.Wait()
	log.Info("operations finished", "took", time.Since(started))
}
