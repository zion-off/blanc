package tui

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

type gatedToggle struct {
	ItemService
	delay   time.Duration
	reached chan struct{}
	release chan struct{}
	once    sync.Once

	mu     sync.Mutex
	events []string
	ctxErr error
}

func newGatedToggle(inner ItemService) *gatedToggle {
	return &gatedToggle{ItemService: inner, reached: make(chan struct{}), release: make(chan struct{})}
}

func (g *gatedToggle) Toggle(ctx context.Context, id int64) (domain.Item, error) {
	g.once.Do(func() { close(g.reached) })
	if g.delay > 0 {
		time.Sleep(g.delay)
	} else {
		<-g.release
	}
	it, err := g.ItemService.Toggle(ctx, id)
	g.mu.Lock()
	g.ctxErr = ctx.Err()
	g.mu.Unlock()
	g.record("toggled")
	return it, err
}

func (g *gatedToggle) record(event string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.events = append(g.events, event)
}

func (g *gatedToggle) recorded() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string(nil), g.events...)
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type liveProgram struct {
	t    *testing.T
	be   *fakeBackend
	gate *gatedToggle
	in   *io.PipeWriter
	out  *syncBuffer
	done chan error
}

func startProgram(t *testing.T, delay time.Duration) *liveProgram {
	t.Helper()
	return startProgramWith(t, delay, func(*Services) {})
}

func startProgramWith(t *testing.T, delay time.Duration, wire func(*Services)) *liveProgram {
	t.Helper()
	be := threeLists()
	svc := be.services()
	wire(&svc)
	gate := newGatedToggle(svc.Items)
	gate.delay = delay
	svc.Items = gate
	pr, pw := io.Pipe()
	p := &liveProgram{t: t, be: be, gate: gate, in: pw, out: &syncBuffer{}, done: make(chan error, 1)}
	go func() {
		err := run(context.Background(), svc, discardLog(), nil,
			tea.WithInput(pr), tea.WithOutput(p.out), tea.WithWindowSize(120, 36), tea.WithoutSignals())
		gate.record("run returned")
		p.done <- err
	}()
	t.Cleanup(func() {
		select {
		case <-gate.release:
		default:
			close(gate.release)
		}
		pw.Close()
		select {
		case <-p.done:
		case <-time.After(15 * time.Second):
			t.Error("run never returned")
		}
	})
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(p.out.String(), "w1") {
		if time.Now().After(deadline) {
			t.Fatal("the program never drew the first list")
		}
		time.Sleep(10 * time.Millisecond)
	}
	return p
}

func (p *liveProgram) press(keys string) {
	p.t.Helper()
	if _, err := p.in.Write([]byte(keys)); err != nil {
		p.t.Fatal(err)
	}
}

func (p *liveProgram) status(title string) string {
	p.be.mu.Lock()
	defer p.be.mu.Unlock()
	return p.be.statusOf(title)
}

func (p *liveProgram) wait() error {
	p.t.Helper()
	select {
	case err := <-p.done:
		p.done <- err
		return err
	case <-time.After(15 * time.Second):
		p.t.Fatal("run did not return")
		return nil
	}
}

func TestRun_QuitWaitsForTheOperationInFlight(t *testing.T) {
	p := startProgram(t, 0)
	p.press("x")
	select {
	case <-p.gate.reached:
	case <-time.After(5 * time.Second):
		t.Fatal("the toggle never reached the service")
	}
	p.press("q")
	select {
	case err := <-p.done:
		p.done <- err
		t.Fatalf("run returned (%v) while the toggle was still writing", err)
	case <-time.After(200 * time.Millisecond):
	}
	close(p.gate.release)
	if err := p.wait(); err != nil {
		t.Fatalf("run returned %v", err)
	}
	p.gate.mu.Lock()
	ctxErr := p.gate.ctxErr
	p.gate.mu.Unlock()
	if ctxErr != nil {
		t.Errorf("the toggle ran with a dead context: %v", ctxErr)
	}
	if got := p.gate.recorded(); len(got) != 2 || got[0] != "toggled" || got[1] != "run returned" {
		t.Errorf("events = %v, want the toggle before run returned", got)
	}
	if got := p.status("w1"); got != domain.StatusDone {
		t.Errorf("w1 is %q, want done", got)
	}
}

