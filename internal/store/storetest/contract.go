package storetest

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store/external/wire"
)

// Connect opens a connection to the store a case runs against.
type Connect func(t *testing.T) app.Store

// Harness is one empty store for one case.
type Harness struct {
	// Connect opens a connection to the store. A case may call it more
	// than once to check that connections see each other's writes.
	Connect Connect
	// WriteRanks stores ranks straight into the store, bypassing it, to set
	// up tied ranks that no write produces. Cases that need it are skipped
	// when it is nil.
	WriteRanks func(ctx context.Context, ranks map[int64]string) error
	// Probe starts the backend once more, to be spoken to one message at a
	// time. Only stores reached through the store protocol have it; the
	// cases that need it are skipped when it is nil.
	Probe func() (Probe, error)
}

// Probe is a backend program spoken to one message at a time, as
// external.Probe does.
type Probe interface {
	// Initialize sends initialize with the given protocol version and
	// returns the reply.
	Initialize(ctx context.Context, version int) (wire.Message, error)
	// Call sends a request and returns the reply to it.
	Call(ctx context.Context, method string, params any) (wire.Message, error)
	// Send writes one line as it is.
	Send(line string) error
	// Receive returns the next message the backend sends.
	Receive(ctx context.Context) (wire.Message, error)
	Close() error
}

// Backend creates an empty store whose built-in statuses are builtins.
type Backend func(t *testing.T, builtins []domain.Status) Harness

var epoch = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

type contractCase struct {
	name     string
	run      func(*testing.T, Harness)
	builtins []domain.Status
}

func cases() []contractCase {
	return []contractCase{
		{name: "lists", run: connected(testLists)},
		{name: "items", run: connected(testItems)},
		{name: "statuses", run: connected(testStatuses)},
		{name: "feed", run: connected(testFeed)},
		{name: "moves", run: connected(testListMoves)},
		{name: "search", run: connected(testTextSearch)},
		{name: "folding", run: connected(testFolding)},
		{name: "conflicts", run: connected(testConflicts)},
		{name: "item-rules", run: connected(testItemRules)},
		{name: "list-order", run: connected(testListOrder)},
		{name: "missing-status", run: connected(testMissingStatus)},
		{name: "move-target", run: connected(testMoveTarget)},
		{name: "duplicate-subscription", run: connected(testDuplicateSubscription)},
		{name: "builtin-reseed", run: connected(testBuiltinReseed)},
		{name: "builtin-statuses", run: connected(testBuiltinStatuses), builtins: customBuiltins},
		{name: "authorship", run: connected(testAuthorship)},
		{name: "by-lists", run: connected(testByLists)},
		{name: "items-get", run: connected(testItemsGet)},
		{name: "create-batch", run: connected(testCreateBatch)},
		{name: "update-batch", run: connected(testUpdateBatch)},
		{name: "delete-batch", run: connected(testDeleteBatch)},
		{name: "placement", run: connected(testPlacement)},
		{name: "ties", run: testTies},
		{name: "feed-records", run: connected(testFeedRecords)},
		{name: "version", run: testVersion},
		{name: "protocol", run: testProtocol},
		{name: "many-ids", run: connected(testManyIDs)},
		{name: "concurrent-placement", run: connected(testConcurrentPlacement)},
		{name: "fresh-ids", run: connected(testFreshIDs)},
		{name: "feed-rules", run: connected(testFeedRules)},
		{name: "watch-order", run: connected(testWatchOrder)},
		{name: "batch-checks", run: connected(testBatchChecks)},
		{name: "respaced-in-batch", run: testRespacedInBatch},
		{name: "corrupt-ranks", run: testCorruptRanks},
		{name: "activity", run: connected(testActivity)},
		{name: "archived-at", run: connected(testArchivedAt)},
		{name: "retention-switches", run: connected(testRetentionSwitches)},
		{name: "sweep-archive", run: connected(testSweepArchive)},
		{name: "sweep-delete", run: connected(testSweepDelete)},
		{name: "sweep-cutoffs", run: connected(testSweepCutoffs)},
		{name: "sweep-feed", run: connected(testSweepFeed)},
		{name: "sweep-concurrent", run: connected(testSweepConcurrent)},
		{name: "retention-settings", run: connected(testRetentionSettings)},
	}
}

