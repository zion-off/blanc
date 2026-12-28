package tui

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/rank"
	"github.com/zion-off/blanc/internal/store/sqlite"
	"github.com/zion-off/blanc/internal/testsupport"
)

var testTime = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func discardLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

type fakeBackend struct {
	mu       sync.Mutex
	nextList int64
	nextItem int64
	ticks    int
	lists    []domain.List
	items    []domain.Item
	statuses []domain.Status
	failWith error
	calls    []string
	changes  []domain.Change
	feed     *protocolFeed

	assignees  fakeAssignees
	actions    fakeActions
	checkLimit time.Duration
}

func checkLimit(d time.Duration) func() time.Duration { return func() time.Duration { return d } }

func newFakeBackend() *fakeBackend {
	return &fakeBackend{statuses: domain.BuiltinStatuses()}
}

func (f *fakeBackend) record(call string) error {
	f.calls = append(f.calls, call)
	return f.failWith
}

// now stamps a write later than every earlier one, as a store does.
func (f *fakeBackend) now() time.Time {
	f.ticks++
	return testTime.Add(time.Duration(f.ticks) * time.Microsecond)
}

// report records the change a store would send for a write, and sends it
// to a subscription made through protocolFeed.
func (f *fakeBackend) report(c domain.Change) {
	f.changes = append(f.changes, c)
	if f.feed != nil {
		f.feed.publish(c)
	}
}

func (f *fakeBackend) reportItem(op domain.Op, it domain.Item, from int64) {
	c := domain.Change{Entity: domain.EntityItem, Op: op, ListID: it.ListID, Ref: fmt.Sprint(it.ID)}
	if op != domain.OpDeleted {
		c.Item = &it
	}
	if from != it.ListID {
		c.PreviousListID = from
	}
	f.report(c)
}

func (f *fakeBackend) reportList(op domain.Op, l domain.List) {
	c := domain.Change{Entity: domain.EntityList, Op: op, ListID: l.ID, Ref: fmt.Sprint(l.ID)}
	if op != domain.OpDeleted {
		c.List = &l
	}
	f.report(c)
}

// takeChanges returns the changes reported since the last call.
func (f *fakeBackend) takeChanges() []domain.Change {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.changes
	f.changes = nil
	return out
}

func (f *fakeBackend) seedList(name string, titles ...string) domain.List {
	f.nextList++
	l := domain.List{ID: f.nextList, Name: name, CreatedAt: testTime, UpdatedAt: testTime, ActivityAt: testTime}
	f.lists = append(f.lists, l)
	for _, title := range titles {
		f.appendItem(l.ID, title)
	}
	return l
}

func (f *fakeBackend) appendItem(listID int64, title string) {
	last := ""
	if rows := f.sorted(listID); len(rows) > 0 {
		last = rows[len(rows)-1].Rank
	}
	r, err := rank.Between(last, "")
	if err != nil {
		panic(err)
	}
	f.nextItem++
	f.items = append(f.items, domain.Item{ID: f.nextItem, ListID: listID, Title: title, Status: domain.StatusTodo, CreatedAt: testTime, UpdatedAt: testTime, Rank: r})
}

func (f *fakeBackend) titles(listID int64) []string {
	var out []string
	for _, it := range f.sorted(listID) {
		out = append(out, it.Title)
	}
	return out
}

func (f *fakeBackend) sorted(listID int64) []domain.Item {
	var out []domain.Item
	for _, it := range f.items {
		if it.ListID == listID {
			out = append(out, it)
		}
	}
	slices.SortFunc(out, domain.CompareItems)
	return out
}

func (f *fakeBackend) statusOf(title string) string {
	for _, it := range f.items {
		if it.Title == title {
			return it.Status
		}
	}
	return ""
}

func (f *fakeBackend) category(key string) domain.Category {
	for _, s := range f.statuses {
		if s.Key == key {
			return s.Category
		}
	}
	return domain.CategoryOpen
}

func (f *fakeBackend) Summaries(context.Context) ([]domain.ListSummary, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.record("summaries"); err != nil {
		return nil, err
	}
	out := make([]domain.ListSummary, 0, len(f.lists))
	for _, l := range f.lists {
		out = append(out, domain.ListSummary{List: l}.CountByCategory(f.sorted(l.ID), f.category))
	}
	return out, nil
}

func (f *fakeBackend) Create(_ context.Context, name, assignee string) (domain.List, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.record("create-list " + name); err != nil {
		return domain.List{}, err
	}
	f.seedList(name)
	l := &f.lists[len(f.lists)-1]
	l.Assignee, l.UpdatedAt = assignee, f.now()
	f.reportList(domain.OpCreated, *l)
	return *l, nil
}

