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
	"github.com/zion-off/blanc/internal/testsupport"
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

func (g *gatedToggle) Toggle(ctx context.Context, held domain.Item) (domain.ItemsWritten, error) {
	g.once.Do(func() { close(g.reached) })
	if g.delay > 0 {
		time.Sleep(g.delay)
	} else {
		<-g.release
	}
	it, err := g.ItemService.Toggle(ctx, held)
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
	errs *syncBuffer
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
	p := &liveProgram{t: t, be: be, gate: gate, in: pw, out: &syncBuffer{}, errs: &syncBuffer{}, done: make(chan error, 1)}
	go func() {
		err := run(context.Background(), svc, discardLog(), p.errs, nil,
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
	testsupport.Eventually(t, "the first list being drawn", func() bool { return strings.Contains(p.out.String(), "w1") })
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

// noRetention is a view's retention that has nothing to sweep.
type noRetention struct{}

func (noRetention) Keep(context.Context) {}

type fakeRetention struct {
	started chan struct{}
	stopped chan struct{}
}

func (r *fakeRetention) Keep(ctx context.Context) {
	close(r.started)
	<-ctx.Done()
	close(r.stopped)
}

func TestRun_KeepsTheRetentionRulesWhileOpenAndStopsThemBeforeReturning(t *testing.T) {
	retention := &fakeRetention{started: make(chan struct{}), stopped: make(chan struct{})}
	p := startProgramWith(t, 0, func(svc *Services) { svc.Retention = retention })
	select {
	case <-retention.started:
	case <-time.After(5 * time.Second):
		t.Fatal("the view never started the retention rules")
	}
	p.press("q")
	if err := p.wait(); err != nil {
		t.Fatalf("run returned %v", err)
	}
	select {
	case <-retention.stopped:
	default:
		t.Fatal("run returned while the retention rules were still running")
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

func startHeldChange(t *testing.T) (*liveProgram, func()) {
	p := startProgram(t, 0)
	p.press("x")
	testsupport.Eventually(t, "the toggle reaching the service", func() bool {
		select {
		case <-p.gate.reached:
			return true
		default:
			return false
		}
	})
	return p, func() { close(p.gate.release) }
}

func startHeldAction(t *testing.T) (*liveProgram, func()) {
	actions := &fakeActions{offered: []app.Action{openAction}, gate: make(chan struct{})}
	release := sync.OnceFunc(func() { close(actions.gate) })
	t.Cleanup(release)
	p := startProgramWith(t, 0, func(svc *Services) { svc.Actions = actions })
	p.press("p")
	testsupport.Eventually(t, "the actions menu", func() bool { return strings.Contains(p.out.String(), openAction.Label) })
	p.press("\r")
	testsupport.Eventually(t, "the action starting", func() bool { return len(actions.ran()) == 1 })
	return p, release
}

func TestRun_QuitSaysWhatItWaitsFor(t *testing.T) {
	for _, c := range []struct {
		name  string
		start func(t *testing.T) (*liveProgram, func())
		want  string
	}{
		{"a change", startHeldChange, "blanc: waiting for 1 change to save…\n"},
		{"an action", startHeldAction, "blanc: waiting for 1 action to finish…\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			p, release := c.start(t)
			p.press("q")
			testsupport.Eventually(t, "the message on standard error", func() bool { return p.errs.String() != "" })
			if got := p.errs.String(); got != c.want {
				t.Errorf("standard error = %q, want %q", got, c.want)
			}
			release()
			if err := p.wait(); err != nil {
				t.Fatalf("run returned %v", err)
			}
		})
	}
}

func TestInflight_SaysWhatItWaitsForOnceTheWaitPassesTheGrace(t *testing.T) {
	for _, c := range []struct {
		name           string
		saves, actions int
		want           string
	}{
		{"one change", 1, 0, "blanc: waiting for 1 change to save…\n"},
		{"two changes", 2, 0, "blanc: waiting for 2 changes to save…\n"},
		{"one action", 0, 1, "blanc: waiting for 1 action to finish…\n"},
		{"changes and actions", 1, 2, "blanc: waiting for 1 change to save and 2 actions to finish…\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var ops inflight
			release := make(chan struct{})
			held := func() tea.Msg { <-release; return nil }
			for range c.saves {
				ops.save(discardLog(), "toggle item", held)
			}
			for range c.actions {
				ops.action(discardLog(), "run action", held)
			}
			var errs syncBuffer
			done := make(chan struct{})
			go func() {
				ops.wait(discardLog(), &errs)
				close(done)
			}()
			testsupport.Eventually(t, "the message on standard error", func() bool { return errs.String() != "" })
			if got := errs.String(); got != c.want {
				t.Errorf("standard error = %q, want %q", got, c.want)
			}
			close(release)
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("the wait outlived its work")
			}
		})
	}
}

func TestInflight_AWaitShorterThanTheGraceSaysNothing(t *testing.T) {
	var ops inflight
	release := make(chan struct{})
	ops.save(discardLog(), "toggle item", func() tea.Msg { <-release; return nil })
	var errs syncBuffer
	close(release)
	ops.wait(discardLog(), &errs)
	if got := errs.String(); got != "" {
		t.Errorf("standard error = %q, want nothing", got)
	}
}

func TestInflight_SaysNothingWhenTheWorkEndsAsTheGracePasses(t *testing.T) {
	if got := waitMessage(0, 0); got != "" {
		t.Errorf("message = %q, want nothing", got)
	}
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
	cmd := ops.save(log, "explode", func() tea.Msg { panic("boom") })
	ops.wait(log, io.Discard)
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

func (g gatedArchive) SetArchived(ctx context.Context, held domain.List, archived bool) (domain.List, error) {
	<-g.release
	return g.ListService.SetArchived(ctx, held, archived)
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
			ops := &operations{ctx: context.Background(), lists: gate, held: workspaceItems{heldWorkspace(be)}, checkLimit: checkLimit(0), log: discardLog(), inflight: &inflight{}, owner: unmarked{}}
			tc.start(ops, id)
			waited := make(chan struct{})
			go func() {
				ops.wait(io.Discard)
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
