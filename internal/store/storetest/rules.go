package storetest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store/external/wire"
)

const (
	duplicateSubscribes = 8
	parallelStarts      = 4
)

type rawCaller interface {
	Call(ctx context.Context, method string, params, result any) error
}

func testItemRules(t *testing.T, connect Connect) {
	ctx := context.Background()
	st := connect(t)
	t.Cleanup(func() { st.Close() })
	list := newList(t, st, "Work")

	stray := draftItem(t, domain.ItemDraft{Title: "stray", Status: "no-such-status"})
	if _, err := st.Items().Create(ctx, list.ID, domain.PlaceBottom(), []domain.ItemInput{stray}); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("unknown status on create: got %v, want ErrInvalid", err)
	}

	item := newItem(t, st, list.ID, "task", domain.StatusTodo)
	ghost := item
	ghost.ID = item.ID + 1000
	if _, err := updateItem(t, st, ghost, item.UpdatedAt); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("update of an unknown id: got %v, want ErrNotFound", err)
	}

	readAt := item.UpdatedAt
	later := epoch.Add(time.Hour)
	title := "renamed"
	if err := item.Apply(domain.ItemPatch{Title: &title}, domain.UserAuthor, later); err != nil {
		t.Fatal(err)
	}
	item.CreatedAt = later
	stored, err := updateItem(t, st, item, readAt)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	got := getItem(t, st, item.ID)
	if !reflect.DeepEqual(stored, got) {
		t.Errorf("Update returned %+v, want the item as stored %+v", stored, got)
	}
	if got.Title != title || !got.UpdatedAt.Equal(item.UpdatedAt) {
		t.Errorf("after update = %+v, want title %q and updated_at %s", got, title, item.UpdatedAt)
	}
	if !got.CreatedAt.Equal(epoch) {
		t.Errorf("update changed created_at to %s, want %s", got.CreatedAt, epoch)
	}
}

func testListOrder(t *testing.T, connect Connect) {
	ctx := context.Background()
	st := connect(t)
	t.Cleanup(func() { st.Close() })

	var want []int64
	for _, name := range []string{"Zeta", "alpha", "Mid"} {
		want = append(want, newList(t, st, name).ID)
	}
	all, err := st.Lists().All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != len(want) {
		t.Fatalf("All returned %d lists, want %d", len(all), len(want))
	}
	for i, id := range want {
		if all[i].ID != id {
			t.Errorf("All position %d = %q (id %d), want id %d: lists.all is ordered by id", i, all[i].Name, all[i].ID, id)
		}
	}
}

func testMissingStatus(t *testing.T, connect Connect) {
	st := connect(t)
	t.Cleanup(func() { st.Close() })
	if err := st.Statuses().Delete(context.Background(), "no-such-status"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("delete of an unknown status: got %v, want ErrNotFound", err)
	}
}

func testMoveTarget(t *testing.T, connect Connect) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	reader, writer := connect(t), connect(t)
	t.Cleanup(func() { reader.Close(); writer.Close() })

	from := newList(t, writer, "from")
	to := newList(t, writer, "to")
	item := newItem(t, writer, from.ID, "traveller", domain.StatusTodo)

	sub, err := reader.Changes().Subscribe(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer sub.Close()
	watchSettled(t, reader, sub, domain.ChangeScope{ListIDs: []int64{to.ID}})

	readAt := item.UpdatedAt
	item.MoveTo(to.ID, domain.UserAuthor, epoch.Add(time.Minute))
	if _, err := updateItem(t, writer, item, readAt); err != nil {
		t.Fatalf("move to another list: %v", err)
	}
	c := next(t, sub)
	if c.Entity != domain.EntityItem || c.Op != domain.OpUpdated || c.ListID != to.ID || c.PreviousListID != from.ID || c.Ref != strconv.FormatInt(item.ID, 10) {
		t.Errorf("a subscriber of the new list must hear about the move, got %+v", c)
	}
}

func testDuplicateSubscription(t *testing.T, connect Connect) {
	st := connect(t)
	t.Cleanup(func() { st.Close() })
	raw, ok := st.(rawCaller)
	if !ok {
		t.Skip("the store does not expose raw protocol calls")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	const id = "storetest-duplicate"
	errs := make([]error, duplicateSubscribes)
	release := make(chan struct{})
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() {
			<-release
			var res wire.SubscribeResult
			errs[i] = raw.Call(ctx, wire.MethodChangesSubscribe, wire.SubscribeParams{SubscriptionID: id}, &res)
		})
	}
	close(release)
	wg.Wait()

	accepted := 0
	for _, err := range errs {
		switch {
		case err == nil:
			accepted++
		case !errors.Is(err, domain.ErrAlreadyExists):
			t.Errorf("subscribe with a taken id: got %v, want ErrAlreadyExists", err)
		}
	}
	if accepted != 1 {
		t.Errorf("%d of %d concurrent subscribes with one id succeeded, want exactly 1", accepted, duplicateSubscribes)
	}
	if accepted > 0 {
		if err := raw.Call(ctx, wire.MethodChangesUnsubscribe, wire.UnsubscribeParams{SubscriptionID: id}, nil); err != nil {
			t.Errorf("unsubscribe: %v", err)
		}
	}
}