type listAdapter struct{ *fakeBackend }

func (a listAdapter) listAt(id int64) (int, error) {
	for i, l := range a.lists {
		if l.ID == id {
			return i, nil
		}
	}
	return -1, domain.NotFound("list", fmt.Sprint(id))
}

func (a listAdapter) Update(_ context.Context, held domain.List, patch domain.ListPatch) (domain.List, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.record(fmt.Sprintf("update-list %d", held.ID)); err != nil {
		return domain.List{}, err
	}
	i, err := a.listAt(held.ID)
	if err != nil {
		return domain.List{}, err
	}
	if err := a.lists[i].Apply(patch, domain.UserAuthor, a.now()); err != nil {
		return domain.List{}, err
	}
	a.reportList(domain.OpUpdated, a.lists[i])
	return a.lists[i], nil
}

func (a listAdapter) SetArchived(_ context.Context, held domain.List, archived bool) (domain.List, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.record(fmt.Sprintf("archive-list %d %t", held.ID, archived)); err != nil {
		return domain.List{}, err
	}
	i, err := a.listAt(held.ID)
	if err != nil {
		return domain.List{}, err
	}
	a.lists[i].SetArchived(archived, domain.UserAuthor, a.now())
	a.reportList(domain.OpUpdated, a.lists[i])
	return a.lists[i], nil
}

func (a listAdapter) Delete(_ context.Context, held domain.List) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.record(fmt.Sprintf("delete-list %d", held.ID)); err != nil {
		return err
	}
	i, err := a.listAt(held.ID)
	if err != nil {
		return err
	}
	a.lists = slices.Delete(a.lists, i, i+1)
	a.items = slices.DeleteFunc(a.items, func(it domain.Item) bool { return it.ListID == held.ID })
	a.reportList(domain.OpDeleted, held)
	return nil
}

type itemAdapter struct{ *fakeBackend }

func listCall(scope domain.ListScope) string {
	if scope.AllLists {
		return "items all"
	}
	ids := make([]string, len(scope.ListIDs))
	for i, id := range scope.ListIDs {
		ids[i] = fmt.Sprint(id)
	}
	return "items " + strings.Join(ids, ",")
}

func (a itemAdapter) ByLists(_ context.Context, scope domain.ListScope, filter domain.ItemFilter) ([]domain.ListItems, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.record(listCall(scope)); err != nil {
		return nil, err
	}
	ids := scope.ListIDs
	if scope.AllLists {
		ids = nil
		for _, l := range a.lists {
			if !l.Archived || scope.IncludeArchived {
				ids = append(ids, l.ID)
			}
		}
	}
	out := make([]domain.ListItems, 0, len(ids))
	for _, id := range ids {
		entry := domain.ListItems{ListID: id}
		for _, it := range a.sorted(id) {
			if filter.Matches(it) {
				entry.Items = append(entry.Items, it)
			}
		}
		out = append(out, entry)
	}
	return out, nil
}

func (a itemAdapter) find(id int64) (int, error) {
	for i, it := range a.items {
		if it.ID == id {
			return i, nil
		}
	}
	return -1, domain.NotFound("item", fmt.Sprint(id))
}

// rank gives an item the rank of its place in its list, as a store does:
// with the shared placement algorithm, spreading a tie it lands in. It
// returns the siblings it respaced, stamped later than their stored record.
func (a itemAdapter) rank(i int, at domain.Placement) []domain.Item {
	it := a.items[i]
	siblings := slices.DeleteFunc(a.sorted(it.ListID), func(s domain.Item) bool { return s.ID == it.ID })
	plan, err := rank.Place(domain.RankedItems(siblings), at.Rank(), 1)
	if err != nil {
		panic(err)
	}
	a.items[i].Rank = plan.Ranks[0]
	var respaced []domain.Item
	for _, rw := range plan.Rewrites {
		j, _ := a.find(rw.ID)
		a.items[j].Rank, a.items[j].UpdatedAt = rw.Rank, a.now()
		a.reportItem(domain.OpUpdated, a.items[j], a.items[j].ListID)
		respaced = append(respaced, a.items[j])
	}
	return respaced
}

func (a itemAdapter) Add(_ context.Context, listID int64, at domain.Placement, drafts []domain.ItemDraft) (domain.ItemsWritten, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.record("add-item " + drafts[0].Title); err != nil {
		return domain.ItemsWritten{}, err
	}
	var written domain.ItemsWritten
	for _, draft := range drafts {
		item, err := domain.NewItem(listID, draft, domain.UserAuthor, a.now())
		if err != nil {
			return domain.ItemsWritten{}, err
		}
		a.nextItem++
		item.ID = a.nextItem
		a.items = append(a.items, item)
		written.Respaced = append(written.Respaced, a.rank(len(a.items)-1, at)...)
		at = domain.PlaceAfter(item.ID)
		stored := a.items[len(a.items)-1]
		a.reportItem(domain.OpCreated, stored, listID)
		written.Items = append(written.Items, stored)
	}
	return written, nil
}

