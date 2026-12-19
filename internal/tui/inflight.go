package tui

import (
	"fmt"
	"io"
	"log/slog"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/app"
)

type inflight struct {
	wg      sync.WaitGroup
	saves   atomic.Int64
	actions atomic.Int64
}

type settled struct {
	msg       tea.Msg
	panicked  bool
	recovered any
}

func (f *inflight) save(log *slog.Logger, op string, work func() tea.Msg) tea.Cmd {
	return f.start(log, op, &f.saves, work)
}

func (f *inflight) action(log *slog.Logger, op string, work func() tea.Msg) tea.Cmd {
	return f.start(log, op, &f.actions, work)
}

func (f *inflight) start(log *slog.Logger, op string, pending *atomic.Int64, work func() tea.Msg) tea.Cmd {
	result := make(chan settled, 1)
	f.wg.Add(1)
	pending.Add(1)
	go func() {
		defer f.wg.Done()
		defer pending.Add(-1)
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

func (f *inflight) wait(log *slog.Logger, stderr io.Writer) {
	started := time.Now()
	done := make(chan struct{})
	go func() {
		f.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return
	case <-time.After(app.LoadingGrace):
	}
	saves, actions := f.saves.Load(), f.actions.Load()
	log.Info("waiting for operations to finish", "saves", saves, "actions", actions)
	fmt.Fprint(stderr, waitMessage(saves, actions))
	<-done
	log.Info("operations finished", "took", time.Since(started))
}

func waitMessage(saves, actions int64) string {
	var parts []string
	if saves > 0 {
		parts = append(parts, plural(saves, "change")+" to save")
	}
	if actions > 0 {
		parts = append(parts, plural(actions, "action")+" to finish")
	}
	if len(parts) == 0 {
		return ""
	}
	return "blanc: waiting for " + strings.Join(parts, " and ") + "…\n"
}

func plural(n int64, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