// CaseNames returns the names of the suite's cases, in the order Run runs
// them.
func CaseNames() []string {
	all := cases()
	names := make([]string, len(all))
	for i, c := range all {
		names[i] = c.name
	}
	return names
}

func Run(t *testing.T, newBackend Backend) {
	t.Helper()
	for _, c := range cases() {
		builtins := c.builtins
		if builtins == nil {
			builtins = domain.BuiltinStatuses()
		}
		t.Run(c.name, func(t *testing.T) { c.run(t, newBackend(t, builtins)) })
	}
}

func connected(run func(*testing.T, Connect)) func(*testing.T, Harness) {
	return func(t *testing.T, h Harness) { run(t, h.Connect) }
}

func testLists(t *testing.T, connect Connect) {
	ctx := context.Background()
	st := connect(t)
	t.Cleanup(func() { st.Close() })

	work := newList(t, st, "Work")
	if work.ID == 0 {
		t.Fatal("Create did not assign an id")
	}

	got, err := st.Lists().Get(ctx, work.ID)
	if err != nil || got.Name != "Work" || !got.CreatedAt.Equal(epoch) {
		t.Fatalf("Get = %+v, %v", got, err)
	}

	byName, err := st.Lists().FindByName(ctx, "work")
	if err != nil || byName.ID != work.ID {
		t.Fatalf("FindByName is not case-insensitive: %+v, %v", byName, err)
	}

	dup, _ := domain.NewList("WORK", "", domain.UserAuthor, epoch)
	if err := st.Lists().Create(ctx, &dup); !errors.Is(err, domain.ErrAlreadyExists) {
		t.Errorf("duplicate name: got %v, want ErrAlreadyExists", err)
	}

	if _, err := st.Lists().Get(ctx, unknownID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("Get missing: got %v, want ErrNotFound", err)
	}

	home := newList(t, st, "Home")
	name := "Household"
	assignee := "sam"
	if err := home.Apply(domain.ListPatch{Name: &name, Assignee: &assignee}, domain.UserAuthor, epoch.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	sent := home
	sent.CreatedAt = epoch.Add(time.Hour)
	stored, err := st.Lists().Update(ctx, sent, listReadAt(t, st, home.ID))
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if stored.ID != home.ID || stored.Name != name || stored.Assignee != assignee || !stored.UpdatedAt.Equal(home.UpdatedAt) || !stored.CreatedAt.Equal(epoch) {
		t.Errorf("Update returned %+v, want the list as stored", stored)
	}
	for i, want := range []bool{true, false, true} {
		home.SetArchived(want, domain.UserAuthor, epoch.Add(time.Duration(2+i)*time.Hour))
		if _, err := st.Lists().Update(ctx, home, listReadAt(t, st, home.ID)); err != nil {
			t.Fatalf("Update archived=%v: %v", want, err)
		}
		if got, err := st.Lists().Get(ctx, home.ID); err != nil || got.Archived != want {
			t.Errorf("Get after archived=%v: %+v, %v", want, got, err)
		}
		all, err := st.Lists().All(ctx)
		if err != nil {
			t.Fatalf("All: %v", err)
		}
		found := false
		for _, l := range all {
			if l.ID == home.ID {
				found = true
				if l.Archived != want {
					t.Errorf("All after archived=%v: %+v", want, l)
				}
			}
			if l.ID == work.ID && l.Archived {
				t.Errorf("All reports work archived: %+v", l)
			}
		}
		if !found {
			t.Errorf("All omits list %d: %+v", home.ID, all)
		}
	}
	other := home
	other.Name = "work"
	if _, err := st.Lists().Update(ctx, other, listReadAt(t, st, other.ID)); !errors.Is(err, domain.ErrAlreadyExists) {
		t.Errorf("rename onto existing: got %v, want ErrAlreadyExists", err)
	}

	newItem(t, st, work.ID, "a", domain.StatusTodo)
	newItem(t, st, work.ID, "b", domain.StatusInProgress)
	newItem(t, st, work.ID, "c", domain.StatusDone)
	summaries, err := st.Lists().Summaries(ctx)
	if err != nil || len(summaries) != 2 {
		t.Fatalf("Summaries = %+v, %v", summaries, err)
	}
	if s := summaries[0]; s.ID != work.ID || s.Open != 1 || s.Active != 1 || s.Closed != 1 || s.Total() != 3 {
		t.Errorf("work summary = %+v", s)
	}
	if s := summaries[0]; s.Archived {
		t.Errorf("work summary is archived: %+v", s)
	}
	if s := summaries[1]; s.Name != "Household" || s.Assignee != "sam" || s.Total() != 0 || !s.Archived {
		t.Errorf("home summary = %+v", s)
	}

	if err := st.Lists().Delete(ctx, work.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := st.Lists().Delete(ctx, work.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("second Delete: got %v, want ErrNotFound", err)
	}
	if items := listItems(t, st, work.ID, domain.ItemFilter{}); len(items) != 0 {
		t.Errorf("items survive list deletion: %+v", items)
	}
}

func testItems(t *testing.T, connect Connect) {
	ctx := context.Background()
	st := connect(t)
	t.Cleanup(func() { st.Close() })
	list := newList(t, st, "Work")

	second := newItem(t, st, list.ID, "second", domain.StatusInProgress)
	third := newItem(t, st, list.ID, "third", domain.StatusDone)
	first := placeItem(t, st, list.ID, domain.PlaceTop(), "first", domain.StatusTodo)
	upper := placeItem(t, st, list.ID, domain.PlaceAfter(second.ID), "between second and third", domain.StatusTodo)

	assertOrder(t, st, list.ID, first.ID, second.ID, upper.ID, third.ID)

	filtered := listItems(t, st, list.ID, domain.ItemFilter{Statuses: []string{domain.StatusTodo, domain.StatusDone}})
	if len(filtered) != 3 {
		t.Errorf("status filter = %d items, want 3", len(filtered))
	}

	who := "Sam"
	readAt := second.UpdatedAt
	second.Apply(domain.ItemPatch{Assignee: &who}, domain.UserAuthor, epoch)
	if _, err := updateItem(t, st, second, readAt); err != nil {
		t.Fatal(err)
	}
	assigned := listItems(t, st, list.ID, domain.ItemFilter{Assignee: "sam"})
	if len(assigned) != 1 || assigned[0].ID != second.ID {
		t.Errorf("assignee filter = %+v", assigned)
	}

	got := getItem(t, st, second.ID)
	if got.Assignee != "Sam" || got.Rank != second.Rank {
		t.Errorf("Get after update = %+v, want the assignee changed and the rank kept", got)
	}

	bad := first
	bad.Status = "no-such-status"
	if _, err := updateItem(t, st, bad, first.UpdatedAt); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("unknown status on update: got %v, want ErrInvalid", err)
	}
	orphan := draftItem(t, domain.ItemDraft{Title: "x", Status: domain.StatusTodo})
	if _, err := st.Items().Create(ctx, unknownID, domain.PlaceBottom(), []domain.ItemInput{orphan}); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("unknown list on create: got %v, want ErrInvalid", err)
	}

	if err := st.Items().Delete(ctx, []int64{first.ID}); err != nil {
		t.Fatal(err)
	}
	if items, err := st.Items().Get(ctx, []int64{first.ID}); err != nil || len(items) != 0 {
		t.Errorf("Get deleted = %+v, %v; want no items", items, err)
	}
	if err := st.Items().Delete(ctx, []int64{first.ID}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("Delete deleted: got %v, want ErrNotFound", err)
	}
}