// write changes the stored record of a held item, as a store does: only
// when the held record is the stored one, so a write from a stale copy
// fails with a conflict.
func (a itemAdapter) write(held domain.Item, change func(i int) (respaced []domain.Item, err error)) (domain.ItemsWritten, error) {
	i, err := a.find(held.ID)
	if err != nil {
		return domain.ItemsWritten{}, err
	}
	if !held.UpdatedAt.Equal(a.items[i].UpdatedAt) {
		return domain.ItemsWritten{}, domain.Conflict("item", fmt.Sprint(held.ID))
	}
	from := a.items[i].ListID
	respaced, err := change(i)
	if err != nil {
		return domain.ItemsWritten{}, err
	}
	a.items[i].UpdatedAt = a.now()
	a.reportItem(domain.OpUpdated, a.items[i], from)
	return domain.ItemsWritten{Items: []domain.Item{a.items[i]}, Respaced: respaced}, nil
}

func (a itemAdapter) Update(_ context.Context, held []domain.Item, patch domain.ItemPatch) (domain.ItemsWritten, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.record(fmt.Sprintf("update-item %d", held[0].ID)); err != nil {
		return domain.ItemsWritten{}, err
	}
	return a.write(held[0], func(i int) ([]domain.Item, error) { return nil, a.items[i].Apply(patch, domain.UserAuthor, testTime) })
}

func (a itemAdapter) Toggle(_ context.Context, held domain.Item) (domain.ItemsWritten, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.record(fmt.Sprintf("toggle %d", held.ID)); err != nil {
		return domain.ItemsWritten{}, err
	}
	return a.write(held, func(i int) ([]domain.Item, error) {
		if a.category(a.items[i].Status) == domain.CategoryClosed {
			a.items[i].Status = domain.StatusTodo
		} else {
			a.items[i].Status = domain.StatusDone
		}
		return nil, nil
	})
}

func (a itemAdapter) Move(_ context.Context, held domain.Item, at domain.Placement) (domain.ItemsWritten, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.record(fmt.Sprintf("move %d kind=%d anchor=%d", held.ID, at.Kind, at.AnchorID)); err != nil {
		return domain.ItemsWritten{}, err
	}
	return a.write(held, func(i int) ([]domain.Item, error) { return a.rank(i, at), nil })
}

func (a itemAdapter) MoveToList(_ context.Context, held domain.Item, listID int64, at domain.Placement) (domain.ItemsWritten, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.record(fmt.Sprintf("move-to-list %d -> %d", held.ID, listID)); err != nil {
		return domain.ItemsWritten{}, err
	}
	return a.write(held, func(i int) ([]domain.Item, error) {
		a.items[i].ListID = listID
		return a.rank(i, at), nil
	})
}

func (a itemAdapter) Delete(_ context.Context, held []domain.Item) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.record(fmt.Sprintf("delete-item %d", held[0].ID)); err != nil {
		return err
	}
	i, err := a.find(held[0].ID)
	if err != nil {
		return err
	}
	gone := a.items[i]
	a.items = slices.Delete(a.items, i, i+1)
	a.reportItem(domain.OpDeleted, gone, gone.ListID)
	return nil
}

type statusAdapter struct{ *fakeBackend }

func (a statusAdapter) All(context.Context) ([]domain.Status, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.record("statuses"); err != nil {
		return nil, err
	}
	return append([]domain.Status(nil), a.statuses...), nil
}

func (a statusAdapter) Refresh(ctx context.Context) ([]domain.Status, error) { return a.All(ctx) }

func (a statusAdapter) Apply(domain.Change) {}

// Cached answers like a catalog that has applied every change: with the
// statuses the backend holds, without a request.
func (a statusAdapter) Cached() ([]domain.Status, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.statuses), true
}

func (a statusAdapter) Add(_ context.Context, key, name string, category domain.Category) (domain.Status, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.record("add-status " + key); err != nil {
		return domain.Status{}, err
	}
	s, err := domain.NewStatus(key, name, category)
	if err != nil {
		return domain.Status{}, err
	}
	s.Position = len(a.statuses)
	a.statuses = append(a.statuses, s)
	a.report(domain.Change{Entity: domain.EntityStatus, Op: domain.OpCreated, Ref: key, Status: &s})
	return s, nil
}

