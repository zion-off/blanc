package app_test

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/testsupport"
)

type checked struct {
	svc     *app.Services
	checker *testsupport.Checker
	sink    *captured
}

type checkedRace struct {
	*racer
	checker *testsupport.Checker
	fixture
}

func newCheckedRace(t *testing.T, opts ...app.Option) checkedRace {
	t.Helper()
	checker := &testsupport.Checker{}
	r := newRacer(t, append(opts, app.WithChangeChecker(checker))...)
	return checkedRace{racer: r, checker: checker, fixture: newFixture(t, r.svc)}
}

func newChecked(t *testing.T, opts ...app.Option) checked {
	t.Helper()
	checker := &testsupport.Checker{}
	svc, sink := newObservedServices(t, append(opts, app.WithChangeChecker(checker))...)
	return checked{svc: svc, checker: checker, sink: sink}
}

func snapshot(t *testing.T, svc *app.Services) string {
	t.Helper()
	ctx := context.Background()
	lists, err := svc.Lists.All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	statuses, err := svc.Statuses.All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%+v\n", statuses)
	for _, l := range lists {
		items, err := svc.Items.ByList(ctx, l.ID, domain.ItemFilter{})
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&b, "%+v\n%+v\n", l, items)
	}
	return b.String()
}

func eventNames(events []domain.Event) []string {
	names := make([]string, len(events))
	for i, e := range events {
		names[i] = e.Name
	}
	return names
}

var refusal = app.Refusal{Source: "claude", Reason: "Session abc has ended"}

func refusedByClaude(_ *testing.T, c *testsupport.Checker) context.Context {
	c.Answer(app.Verdict{Refusals: []app.Refusal{refusal}})
	return context.Background()
}

func cancelledWhileChecking(_ *testing.T, c *testsupport.Checker) context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	c.During(func(context.Context) { cancel() })
	return ctx
}

func TestChecks_TheAnswerDecidesWhetherTheChangeIsSaved(t *testing.T) {
	cases := []struct {
		name     string
		arrange  func(t *testing.T, c *testsupport.Checker) context.Context
		saved    bool
		err      string
		refusals []app.Refusal
		reported []string
	}{
		{
			name:    "accepted",
			arrange: func(*testing.T, *testsupport.Checker) context.Context { return context.Background() },
			saved:   true,
		},
		{
			name:     "refused",
			arrange:  refusedByClaude,
			err:      "claude refused: Session abc has ended",
			refusals: []app.Refusal{refusal},
		},
		{
			name: "refused by two plugins",
			arrange: func(_ *testing.T, c *testsupport.Checker) context.Context {
				c.Answer(app.Verdict{Refusals: []app.Refusal{refusal, {Source: "ci", Reason: "Checks are running"}}})
				return context.Background()
			},
			err:      "claude refused: Session abc has ended; ci refused: Checks are running",
			refusals: []app.Refusal{refusal, {Source: "ci", Reason: "Checks are running"}},
		},
		{
			name: "failed",
			arrange: func(_ *testing.T, c *testsupport.Checker) context.Context {
				c.Answer(app.Verdict{Failures: []app.FailedCheck{{Source: "claude", Reason: "timed out after 5s"}}})
				return context.Background()
			},
			saved:    true,
			reported: []string{"saved without claude's check: timed out after 5s"},
		},
		{
			name: "refused by one plugin while another failed",
			arrange: func(_ *testing.T, c *testsupport.Checker) context.Context {
				c.Answer(app.Verdict{Refusals: []app.Refusal{refusal}, Failures: []app.FailedCheck{{Source: "ci", Reason: "exited with status 1"}}})
				return context.Background()
			},
			err:      "claude refused: Session abc has ended",
			refusals: []app.Refusal{refusal},
		},
		{
			name:    "cancelled while checking",
			arrange: cancelledWhileChecking,
			err:     "context canceled",
		},
		{
			name: "stopped while checking",
			arrange: func(t *testing.T, c *testsupport.Checker) context.Context {
				stop := make(chan struct{})
				c.During(func(ctx context.Context) {
					close(stop)
					select {
					case <-ctx.Done():
					case <-time.After(2 * time.Second):
						t.Error("the stop did not end the checks")
					}
				})
				return app.WithCheckStop(context.Background(), stop)
			},
			err: "context canceled",
		},
		{
			name: "past the caller's deadline while checking",
			arrange: func(t *testing.T, c *testsupport.Checker) context.Context {
				ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
				t.Cleanup(cancel)
				t.Cleanup(c.Hold())
				return ctx
			},
			err: "context deadline exceeded",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sink := &captured{}
			r := newCheckedRace(t, app.WithEventSink(sink))
			item := r.first
			sink.reset()
			before := len(r.checker.Asked())
			var writes int
			r.hooks.set(func(h *hooks) {
				h.itemWrite = func(domain.Item) error {
					writes++
					return nil
				}
			})
			var reported []string
			saveCtx := app.WithFailedChecks(tc.arrange(t, r.checker), func(fc app.FailedCheck) { reported = append(reported, fc.String()) })

			title := "New"
			_, err := first(r.svc.Items.Update(saveCtx, []domain.Item{item}, domain.ItemPatch{Title: &title}))

			if got := errorText(err); got != tc.err {
				t.Errorf("error = %q, want %q", got, tc.err)
			}
			var refused *app.RefusedError
			if errors.As(err, &refused); !slices.Equal(refusedBy(refused), tc.refusals) {
				t.Errorf("refusals = %+v, want %+v", refusedBy(refused), tc.refusals)
			}
			stored, _ := r.other.Items.Get(context.Background(), item.ID)
			if saved := stored.Title == title; saved != tc.saved || (writes > 0) != tc.saved {
				t.Errorf("saved = %v after %d writes, want saved %v and a write only for a saved change", saved, writes, tc.saved)
			}
			if published := len(sink.names()) > 0; published != tc.saved {
				t.Errorf("published %v, want events only for a saved change", sink.names())
			}
			if !slices.Equal(reported, tc.reported) {
				t.Errorf("reported %q, want %q", reported, tc.reported)
			}
			if asked := len(r.checker.Asked()) - before; asked != 1 {
				t.Errorf("asked %d times, want once", asked)
			}
		})
	}
}

