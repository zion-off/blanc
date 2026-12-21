package tui

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/bootstrap"
	"github.com/zion-off/blanc/internal/config"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/xdg"
)

type loop struct {
	t    *testing.T
	m    *model
	msgs chan tea.Msg
}

func newLoop(t *testing.T, m *model) *loop {
	return &loop{t: t, m: m, msgs: make(chan tea.Msg, 64)}
}

func (l *loop) dispatch(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	go func() {
		msg := cmd()
		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, c := range batch {
				l.dispatch(c)
			}
			return
		}
		if msg != nil {
			l.msgs <- msg
		}
	}()
}

func (l *loop) send(msg tea.Msg) {
	_, cmd := l.m.Update(msg)
	l.dispatch(cmd)
}

func (l *loop) pumpUntil(cond func() bool) {
	l.t.Helper()
	deadline := time.After(10 * time.Second)
	for !cond() {
		select {
		case msg := <-l.msgs:
			l.send(msg)
		case <-deadline:
			l.t.Fatalf("condition not reached; screen:\n%s", ansiStrip(l.m.frame))
		}
	}
}

func (l *loop) settle(d time.Duration) {
	end := time.After(d)
	for {
		select {
		case msg := <-l.msgs:
			l.send(msg)
		case <-end:
			return
		}
	}
}

func openSession(t *testing.T, ctx context.Context, path string) *bootstrap.Session {
	t.Helper()
	opener := bootstrap.Opener{Registry: bootstrap.DefaultRegistry(xdg.System()), Clock: app.SystemClock{}}
	s, err := opener.Open(ctx, config.Config{Backend: "sqlite", Store: map[string]string{"path": path}}, discardLog())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func startTerminal(t *testing.T, ctx context.Context, s *bootstrap.Session, view ViewSpec) *loop {
	t.Helper()
	m := newModel(appDeps{ctx: ctx, menus: ctx, services: servicesFrom(s.Services), log: discardLog(),
		keys: newKeymap(nil, discardLog()), theme: themeDark, view: view, now: time.Now})
	t.Cleanup(m.live.close)
	lp := newLoop(t, m)
	lp.send(tea.WindowSizeMsg{Width: 120, Height: 36})
	lp.dispatch(m.Init())
	return lp
}

func TestLive_TwoTerminalsOnDifferentViewsStayInSyncWithARealStore(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	path := filepath.Join(t.TempDir(), "blanc.db")
	cli := openSession(t, ctx, path)

	work, err := cli.Services.Lists.Create(ctx, "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	home, err := cli.Services.Lists.Create(ctx, "Home", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cli.Services.Items.Add(ctx, work.ID, domain.PlaceBottom(), []domain.ItemDraft{{Title: "first"}}); err != nil {
		t.Fatal(err)
	}

	all := startTerminal(t, ctx, openSession(t, ctx, path), ViewSpec{})
	only := startTerminal(t, ctx, openSession(t, ctx, path), ViewSpec{Name: "work", Lists: []string{"Work"}})
	all.pumpUntil(func() bool { return containsText(all.m, "first") })
	only.pumpUntil(func() bool { return containsText(only.m, "first") })

	written, err := cli.Services.Items.Add(ctx, work.ID, domain.PlaceBottom(), []domain.ItemDraft{{Title: "added by the CLI"}})
	if err != nil {
		t.Fatal(err)
	}
	added := written.Items[0]
	all.pumpUntil(func() bool { return containsText(all.m, "added by the CLI") })
	only.pumpUntil(func() bool { return containsText(only.m, "added by the CLI") })

	if _, err := cli.Services.Items.Toggle(ctx, added); err != nil {
		t.Fatal(err)
	}
	all.pumpUntil(func() bool { return containsText(all.m, "Work 1/2") })
	only.pumpUntil(func() bool { return containsText(only.m, "Work 1/2") })

	if _, err := cli.Services.Items.Add(ctx, home.ID, domain.PlaceBottom(), []domain.ItemDraft{{Title: "buy milk"}}); err != nil {
		t.Fatal(err)
	}
	all.pumpUntil(func() bool { return containsText(all.m, "buy milk") })
	only.settle(300 * time.Millisecond)
	if containsText(only.m, "buy milk") {
		t.Fatalf("a hidden list leaked into the explicit view:\n%s", ansiStrip(only.m.frame))
	}

	if _, err := cli.Services.Lists.Create(ctx, "Created elsewhere", ""); err != nil {
		t.Fatal(err)
	}
	all.pumpUntil(func() bool { return all.m.ws.isShown(3) })
	only.pumpUntil(func() bool { return containsText(only.m, "Created elsewhere") })
	if only.m.ws.isShown(3) {
		t.Fatal("an explicit view must keep new lists hidden")
	}

	if err := cli.Services.Lists.Delete(ctx, work); err != nil {
		t.Fatal(err)
	}
	all.pumpUntil(func() bool { return !containsText(all.m, "1 Work") })
	only.pumpUntil(func() bool { return !only.m.ws.isShown(work.ID) })
}

func TestLive_CreatingAListInTheTUIIsSeenByTheOtherTerminal(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	path := filepath.Join(t.TempDir(), "blanc.db")
	seed := openSession(t, ctx, path)
	if _, err := seed.Services.Lists.Create(ctx, "Work", ""); err != nil {
		t.Fatal(err)
	}
	a := startTerminal(t, ctx, openSession(t, ctx, path), ViewSpec{})
	b := startTerminal(t, ctx, openSession(t, ctx, path), ViewSpec{})
	a.pumpUntil(func() bool { return containsText(a.m, "1 Work") })
	b.pumpUntil(func() bool { return containsText(b.m, "1 Work") })

	a.send(keyMsg("n"))
	for _, r := range "Garden" {
		a.send(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	a.send(keyMsg("enter"))
	a.pumpUntil(func() bool { return containsText(a.m, "2 Garden") && a.m.ws.focus == 2 })
	b.pumpUntil(func() bool { return containsText(b.m, "2 Garden") })
	if b.m.ws.focus == 2 {
		t.Fatal("focus is per terminal; the other terminal must keep its own")
	}
}

func TestLive_ReloadingAfterAFailedStartLoadsTheBoard(t *testing.T) {
	be := threeLists()
	be.failWith = errors.New("store unavailable")
	h := newHarness(t, be, nil)
	if h.contains("w1") {
		t.Fatal("the board showed although its first load failed")
	}
	be.failWith = nil
	h.keys("ctrl+r")
	h.requireText("w1")
	if got := h.sub.lastScope(); !got.AllLists {
		t.Fatalf("scope = %+v, want every list for a view that follows the store", got)
	}
}