func (f *fakeBackend) services() Services {
	return Services{Lists: listAdapter{f}, Items: itemAdapter{f}, Statuses: statusAdapter{f}, Assignees: &f.assignees, Actions: &f.actions, CheckLimit: checkLimit(f.checkLimit), Retention: noRetention{}}
}

type fakeFeed struct{ sub *fakeSub }

func (f fakeFeed) Subscribe(context.Context) (app.Subscription, error) { return f.sub, nil }

type fakeSub struct {
	ch     chan domain.Change
	mu     sync.Mutex
	scopes []domain.ChangeScope
	closed bool
}

func newFakeSub() *fakeSub { return &fakeSub{ch: make(chan domain.Change, 16)} }

func (s *fakeSub) Changes() <-chan domain.Change { return s.ch }

func (s *fakeSub) Watch(scope domain.ChangeScope) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scopes = append(s.scopes, scope)
}

func (s *fakeSub) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed {
		s.closed = true
		close(s.ch)
	}
	return nil
}

func (s *fakeSub) lastScope() domain.ChangeScope {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.scopes) == 0 {
		return domain.ChangeScope{}
	}
	return s.scopes[len(s.scopes)-1]
}

type harness struct {
	t         *testing.T
	m         *model
	be        *fakeBackend
	sub       *fakeSub
	clock     time.Time
	late      chan tea.Msg
	held      []tea.Msg
	submitted time.Time
}

const (
	lateBuffer  = 64
	awaitWithin = 5 * time.Second
)

type harnessOpts struct {
	overrides map[string][]string
	view      ViewSpec
	theme     string
	corners   string
	colors    map[string]map[string]string
	width     int
	height    int
	assignees AssigneeService
	prefs     Preferences
	activity  ActivitySettings
	// inspector leaves the inspector beside the cards open; most tests are
	// about the cards and dialogs without it.
	inspector bool
}

func newHarness(t *testing.T, be *fakeBackend, overrides map[string][]string) *harness {
	t.Helper()
	return newHarnessWith(t, be, harnessOpts{overrides: overrides})
}

func newHarnessWith(t *testing.T, be *fakeBackend, o harnessOpts) *harness {
	t.Helper()
	svc := be.services()
	if o.assignees != nil {
		svc.Assignees = o.assignees
	}
	h := newHarnessOn(t, svc, o)
	h.be = be
	h.run(h.m.Init())
	return h
}

type checkedHarness struct {
	*harness
	checker *testsupport.Checker
	svc     *app.Services
}

const (
	storeRemoveAttempts = 50
	storeRemovePause    = 20 * time.Millisecond
)

func newCheckedHarness(t *testing.T, o harnessOpts) checkedHarness {
	t.Helper()
	log := discardLog()
	dir, err := os.MkdirTemp("", "blanc-tui-")
	if err != nil {
		t.Fatal(err)
	}
	st, err := sqlite.Open(context.Background(), filepath.Join(dir, "blanc.db"), domain.BuiltinStatuses(), log)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		st.Close()
		for range storeRemoveAttempts {
			if os.RemoveAll(dir) == nil {
				return
			}
			time.Sleep(storeRemovePause)
		}
	})
	checker := &testsupport.Checker{}
	svc := app.NewServices(st, app.SystemClock{}, log, app.WithChangeChecker(checker))
	ctx := context.Background()
	for _, seed := range []struct {
		list   string
		titles []string
	}{{"Work", []string{"w1", "w2"}}, {"Home", []string{"h1"}}, {"Reading", []string{"r1"}}} {
		list, err := svc.Lists.Create(ctx, seed.list, "")
		if err != nil {
			t.Fatal(err)
		}
		for _, title := range seed.titles {
			if _, err := svc.Items.Add(ctx, list.ID, domain.PlaceBottom(), []domain.ItemDraft{{Title: title}}); err != nil {
				t.Fatal(err)
			}
		}
	}
	h := newHarnessOn(t, servicesFrom(svc), o)
	h.async(h.m.Init())
	h.await(func(tea.Msg) bool { return h.contains("w1") })
	return checkedHarness{harness: h, checker: checker, svc: svc}
}

func (h checkedHarness) item(title string) domain.Item {
	h.t.Helper()
	ctx := context.Background()
	lists, err := h.svc.Lists.All(ctx)
	if err != nil {
		h.t.Fatal(err)
	}
	for _, l := range lists {
		items, err := h.svc.Items.ByList(ctx, l.ID, domain.ItemFilter{})
		if err != nil {
			h.t.Fatal(err)
		}
		for _, it := range items {
			if it.Title == title {
				return it
			}
		}
	}
	return domain.Item{}
}