func TestChecks_AFailedCheckIsReportedOnlyWhenTheChangeIsSaved(t *testing.T) {
	r := newCheckedRace(t)
	r.checker.Answer(app.Verdict{Failures: []app.FailedCheck{{Source: "claude", Reason: "timed out after 5s"}}})
	r.hooks.set(func(h *hooks) { h.itemWrite = func(domain.Item) error { return errors.New("disk full") } })
	var reported []app.FailedCheck
	ctx := app.WithFailedChecks(context.Background(), func(f app.FailedCheck) { reported = append(reported, f) })
	title := "New"
	if _, err := first(r.svc.Items.Update(ctx, []domain.Item{r.first}, domain.ItemPatch{Title: &title})); err == nil {
		t.Fatal("the update was saved although the store failed")
	}
	if len(r.checker.Asked()) == 0 || len(reported) != 0 {
		t.Errorf("asked %d times, reported %+v; a change that was not saved must not be reported as saved without a check", len(r.checker.Asked()), reported)
	}
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func refusedBy(err *app.RefusedError) []app.Refusal {
	if err == nil {
		return nil
	}
	return err.Refusals
}

type fixture struct {
	work, later, archived domain.List
	first, last           domain.Item
	status                domain.Status
}

func newFixture(t *testing.T, svc *app.Services) fixture {
	t.Helper()
	ctx := context.Background()
	work, _ := svc.Lists.Create(ctx, "Work", "")
	later, _ := svc.Lists.Create(ctx, "Later", "")
	old, _ := svc.Lists.Create(ctx, "Old", "")
	archived, err := svc.Lists.SetArchived(ctx, old, true)
	if err != nil {
		t.Fatal(err)
	}
	status, err := svc.Statuses.Add(ctx, "waiting", "", domain.CategoryOpen)
	if err != nil {
		t.Fatal(err)
	}
	items := addItems(t, svc, work.ID, "first", "last")
	return fixture{work: work, later: later, archived: archived, first: items[0], last: items[1], status: status}
}

func addNew(ctx context.Context, svc *app.Services, f fixture) error {
	_, err := addOne(ctx, svc, f.work.ID, domain.ItemDraft{Title: "new"}, domain.PlaceTop())
	return err
}

func moveLastToTop(ctx context.Context, svc *app.Services, f fixture) error {
	_, err := first(svc.Items.Move(ctx, f.last, domain.PlaceTop()))
	return err
}

func TestChecks_EachChangeIsCheckedOnceWithTheEventsItWillPublish(t *testing.T) {
	cases := []struct {
		name    string
		change  func(ctx context.Context, svc *app.Services, f fixture) error
		events  []string
		inspect func(t *testing.T, f fixture, e domain.Event)
	}{
		{
			name:   "add",
			change: addNew,
			events: []string{domain.EventItemCreated},
			inspect: func(t *testing.T, f fixture, e domain.Event) {
				if e.Item.ID != 0 || e.Item.Rank != "" || e.Item.Title != "new" || e.Item.ListID != f.work.ID {
					t.Errorf("item = %+v, want the new item with no id and no rank", e.Item)
				}
			},
		},
		{
			name: "update",
			change: func(ctx context.Context, svc *app.Services, f fixture) error {
				title := "renamed"
				_, err := first(svc.Items.Update(ctx, []domain.Item{f.first}, domain.ItemPatch{Title: &title}))
				return err
			},
			events: []string{domain.EventItemUpdated},
			inspect: func(t *testing.T, f fixture, e domain.Event) {
				if e.Item.Title != "renamed" || e.PreviousItem.Title != "first" {
					t.Errorf("item = %+v, before = %+v", e.Item, e.PreviousItem)
				}
			},
		},
		{
			name: "toggle",
			change: func(ctx context.Context, svc *app.Services, f fixture) error {
				_, err := first(svc.Items.Toggle(ctx, f.first))
				return err
			},
			events: []string{domain.EventItemUpdated, domain.EventItemStatusChanged},
			inspect: func(t *testing.T, f fixture, e domain.Event) {
				if e.Item.Status != domain.StatusDone || e.PreviousStatus != domain.StatusTodo {
					t.Errorf("item = %+v, previous status %q", e.Item, e.PreviousStatus)
				}
			},
		},
		{
			name:   "move",
			change: moveLastToTop,
			events: []string{domain.EventItemMoved},
			inspect: func(t *testing.T, f fixture, e domain.Event) {
				if e.Item.Rank != "" || e.PreviousItem.Rank != f.last.Rank || e.PreviousListID != 0 {
					t.Errorf("item = %+v, before = %+v, previous list %d; want no rank yet and the old rank before", e.Item, e.PreviousItem, e.PreviousListID)
				}
			},
		},
		{
			name: "move to another list",
			change: func(ctx context.Context, svc *app.Services, f fixture) error {
				_, err := first(svc.Items.MoveToList(ctx, f.first, f.later.ID, domain.PlaceBottom()))
				return err
			},
			events: []string{domain.EventItemMoved},
			inspect: func(t *testing.T, f fixture, e domain.Event) {
				if e.Item.ListID != f.later.ID || e.Item.Rank != "" || e.PreviousListID != f.work.ID {
					t.Errorf("item = %+v, previous list %d", e.Item, e.PreviousListID)
				}
			},
		},
		{
			name: "delete",
			change: func(ctx context.Context, svc *app.Services, f fixture) error {
				return svc.Items.Delete(ctx, []domain.Item{f.last})
			},
			events: []string{domain.EventItemDeleted},
			inspect: func(t *testing.T, f fixture, e domain.Event) {
				if e.Item.ID != f.last.ID || e.Item.Title != "last" {
					t.Errorf("item = %+v", e.Item)
				}
			},
		},
		{
			name: "create a list",
			change: func(ctx context.Context, svc *app.Services, f fixture) error {
				_, err := svc.Lists.Create(ctx, "New", "")
				return err
			},
			events: []string{domain.EventListCreated},
			inspect: func(t *testing.T, f fixture, e domain.Event) {
				if e.List.ID != 0 || e.List.Name != "New" {
					t.Errorf("list = %+v, want the new list with no id", e.List)
				}
			},
		},
		{
			name: "update a list",
			change: func(ctx context.Context, svc *app.Services, f fixture) error {
				name := "Renamed"
				_, err := svc.Lists.Update(ctx, f.work, domain.ListPatch{Name: &name})
				return err
			},
			events: []string{domain.EventListUpdated},
			inspect: func(t *testing.T, f fixture, e domain.Event) {
				if e.List.Name != "Renamed" || e.PreviousList.Name != "Work" {
					t.Errorf("list = %+v, before = %+v", e.List, e.PreviousList)
				}
			},
		},
		{
			name: "rename a list to its own name in other capitals",
			change: func(ctx context.Context, svc *app.Services, f fixture) error {
				name := "WORK"
				_, err := svc.Lists.Update(ctx, f.work, domain.ListPatch{Name: &name})
				return err
			},
			events: []string{domain.EventListUpdated},
			inspect: func(t *testing.T, f fixture, e domain.Event) {
				if e.List.Name != "WORK" || e.PreviousList.Name != "Work" {
					t.Errorf("list = %+v, before = %+v", e.List, e.PreviousList)
				}
			},
		},
		{
			name: "archive a list",
			change: func(ctx context.Context, svc *app.Services, f fixture) error {
				_, err := svc.Lists.SetArchived(ctx, f.work, true)
				return err
			},
			events: []string{domain.EventListArchived},
			inspect: func(t *testing.T, f fixture, e domain.Event) {
				if !e.List.Archived || e.PreviousList.Archived {
					t.Errorf("list = %+v, before = %+v", e.List, e.PreviousList)
				}
			},
		},
		{
			name: "restore a list",
			change: func(ctx context.Context, svc *app.Services, f fixture) error {
				_, err := svc.Lists.SetArchived(ctx, f.archived, false)
				return err
			},
			events: []string{domain.EventListUnarchived},
			inspect: func(t *testing.T, f fixture, e domain.Event) {
				if e.List.ID != f.archived.ID || e.List.Archived {
					t.Errorf("list = %+v", e.List)
				}
			},
		},
		{
			name: "delete a list",
			change: func(ctx context.Context, svc *app.Services, f fixture) error {
				return svc.Lists.Delete(ctx, f.later)
			},
			events: []string{domain.EventListDeleted},
			inspect: func(t *testing.T, f fixture, e domain.Event) {
				if e.List.ID != f.later.ID {
					t.Errorf("list = %+v", e.List)
				}
			},
		},
		{
			name: "add a status",
			change: func(ctx context.Context, svc *app.Services, f fixture) error {
				_, err := svc.Statuses.Add(ctx, "review", "", domain.CategoryOpen)
				return err
			},
			events: []string{domain.EventStatusCreated},
			inspect: func(t *testing.T, f fixture, e domain.Event) {
				if e.Status.Key != "review" {
					t.Errorf("status = %+v", e.Status)
				}
			},
		},
		{
			name: "remove a status",
			change: func(ctx context.Context, svc *app.Services, f fixture) error {
				return svc.Statuses.Remove(ctx, f.status.Key)
			},
			events: []string{domain.EventStatusDeleted},
			inspect: func(t *testing.T, f fixture, e domain.Event) {
				if e.Status.Key != f.status.Key {
					t.Errorf("status = %+v", e.Status)
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			accepted := newChecked(t, app.WithAuthor(author(t, "claude:abc")))
			f := newFixture(t, accepted.svc)
			before := len(accepted.checker.Asked())
			if err := tc.change(ctx, accepted.svc, f); err != nil {
				t.Fatal(err)
			}
			asked := accepted.checker.Asked()[before:]
			if len(asked) != 1 || !slices.Equal(eventNames(asked[0]), tc.events) {
				t.Fatalf("asked %d times, last about %v; want once about %v", len(asked), asked, tc.events)
			}
			for _, e := range asked[0] {
				if e.Author != author(t, "claude:abc") || e.At.IsZero() {
					t.Errorf("%s by %q at %v; want the change's author and time", e.Name, e.Author, e.At)
				}
			}
			tc.inspect(t, f, asked[0][0])

			refused := newChecked(t)
			f = newFixture(t, refused.svc)
			refused.checker.Answer(app.Verdict{Refusals: []app.Refusal{refusal}})
			refused.sink.reset()
			was := snapshot(t, refused.svc)
			err := tc.change(ctx, refused.svc, f)
			var refusedErr *app.RefusedError
			if !errors.As(err, &refusedErr) {
				t.Errorf("error = %v, want the refusal", err)
			}
			if now := snapshot(t, refused.svc); now != was {
				t.Errorf("a refused change was saved:\nbefore %s\nafter  %s", was, now)
			}
			if names := refused.sink.names(); len(names) != 0 {
				t.Errorf("a refused change published %v", names)
			}
		})
	}
}

func TestChecks_AStopThatComesBeforeTheChecksEndStopsTheSave(t *testing.T) {
	cases := []struct {
		name    string
		arrange func(r checkedRace, stop chan struct{})
	}{
		{"before the check starts", func(_ checkedRace, stop chan struct{}) { close(stop) }},
		{"during the read after a conflict", func(r checkedRace, stop chan struct{}) {
			r.hooks.set(func(h *hooks) {
				h.itemWriting = once(func() {
					if _, err := first(r.other.Items.Toggle(context.Background(), r.first)); err != nil {
						panic(err)
					}
				})
				h.itemRead = once(func() { close(stop) })
			})
		}},
		{"during a check that returns at once", func(r checkedRace, stop chan struct{}) {
			r.checker.During(func(context.Context) { close(stop) })
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			r := newCheckedRace(t)
			stop := make(chan struct{})
			tc.arrange(r, stop)
			title := "retitled"
			if _, err := first(r.svc.Items.Update(app.WithCheckStop(ctx, stop), []domain.Item{r.first}, domain.ItemPatch{Title: &title})); !errors.Is(err, context.Canceled) {
				t.Errorf("error = %v, want the save stopped", err)
			}
			if got, _ := r.other.Items.Get(ctx, r.first.ID); got.Title == title {
				t.Error("the change was saved after its checks were stopped")
			}
		})
	}
}

func TestChecks_StoppingTheChecksAfterTheyAcceptDoesNotStopTheSave(t *testing.T) {
	ctx := context.Background()
	r := newCheckedRace(t)
	it := r.first
	stop := make(chan struct{})
	r.hooks.set(func(h *hooks) {
		h.itemWrite = func(domain.Item) error {
			close(stop)
			time.Sleep(20 * time.Millisecond)
			return nil
		}
	})
	title := "retitled"
	if _, err := first(r.svc.Items.Update(app.WithCheckStop(ctx, stop), []domain.Item{it}, domain.ItemPatch{Title: &title})); err != nil {
		t.Fatalf("the save failed after its checks accepted: %v", err)
	}
	if got, _ := r.other.Items.Get(ctx, it.ID); got.Title != title {
		t.Errorf("title = %q, want %q", got.Title, title)
	}
}

func TestChecks_AStopThatNeverComesLeavesNothingRunning(t *testing.T) {
	ctx := context.Background()
	c := newChecked(t)
	f := newFixture(t, c.svc)
	stop := make(chan struct{})
	before := runtime.NumGoroutine()
	for i := range 50 {
		title := fmt.Sprintf("title %d", i)
		if _, err := first(c.svc.Items.Update(app.WithCheckStop(ctx, stop), []domain.Item{f.first}, domain.ItemPatch{Title: &title})); err != nil {
			t.Fatal(err)
		}
	}
	testsupport.Eventually(t, "the goroutines of 50 saves that waited for a stop ending", func() bool { return runtime.NumGoroutine() <= before+10 })
}

func TestChecks_AChangeThatPublishesNoEventIsNotChecked(t *testing.T) {
	cases := []struct {
		name   string
		change func(ctx context.Context, svc *app.Services, f fixture) error
		want   error
	}{
		{"move to the place it has", func(ctx context.Context, svc *app.Services, f fixture) error {
			_, err := first(svc.Items.Move(ctx, f.first, domain.PlaceAfter(f.first.ID)))
			return err
		}, nil},
		{"archive an archived list", func(ctx context.Context, svc *app.Services, f fixture) error {
			_, err := svc.Lists.SetArchived(ctx, f.archived, true)
			return err
		}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := newChecked(t)
			f := newFixture(t, c.svc)
			c.checker.Answer(app.Verdict{Refusals: []app.Refusal{refusal}})
			before := len(c.checker.Asked())
			if err := tc.change(context.Background(), c.svc, f); !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v; a change that is not checked cannot be refused", err, tc.want)
			}
			if asked := c.checker.Asked()[before:]; len(asked) != 0 {
				t.Errorf("asked about %v", asked)
			}
		})
	}
}