func testStatuses(t *testing.T, connect Connect) {
	ctx := context.Background()
	st := connect(t)
	t.Cleanup(func() { st.Close() })

	all, err := st.Statuses().All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	builtins := domain.BuiltinStatuses()
	if len(all) != len(builtins) {
		t.Fatalf("fresh store has %d statuses, want %d built-ins", len(all), len(builtins))
	}
	for i, b := range builtins {
		if all[i].Key != b.Key || !all[i].Builtin || all[i].Category != b.Category {
			t.Errorf("status %d = %+v, want built-in %+v", i, all[i], b)
		}
	}

	review, _ := domain.NewStatus("in-review", "In review", domain.CategoryActive)
	review.Builtin, review.Position = true, 99
	created, err := st.Statuses().Create(ctx, review)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	want := domain.Status{Key: "in-review", Name: "In review", Category: domain.CategoryActive, Builtin: false, Position: len(builtins)}
	if created != want {
		t.Errorf("Create returned %+v, want the status as stored %+v", created, want)
	}
	if _, err := st.Statuses().Create(ctx, review); !errors.Is(err, domain.ErrAlreadyExists) {
		t.Errorf("duplicate status: got %v, want ErrAlreadyExists", err)
	}
	if got, err := st.Statuses().Get(ctx, "in-review"); err != nil || got != want {
		t.Errorf("Get custom = %+v, %v", got, err)
	}

	list := newList(t, st, "Work")
	newItem(t, st, list.ID, "needs review", "in-review")
	if err := st.Statuses().Delete(ctx, "in-review"); !errors.Is(err, domain.ErrInUse) {
		t.Errorf("delete in-use status: got %v, want ErrInUse", err)
	}

	unused, _ := domain.NewStatus("someday", "Someday", domain.CategoryOpen)
	if _, err := st.Statuses().Create(ctx, unused); err != nil {
		t.Fatal(err)
	}
	if err := st.Statuses().Delete(ctx, "someday"); err != nil {
		t.Errorf("delete unused status: %v", err)
	}
	if _, err := st.Statuses().Get(ctx, "someday"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("Get deleted status: got %v, want ErrNotFound", err)
	}
}