func (h checkedHarness) list(name string) domain.List {
	h.t.Helper()
	list, err := h.svc.Lists.Find(context.Background(), name)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		h.t.Fatal(err)
	}
	return list
}

func (h checkedHarness) holdChecks() (release func()) {
	release = h.checker.Hold()
	h.t.Cleanup(release)
	return release
}

func (h checkedHarness) submitHeld(submit ...string) (release func()) {
	h.t.Helper()
	release = h.holdChecks()
	for _, key := range submit {
		h.pressAsync(key)
	}
	return release
}

func (h checkedHarness) submitAnswered(answer app.Verdict, submit ...string) {
	h.t.Helper()
	h.checker.Answer(answer)
	for _, key := range submit {
		h.pressAsync(key)
	}
	h.awaitResult()
}

func (h *harness) awaitGrace() {
	h.t.Helper()
	h.await(is[jobGraceMsg])
	if waited := time.Since(h.submitted); waited < app.LoadingGrace {
		h.t.Errorf("the save showed as pending %v after the submit, before the %v grace", waited, app.LoadingGrace)
	}
}

func (h *harness) awaitShows(text func() string, want string) {
	h.t.Helper()
	if shows(text(), want) {
		return
	}
	defer func() {
		if got := text(); !shows(got, want) {
			h.t.Errorf("shows %q, want %q", got, want)
		}
	}()
	h.await(func(tea.Msg) bool { return shows(text(), want) })
}

func (h *harness) settleFor(d time.Duration) {
	h.t.Helper()
	deadline := time.After(time.Until(h.submitted.Add(d)))
	for {
		select {
		case msg := <-h.late:
			if time.Since(h.submitted) >= app.LoadingGrace {
				h.held = append(h.held, msg)
				return
			}
			h.apply(msg)
		case <-deadline:
			return
		}
	}
}

func (h *harness) apply(msg tea.Msg) {
	_, cmd := h.m.Update(msg)
	h.async(cmd)
}

// isResult matches the result of any save, a move included.
func isResult(msg tea.Msg) bool { return is[opResultMsg](msg) || is[moveSavedMsg](msg) }

func (h *harness) awaitResult() {
	h.t.Helper()
	h.await(isResult)
}

func (h *harness) awaitAll(wanted ...func(tea.Msg) bool) {
	h.t.Helper()
	h.await(func(msg tea.Msg) bool {
		wanted = slices.DeleteFunc(wanted, func(w func(tea.Msg) bool) bool { return w(msg) })
		return len(wanted) == 0
	})
}

func (h *harness) dialogLines() []string {
	h.t.Helper()
	top := h.m.ov.modals.top()
	if top == nil {
		h.t.Fatalf("no dialog is open:\n%s", h.screen())
	}
	return splitLines(ansiStrip(top.view()))
}

func (h *harness) aboveButtons() string {
	h.t.Helper()
	lines := h.dialogLines()
	for i, line := range lines {
		if strings.Contains(line, "Cancel") && i >= 2 {
			return strings.TrimSpace(lines[i-2])
		}
	}
	h.t.Fatalf("the dialog has no buttons:\n%s", strings.Join(lines, "\n"))
	return ""
}

func (h *harness) requireBreathingRoom(text string) {
	h.t.Helper()
	h.requireBreathingRoomIn(h.dialogLines(), text)
}

func (h *harness) inspectorLines() []string {
	h.t.Helper()
	r := h.regionOf(hitInspectorEditor, nil)
	lines := splitLines(h.screen())
	for i, line := range lines {
		lines[i] = ansi.Cut(line, r.x, r.x+r.w)
	}
	return lines
}

func (h *harness) requireBreathingRoomIn(lines []string, text string) {
	h.t.Helper()
	for i, line := range lines {
		if !strings.Contains(line, text) {
			continue
		}
		if i == 0 || i == len(lines)-1 {
			h.t.Fatalf("%q is on the edge of the dialog, with no row on one side:\n%s", text, strings.Join(lines, "\n"))
		}
		if above := strings.Trim(lines[i-1], " "+upperHalfBlock); above != "" {
			h.t.Errorf("%q sits right under %q:\n%s", text, above, strings.Join(lines, "\n"))
		}
		if below := strings.TrimSpace(lines[i+1]); below != "" {
			h.t.Errorf("%q sits right over %q:\n%s", text, below, strings.Join(lines, "\n"))
		}
		return
	}
	h.t.Fatalf("no line of the dialog shows %q:\n%s", text, strings.Join(lines, "\n"))
}

func (h *harness) clickButton(label string) {
	h.t.Helper()
	h.clickDialogText("  " + label + "  ")
}