func TestChecks_AChangeTheStoreRejectsIsCheckedBeforeItIsSent(t *testing.T) {
	cases := []struct {
		name   string
		change func(ctx context.Context, svc *app.Services, f fixture) error
	}{
		{"add a status that exists", func(ctx context.Context, svc *app.Services, f fixture) error {
			_, err := svc.Statuses.Add(ctx, f.status.Key, "", domain.CategoryOpen)
			return err
		}},
		{"create a list with a name in use", func(ctx context.Context, svc *app.Services, f fixture) error {
			_, err := svc.Lists.Create(ctx, "work", "")
			return err
		}},
		{"rename a list to a name in use", func(ctx context.Context, svc *app.Services, f fixture) error {
			name := "Later"
			_, err := svc.Lists.Update(ctx, f.work, domain.ListPatch{Name: &name})
			return err
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := newChecked(t)
			f := newFixture(t, c.svc)
			before := len(c.checker.Asked())
			c.sink.reset()
			if err := tc.change(context.Background(), c.svc, f); !errors.Is(err, domain.ErrAlreadyExists) {
				t.Fatalf("error = %v, want the store's already exists", err)
			}
			if asked := c.checker.Asked()[before:]; len(asked) != 1 {
				t.Errorf("asked %d times, want once, before the store rejects the change", len(asked))
			}
			if names := c.sink.names(); len(names) != 0 {
				t.Errorf("published %v for a change the store rejected", names)
			}
		})
	}
}