func testFeed(t *testing.T, connect Connect) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	reader, writer := connect(t), connect(t)
	t.Cleanup(func() { reader.Close(); writer.Close() })

	visible := newList(t, writer, "visible")
	hidden := newList(t, writer, "hidden")

	sub, err := reader.Changes().Subscribe(ctx)
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	watchSettled(t, reader, sub, domain.ChangeScope{ListIDs: []int64{visible.ID}})

	newItem(t, writer, hidden.ID, "not interesting", domain.StatusTodo)
	wanted := newItem(t, writer, visible.ID, "interesting", domain.StatusTodo)

	got := next(t, sub)
	if got.Entity != domain.EntityItem || got.Op != domain.OpCreated || got.ListID != visible.ID {
		t.Fatalf("first change = %+v, want item created in list %d (hidden list changes must be filtered)", got, visible.ID)
	}

	done := domain.StatusDone
	readAt := wanted.UpdatedAt
	wanted.Apply(domain.ItemPatch{Status: &done}, domain.UserAuthor, epoch)
	if _, err := updateItem(t, writer, wanted, readAt); err != nil {
		t.Fatal(err)
	}
	if got := next(t, sub); got.Op != domain.OpUpdated || got.Ref == "" {
		t.Errorf("update change = %+v", got)
	}

	newList(t, writer, "brand new")
	if got := next(t, sub); got.Entity != domain.EntityList || got.Op != domain.OpCreated {
		t.Errorf("list change = %+v, want list created regardless of scope", got)
	}

	watchSettled(t, reader, sub, domain.ChangeScope{AllLists: true})
	newItem(t, writer, hidden.ID, "now interesting", domain.StatusTodo)
	if got := next(t, sub); got.ListID != hidden.ID {
		t.Errorf("after widening scope got %+v, want change in list %d", got, hidden.ID)
	}

	if err := sub.Close(); err != nil {
		t.Errorf("Close: %v", err)
	}
	select {
	case _, open := <-sub.Changes():
		if open {
			t.Error("channel still delivers after Close")
		}
	case <-time.After(5 * time.Second):
		t.Error("channel not closed after Close")
	}
}