func testBuiltinReseed(t *testing.T, connect Connect) {
	ctx := context.Background()
	seed := connect(t)
	t.Cleanup(func() { seed.Close() })
	list := newList(t, seed, "Work")
	item := newItem(t, seed, list.ID, "survivor", domain.StatusInProgress)
	custom, _ := domain.NewStatus("someday", "Someday", domain.CategoryOpen)
	if _, err := seed.Statuses().Create(ctx, custom); err != nil {
		t.Fatal(err)
	}

	t.Run("starts", func(t *testing.T) {
		for i := range parallelStarts {
			t.Run(fmt.Sprint(i+1), func(t *testing.T) {
				t.Parallel()
				st := connect(t)
				defer st.Close()
				checkStatuses(t, st, custom.Key)
			})
		}
	})

	checkStatuses(t, seed, custom.Key)
	if got := getItem(t, seed, item.ID); !reflect.DeepEqual(got, item) {
		t.Errorf("item after parallel starts = %+v; want it unchanged %+v", got, item)
	}
}

func checkStatuses(t *testing.T, st app.Store, custom string) {
	t.Helper()
	all, err := st.Statuses().All(context.Background())
	if err != nil {
		t.Errorf("statuses: %v", err)
		return
	}
	builtins := domain.BuiltinStatuses()
	if len(all) != len(builtins)+1 {
		t.Errorf("found %d statuses, want the %d built-ins and %q", len(all), len(builtins), custom)
		return
	}
	for i, b := range builtins {
		if all[i].Key != b.Key || !all[i].Builtin || all[i].Position != b.Position {
			t.Errorf("status %d = %+v, want built-in %+v", i, all[i], b)
		}
	}
	if last := all[len(builtins)]; last.Key != custom || last.Builtin {
		t.Errorf("status %d = %+v, want the custom status %q", len(builtins), last, custom)
	}
}

// customBuiltins stand in for a host whose built-in statuses differ from
// blanc's, to check that a store seeds the ones it is given and none of
// its own.
// The last two share a position and are given out of key order, so
// statuses.all must put finished before parked.
var customBuiltins = []domain.Status{
	{Key: "triage", Name: "Triage", Category: domain.CategoryOpen, Builtin: true, Position: 0},
	{Key: "doing", Name: "Doing", Category: domain.CategoryActive, Builtin: true, Position: 1},
	{Key: "parked", Name: "Parked", Category: domain.CategoryOpen, Builtin: true, Position: 2},
	{Key: "finished", Name: "Finished", Category: domain.CategoryClosed, Builtin: true, Position: 2},
}

// customOrder is customBuiltins as statuses.all orders them: by position,
// then key.
var customOrder = []domain.Status{customBuiltins[0], customBuiltins[1], customBuiltins[3], customBuiltins[2]}

func testBuiltinStatuses(t *testing.T, connect Connect) {
	ctx := context.Background()
	first := connect(t)
	t.Cleanup(func() { first.Close() })
	all, err := first.Statuses().All(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(all, customOrder) {
		t.Fatalf("a new store has statuses %+v, want exactly the built-in statuses of initialize, by position then key %+v", all, customOrder)
	}
	list := newList(t, first, "Work")
	if _, err := first.Items().Create(ctx, list.ID, domain.PlaceBottom(), draftItems(t, "uses todo")); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("create with status todo, which these built-ins lack: got %v, want ErrInvalid", err)
	}
	second := connect(t)
	t.Cleanup(func() { second.Close() })
	if again, err := second.Statuses().All(ctx); err != nil || !reflect.DeepEqual(again, customOrder) {
		t.Errorf("statuses after a second start = %+v, %v; want them unchanged", again, err)
	}
}

func testVersion(t *testing.T, h Harness) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for _, version := range []int{wire.ProtocolVersion - 1, wire.ProtocolVersion + 1} {
		reply := initializeWith(t, ctx, h, version)
		if err := replyError(reply); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("initialize with protocol version %d: got %v, want an invalid error", version, describeReply(reply))
		}
	}
	reply := initializeWith(t, ctx, h, wire.ProtocolVersion)
	var res wire.InitializeResult
	if err := replyResult(reply, &res); err != nil {
		t.Fatalf("initialize with protocol version %d: %v", wire.ProtocolVersion, err)
	}
	if res.ProtocolVersion != wire.ProtocolVersion {
		t.Errorf("asked for protocol version %d, the backend accepted and answered with version %d", wire.ProtocolVersion, res.ProtocolVersion)
	}
}

// initializeWith starts the backend once more and sends initialize with
// the given version.
func initializeWith(t *testing.T, ctx context.Context, h Harness, version int) wire.Message {
	t.Helper()
	probe := startProbe(t, h)
	reply, err := probe.Initialize(ctx, version)
	if err != nil {
		t.Fatalf("initialize with protocol version %d: %v", version, err)
	}
	return reply
}

// startProbe starts the backend on its own for the length of the case,
// skipping the case when the store is not reached through the protocol.
func startProbe(t *testing.T, h Harness) Probe {
	t.Helper()
	if h.Probe == nil {
		t.Skip("the store is not reached through the store protocol")
	}
	probe, err := h.Probe()
	if err != nil {
		t.Fatalf("start backend: %v", err)
	}
	t.Cleanup(func() { probe.Close() })
	return probe
}

// replyError is the error of a reply, or nil for a result.
func replyError(reply wire.Message) error {
	if reply.Error == nil {
		return nil
	}
	return reply.Error.ToError()
}

// replyResult decodes the result of a reply, or returns its error.
func replyResult(reply wire.Message, into any) error {
	if err := replyError(reply); err != nil {
		return err
	}
	return json.Unmarshal(reply.Result, into)
}

func describeReply(reply wire.Message) string {
	if reply.Error != nil {
		return fmt.Sprintf("error %d %q (data %+v)", reply.Error.Code, reply.Error.Message, reply.Error.Data)
	}
	return fmt.Sprintf("result %s", reply.Result)
}