func TestChecks_ASaveThatRacesAnotherIsCheckedAgainstTheRecordItReads(t *testing.T) {
	ctx := context.Background()
	r := newCheckedRace(t)
	it := r.first
	r.hooks.set(func(h *hooks) {
		h.itemWriting = once(func() {
			if _, err := first(r.other.Items.Toggle(ctx, it)); err != nil {
				t.Error(err)
			}
		})
	})
	asked := len(r.checker.Asked())
	title := "retitled"
	if _, err := first(r.svc.Items.Update(ctx, []domain.Item{it}, domain.ItemPatch{Title: &title})); err != nil {
		t.Fatal(err)
	}
	checks := r.checker.Asked()[asked:]
	if len(checks) != 2 {
		t.Fatalf("checked %d times, want twice: once before the conflict and again after", len(checks))
	}
	if first, again := checks[0][0].PreviousItem.Status, checks[1][0].PreviousItem.Status; first != domain.StatusTodo || again != domain.StatusDone {
		t.Errorf("checked against status %q, then %q; want the record re-read after the conflict", first, again)
	}
}

func TestChecks_ASaveDuringTheCheckOfAnAddOrMoveIsNotHeldUp(t *testing.T) {
	cases := []struct {
		name   string
		change func(ctx context.Context, svc *app.Services, f fixture) error
	}{
		{"add", addNew},
		{"move", moveLastToTop},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := newChecked(t)
			f := newFixture(t, c.svc)
			var nesting atomic.Bool
			var nested error
			c.checker.During(func(ctx context.Context) {
				if !nesting.CompareAndSwap(false, true) {
					return
				}
				ctx, cancel := context.WithTimeout(ctx, time.Second)
				defer cancel()
				_, nested = addOne(ctx, c.svc, f.work.ID, domain.ItemDraft{Title: "while checking"}, domain.PlaceBottom())
			})
			if err := tc.change(context.Background(), c.svc, f); err != nil {
				t.Fatal(err)
			}
			if !nesting.Load() || nested != nil {
				t.Errorf("nested save ran %v, failed with %v; a save to the same list during the check must not wait for the checked one", nesting.Load(), nested)
			}
		})
	}
}