func (h *harness) clickDialogText(text string) {
	h.t.Helper()
	box := h.m.modalRect()
	lines := h.dialogLines()
	for row, line := range lines {
		if col := strings.Index(line, text); col >= 0 {
			x, y := box.x+len([]rune(line[:col]))+1, box.y+row
			h.hoverAt(x, y)
			h.click(x, y)
			return
		}
	}
	h.t.Fatalf("the dialog does not show %q:\n%s", text, strings.Join(lines, "\n"))
}

func newHarnessOn(t *testing.T, svc Services, o harnessOpts) *harness {
	t.Helper()
	h := &harness{t: t, sub: newFakeSub(), clock: testTime, late: make(chan tea.Msg, lateBuffer)}
	if o.theme == "" {
		o.theme = themeDark
	}
	if o.width == 0 {
		o.width, o.height = 120, 36
	}
	if svc.Changes == nil {
		svc.Changes = fakeFeed{h.sub}
	}
	h.m = newModel(appDeps{
		ctx: context.Background(), menus: context.Background(), services: svc, log: discardLog(),
		keys: newKeymap(o.overrides, discardLog()), theme: o.theme, corners: o.corners, colors: o.colors, view: o.view, prefs: o.prefs, activity: o.activity,
		now: func() time.Time { return h.clock },
	})
	h.send(tea.WindowSizeMsg{Width: o.width, Height: o.height})
	h.m.ws.inspectorHidden = h.m.ws.inspectorHidden || !o.inspector
	return h
}

func (h *harness) send(msg tea.Msg) {
	h.t.Helper()
	_, cmd := h.m.Update(msg)
	h.run(cmd)
}

func (h *harness) run(cmd tea.Cmd) {
	h.t.Helper()
	for _, msg := range execute(cmd) {
		h.send(msg)
	}
}

func execute(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	result := make(chan tea.Msg, 1)
	go func() { result <- cmd() }()
	select {
	case msg := <-result:
		if batch, ok := msg.(tea.BatchMsg); ok {
			var out []tea.Msg
			for _, c := range batch {
				out = append(out, execute(c)...)
			}
			return out
		}
		if msg == nil {
			return nil
		}
		return []tea.Msg{msg}
	case <-time.After(30 * time.Millisecond):
		return nil
	}
}

func (h *harness) async(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	go func() {
		msg := cmd()
		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, c := range batch {
				h.async(c)
			}
			return
		}
		if msg != nil {
			h.late <- msg
		}
	}()
}

func (h *harness) await(wanted func(tea.Msg) bool) {
	h.t.Helper()
	for len(h.held) > 0 {
		msg := h.held[0]
		h.held = h.held[1:]
		if h.apply(msg); wanted(msg) {
			return
		}
	}
	timeout := time.After(awaitWithin)
	for {
		select {
		case msg := <-h.late:
			if h.apply(msg); wanted(msg) {
				return
			}
		case <-timeout:
			h.t.Fatal("the awaited message never arrived")
		}
	}
}

func is[T tea.Msg](msg tea.Msg) bool {
	_, ok := msg.(T)
	return ok
}

func (h *harness) pressAsync(key string) { h.sendAsync(keyMsg(key)) }

func (h *harness) sendAsync(msgs ...tea.Msg) {
	h.submitted = time.Now()
	for _, msg := range msgs {
		_, cmd := h.m.Update(msg)
		h.async(cmd)
	}
}

func (h *harness) keys(keys ...string) {
	h.t.Helper()
	for _, k := range keys {
		h.send(keyMsg(k))
	}
}