func testTextSearch(t *testing.T, connect Connect) {
	st := connect(t)
	t.Cleanup(func() { st.Close() })
	list := newList(t, st, "Work")
	other := newList(t, st, "Other")

	report := newItem(t, st, list.ID, "Write the Quarterly report", domain.StatusTodo)
	notes := createItems(t, st, list.ID, domain.PlaceBottom(), draftItem(t, domain.ItemDraft{Title: "Plan", Notes: "mention the REPORT deadline"}))[0]
	newItem(t, st, list.ID, "Unrelated", domain.StatusTodo)
	newItem(t, st, list.ID, "100% done_ish", domain.StatusTodo)
	newItem(t, st, other.ID, "report in another list", domain.StatusTodo)

	got := listItems(t, st, list.ID, domain.ItemFilter{Text: "report"})
	if len(got) != 2 || got[0].ID != report.ID || got[1].ID != notes.ID {
		t.Errorf("text search = %+v; want the title match then the notes match, in rank order, from this list only", got)
	}
	for text, want := range map[string]int{"100%": 1, "done_": 1, "%": 1, "_": 1, "nothing-matches": 0, "": 4} {
		if items := listItems(t, st, list.ID, domain.ItemFilter{Text: text}); len(items) != want {
			t.Errorf("search %q = %d items; want %d (wildcards must be literal)", text, len(items), want)
		}
	}
	if combined := listItems(t, st, list.ID, domain.ItemFilter{Text: "report", Statuses: []string{domain.StatusDone}}); len(combined) != 0 {
		t.Errorf("text and status filters must both apply: %+v", combined)
	}
}

func testListMoves(t *testing.T, connect Connect) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	reader, writer := connect(t), connect(t)
	t.Cleanup(func() { reader.Close(); writer.Close() })

	from := newList(t, writer, "from")
	to := newList(t, writer, "to")
	resident := newItem(t, writer, to.ID, "resident", domain.StatusTodo)
	item := newItem(t, writer, from.ID, "traveller", domain.StatusTodo)

	sub, err := reader.Changes().Subscribe(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer sub.Close()
	watchSettled(t, reader, sub, domain.ChangeScope{ListIDs: []int64{from.ID}})

	readAt := item.UpdatedAt
	item.MoveTo(to.ID, domain.UserAuthor, epoch.Add(time.Minute))
	moved, err := updateItem(t, writer, item, readAt)
	if err != nil {
		t.Fatalf("move to another list: %v", err)
	}
	if moved.ListID != to.ID || moved.Rank <= resident.Rank {
		t.Errorf("moved item = %+v, want it in list %d below %q", moved, to.ID, resident.Rank)
	}
	if left := listItems(t, writer, from.ID, domain.ItemFilter{}); len(left) != 0 {
		t.Errorf("item still listed in the old list: %+v", left)
	}
	assertOrder(t, writer, to.ID, resident.ID, item.ID)
	c := next(t, sub)
	if c.Entity != domain.EntityItem || c.Op != domain.OpUpdated || c.ListID != to.ID || c.PreviousListID != from.ID {
		t.Errorf("a subscriber of the old list must hear about the move, with both lists named, got %+v", c)
	}

	readAt = moved.UpdatedAt
	moved.MoveTo(unknownID, domain.UserAuthor, epoch.Add(2*time.Minute))
	if _, err := updateItem(t, writer, moved, readAt); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("move to a missing list: got %v, want ErrInvalid", err)
	}
}