type heldActions struct {
	app.ActionProvider
	reached chan struct{}
	stopped chan struct{}
}

func (h *heldActions) Actions(ctx context.Context, _ app.Subject) ([]app.Action, error) {
	close(h.reached)
	<-ctx.Done()
	close(h.stopped)
	return nil, ctx.Err()
}

func TestRun_QuitStopsAMenuStillLoading(t *testing.T) {
	held := &heldActions{reached: make(chan struct{}), stopped: make(chan struct{})}
	p := startProgramWith(t, 0, func(svc *Services) {
		held.ActionProvider = svc.Actions
		svc.Actions = held
	})
	p.press("p")
	select {
	case <-held.reached:
	case <-time.After(5 * time.Second):
		t.Fatal("the actions listing never reached the plugin")
	}
	p.press("q")
	if err := p.wait(); err != nil {
		t.Fatalf("run returned %v", err)
	}
	select {
	case <-held.stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("quitting left the actions listing running")
	}
}

func TestRun_QuitRightAfterAToggleStillWritesIt(t *testing.T) {
	p := startProgram(t, 50*time.Millisecond)
	p.press("xq")
	if err := p.wait(); err != nil {
		t.Fatalf("run returned %v", err)
	}
	if got := p.status("w1"); got != domain.StatusDone {
		t.Errorf("w1 is %q after quitting, want done", got)
	}
}

func TestInflight_PanicInAnOperationReachesItsCommand(t *testing.T) {
	var logs syncBuffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	var ops inflight
	cmd := ops.start(log, "explode", func() tea.Msg { panic("boom") })
	ops.wait(log)
	if !strings.Contains(logs.String(), "level=ERROR") || !strings.Contains(logs.String(), "boom") ||
		!strings.Contains(logs.String(), "op=explode") || !strings.Contains(logs.String(), "goroutine") {
		t.Errorf("panic not logged with its stack:\n%s", logs.String())
	}
	defer func() {
		if r := recover(); r != "boom" {
			t.Errorf("command recovered %v, want the operation's panic", r)
		}
	}()
	cmd()
	t.Error("the command returned instead of panicking")
}

type gatedArchive struct {
	ListService
	release chan struct{}
}

func (g gatedArchive) SetArchived(ctx context.Context, id int64, archived bool) (domain.List, error) {
	<-g.release
	return g.ListService.SetArchived(ctx, id, archived)
}

func TestOperations_WaitCoversArchiveAndUnarchive(t *testing.T) {
	for _, tc := range []struct {
		name     string
		start    func(o *operations, id int64) tea.Cmd
		archived bool
	}{
		{"archive", func(o *operations, id int64) tea.Cmd { return o.archiveList(id, "Work") }, true},
		{"unarchive", func(o *operations, id int64) tea.Cmd { return o.unarchiveList(id, "Work") }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			be := threeLists()
			id := be.lists[0].ID
			be.lists[0].SetArchived(!tc.archived, domain.UserAuthor, testTime)
			gate := gatedArchive{ListService: listAdapter{be}, release: make(chan struct{})}
			ops := &operations{ctx: context.Background(), lists: gate, checkLimit: checkLimit(0), log: discardLog(), inflight: &inflight{}, owner: unowned{}}
			tc.start(ops, id)
			waited := make(chan struct{})
			go func() {
				ops.wait()
				close(waited)
			}()
			select {
			case <-waited:
				t.Fatal("wait returned while the write was still running")
			case <-time.After(100 * time.Millisecond):
			}
			close(gate.release)
			select {
			case <-waited:
			case <-time.After(5 * time.Second):
				t.Fatal("wait never returned")
			}
			be.mu.Lock()
			defer be.mu.Unlock()
			if got := be.lists[0].Archived; got != tc.archived {
				t.Errorf("archived = %t, want %t", got, tc.archived)
			}
		})
	}
}