func (h *harness) typeText(text string) {
	h.t.Helper()
	for _, r := range text {
		h.send(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

var namedTestKeys = map[string]tea.KeyPressMsg{
	"enter":     {Code: tea.KeyEnter},
	"esc":       {Code: tea.KeyEscape},
	"tab":       {Code: tea.KeyTab},
	"shift+tab": {Code: tea.KeyTab, Mod: tea.ModShift},
	"space":     {Code: tea.KeySpace, Text: " "},
	"down":      {Code: tea.KeyDown},
	"up":        {Code: tea.KeyUp},
	"backspace": {Code: tea.KeyBackspace},
}

func keyMsg(k string) tea.KeyPressMsg {
	if msg, ok := namedTestKeys[k]; ok {
		return msg
	}
	if rest, ok := strings.CutPrefix(k, "ctrl+"); ok {
		return tea.KeyPressMsg{Code: []rune(rest)[0], Mod: tea.ModCtrl}
	}
	r := []rune(k)[0]
	return tea.KeyPressMsg{Code: r, Text: k}
}

func (h *harness) press(x, y int) {
	h.t.Helper()
	h.send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
}

func (h *harness) release(x, y int) {
	h.t.Helper()
	h.send(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
}

func (h *harness) drag(x, y int) {
	h.t.Helper()
	h.send(tea.MouseMotionMsg{X: x, Y: y, Button: tea.MouseLeft})
}

func (h *harness) hoverAt(x, y int) {
	h.t.Helper()
	h.send(tea.MouseMotionMsg{X: x, Y: y, Button: tea.MouseNone})
}

func (b *buttonBar) centerOf(idx int) int { return (b.spans[idx].start + b.spans[idx].end) / 2 }

func (h *harness) wheel(x, y int, down bool) {
	h.t.Helper()
	button := tea.MouseWheelUp
	if down {
		button = tea.MouseWheelDown
	}
	h.send(tea.MouseWheelMsg{X: x, Y: y, Button: button})
}

func (h *harness) click(x, y int) {
	h.t.Helper()
	h.press(x, y)
	h.release(x, y)
}

func (h *harness) screen() string { return ansi.Strip(h.m.frame) }

func (h *harness) contains(text string) bool { return strings.Contains(h.screen(), text) }

func (h *harness) requireText(text string) {
	h.t.Helper()
	if !h.contains(text) {
		h.t.Fatalf("screen does not contain %q:\n%s", text, h.screen())
	}
}

func (h *harness) rowOf(text string) int {
	for i, line := range strings.Split(h.screen(), "\n") {
		if strings.Contains(line, text) {
			return i
		}
	}
	h.t.Fatalf("no row contains %q:\n%s", text, h.screen())
	return -1
}

func (h *harness) selectedTitle() string {
	cd := h.m.ws.focused()
	if cd == nil {
		return ""
	}
	it, ok := cd.selected()
	if !ok {
		return ""
	}
	return it.Title
}

func stripANSI(s string) string { return ansi.Strip(s) }

func splitLines(s string) []string { return strings.Split(s, "\n") }

func contains(s, sub string) bool { return strings.Contains(s, sub) }

func ansiStrip(s string) string { return ansi.Strip(s) }

func containsText(m *model, text string) bool { return strings.Contains(ansi.Strip(m.frame), text) }

func (f *fakeBackend) seedItem(listID int64, title string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.appendItem(listID, title)
}

func domainStatus(key, name, category string) domain.Status {
	s, _ := domain.NewStatus(key, name, domain.Category(category))
	return s
}

func (h *harness) regionOf(kind hitKind, match func(hitTarget) bool) rect {
	h.t.Helper()
	regions := h.m.hits.regions
	for i := len(regions) - 1; i >= 0; i-- {
		r := regions[i]
		if r.target.kind == kind && (match == nil || match(r.target)) && !r.area.empty() {
			return r.area
		}
	}
	h.t.Fatalf("no hit region of kind %d on screen:\n%s", kind, h.screen())
	return rect{}
}

func (h *harness) hasRegion(kind hitKind, match func(hitTarget) bool) bool {
	for _, r := range h.m.hits.regions {
		if r.target.kind == kind && (match == nil || match(r.target)) && !r.area.empty() {
			return true
		}
	}
	return false
}

func forList(id cardID) func(hitTarget) bool { return func(t hitTarget) bool { return t.card == id } }

func forItem(id int64) func(hitTarget) bool { return func(t hitTarget) bool { return t.item == id } }

func (h *harness) clickAsync(kind hitKind, match func(hitTarget) bool) {
	h.t.Helper()
	r := h.regionOf(kind, match)
	x := r.x + r.w/2
	h.sendAsync(tea.MouseClickMsg{X: x, Y: r.y, Button: tea.MouseLeft}, tea.MouseReleaseMsg{X: x, Y: r.y, Button: tea.MouseLeft})
}

func (h *harness) clickRegion(kind hitKind, match func(hitTarget) bool) {
	h.t.Helper()
	r := h.regionOf(kind, match)
	h.click(r.x+r.w/2, r.y)
}

func (h *harness) line(y int) string {
	lines := splitLines(h.screen())
	if y < 0 || y >= len(lines) {
		h.t.Fatalf("row %d outside the %d-row screen", y, len(lines))
	}
	return lines[y]
}

func (h *harness) notice() string {
	h.t.Helper()
	lines := splitLines(h.screen())
	return strings.TrimSpace(lines[len(lines)-1])
}

var sgr = regexp.MustCompile(`\x1b\[([0-9;]*)m`)

const (
	sgrForeground  = "38"
	sgrBackground  = "48"
	sgrTrueColor   = "2"
	sgrReverse     = "7"
	sgrFaint       = "2"
	trueColorParts = 4
	paletteParts   = 2
)

func sgrAttributes(params string) []string {
	var attrs []string
	parts := strings.Split(params, ";")
	for i := 0; i < len(parts); i++ {
		if (parts[i] == sgrForeground || parts[i] == sgrBackground) && i+1 < len(parts) {
			if parts[i+1] == sgrTrueColor {
				i += trueColorParts
			} else {
				i += paletteParts
			}
			continue
		}
		attrs = append(attrs, parts[i])
	}
	return attrs
}

func showsCursor(frame string) bool {
	for _, m := range sgr.FindAllStringSubmatch(frame, -1) {
		if slices.Contains(sgrAttributes(m[1]), sgrReverse) {
			return true
		}
	}
	return false
}

func foregroundOf(params string) string {
	_, fg, ok := strings.Cut(";"+params, ";"+sgrForeground+";"+sgrTrueColor+";")
	if !ok {
		return ""
	}
	parts := strings.SplitN(fg, ";", trueColorParts)
	return strings.Join(parts[:trueColorParts-1], ";")
}

func lastForeground(raw string) string {
	fg := ""
	for _, m := range sgr.FindAllStringSubmatch(raw, -1) {
		if code := foregroundOf(m[1]); code != "" {
			fg = code
		}
	}
	return fg
}

func (h *harness) prefixBefore(raw, where, text string) string {
	h.t.Helper()
	end := strings.Index(raw, text)
	if end < 0 {
		h.t.Fatalf("%s does not show %q", where, text)
	}
	return raw[:end]
}

func (h *harness) faintAt(text string) bool {
	h.t.Helper()
	codes := sgr.FindAllStringSubmatch(h.prefixBefore(h.m.frame, "the frame", text), -1)
	return len(codes) > 0 && slices.Contains(sgrAttributes(codes[len(codes)-1][1]), sgrFaint)
}

func (h *harness) rowTextOf(item int64) string {
	h.t.Helper()
	r := h.regionOf(hitRow, forItem(item))
	return ansi.Cut(h.line(r.y+r.h-itemFooterRise), r.x, r.x+r.w)
}

func foreground(th *theme, c color.Color) string {
	return foregroundOf(sgr.FindStringSubmatch(th.paint(c, nil, 0, "x"))[1])
}

func (h *harness) foregroundOnRow(y int, text string) string {
	h.t.Helper()
	return lastForeground(h.prefixBefore(splitLines(h.m.frame)[y], fmt.Sprintf("row %d", y), text))
}

func (h *harness) buttonColor(label string) string {
	h.t.Helper()
	return h.foregroundOnRow(h.rowOf("Cancel"), label)
}

func (h *harness) foregroundAt(text string) string {
	h.t.Helper()
	return lastForeground(h.prefixBefore(h.m.frame, "the frame", text))
}

func limitRows(n int) rowLimits { return rowLimits{ceiling: n, room: n} }

// heldWorkspace holds every list and item of the backend, as the view does
// once it has loaded them.
func heldWorkspace(be *fakeBackend) *workspace {
	ws := newWorkspace(newTheme(themeDark, nil, ""))
	summaries, _ := be.Summaries(context.Background())
	ids := make([]int64, len(summaries))
	for i, l := range summaries {
		ids[i] = l.ID
	}
	ws.init(summaries, ids, 0, true)
	for id, cd := range ws.cards {
		cd.receive(cd.reads.ask(), be.sorted(id))
	}
	return ws
}

// deliver sends the changes the backend reported since the last call, as
// the store's feed would, and the reload any of them asks for.
func (h *harness) deliver() {
	h.t.Helper()
	for _, c := range h.be.takeChanges() {
		h.send(changeMsg{change: c})
	}
	h.send(reloadTickMsg{})
}

// heldItem returns the record the view holds for an item.
func (h *harness) heldItem(id int64) domain.Item {
	h.t.Helper()
	for _, cd := range h.m.ws.cards {
		if it, ok := cd.holds(id); ok {
			return it
		}
	}
	h.t.Fatalf("the view holds no item %d", id)
	return domain.Item{}
}

// footerOf returns the screen row of the footer of the item whose title
// holds text.
func (h *harness) footerOf(text string) int {
	h.t.Helper()
	row := h.rowOf(text)
	at := textWidth(h.line(row)[:strings.Index(h.line(row), text)])
	for _, r := range h.m.hits.regions {
		if r.target.kind == hitRow && r.area.contains(at, row) {
			return r.area.y + r.area.h - itemFooterRise
		}
	}
	h.t.Fatalf("no item holds %q:\n%s", text, h.screen())
	return -1
}

// listCounts is the done/total the view holds for a list.
func listCounts(m *model, id int64) string {
	l, _ := m.ws.list(id)
	return fmt.Sprintf("%d/%d", l.Closed, l.Total())
}
