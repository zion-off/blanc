package storetest

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

// testFeedRules checks the scope rules of a subscription: it starts with
// an empty scope, list and status changes reach it whatever its scope, it
// hears the changes of its own connection, a move is exactly one change,
// and a deleted list is reported as deleted.
func testFeedRules(t *testing.T, connect Connect) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	st := connect(t)
	t.Cleanup(func() { st.Close() })
	from := newList(t, st, "From")
	to := newList(t, st, "To")
	other := newList(t, st, "Other")

	sub, err := st.Changes().Subscribe(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer sub.Close()
	newItem(t, st, from.ID, "before any watch", domain.StatusTodo)
	marker := newList(t, st, "Marker")
	if c := nextOf(t, sub, domain.EntityList); c.Op != domain.OpCreated || c.Ref != strconv.FormatInt(marker.ID, 10) {
		t.Fatalf("first change = %s, want the list created: a new subscription has an empty scope, and list changes reach it", describeChange(c))
	}
	sub.Watch(domain.ChangeScope{ListIDs: []int64{from.ID}})
	traveller := newItem(t, st, from.ID, "traveller", domain.StatusTodo)
	if c := next(t, sub); c.Op != domain.OpCreated || c.Ref != itemRef(traveller) {
		t.Fatalf("change = %s, want the item created after the watch: a subscription hears the writes of its own connection", describeChange(c))
	}

	custom, _ := domain.NewStatus("someday", "Someday", domain.CategoryOpen)
	if _, err := st.Statuses().Create(ctx, custom); err != nil {
		t.Fatal(err)
	}
	if c := next(t, sub); c.Entity != domain.EntityStatus || c.Op != domain.OpCreated {
		t.Errorf("change = %s, want the status created, whatever the scope", describeChange(c))
	}

	moved := updateItems(t, st, domain.ItemUpdate{Item: moveTo(traveller, to.ID, epoch.Add(time.Hour)), ReadAt: traveller.UpdatedAt}).Items[0]
	newItem(t, st, other.ID, "outside the scope", domain.StatusTodo)
	if err := st.Lists().Delete(ctx, other.ID); err != nil {
		t.Fatal(err)
	}
	checkChange(t, next(t, sub), itemChange(domain.OpUpdated, moved, from.ID))
	if c := nextOf(t, sub, domain.EntityList); c.Op != domain.OpDeleted || c.Ref != strconv.FormatInt(other.ID, 10) {
		t.Errorf("change after a move and a list delete = %s, want the list deleted and no second change of the move", describeChange(c))
	}
}

// testWatchOrder checks that a subscription and a watch take effect before
// the store serves a request sent after them on the same connection: once
// a read sent right after the watch has answered, a write from another
// connection must reach the subscriber. Over the protocol the host sends
// the subscribe, the watch and the read without waiting for the subscribe's
// answer.
func testWatchOrder(t *testing.T, connect Connect) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	reader, writer := connect(t), connect(t)
	t.Cleanup(func() { reader.Close(); writer.Close() })
	work := newList(t, writer, "Work")

	sub, err := reader.Changes().Subscribe(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer sub.Close()
	sub.Watch(domain.ChangeScope{ListIDs: []int64{work.ID}})
	if _, err := reader.Lists().Get(ctx, work.ID); err != nil {
		t.Fatal(err)
	}
	created := newItem(t, writer, work.ID, "after the read", domain.StatusTodo)
	if c := next(t, sub); c.Entity != domain.EntityItem || c.Ref != itemRef(created) {
		t.Errorf("change = %s, want the item created after the read that followed the watch", describeChange(c))
	}
}

// watchSettled watches scope on sub and then reads from st, the store sub
// belongs to. A store applies a subscription and a watch before it serves
// the requests sent after them on the same connection, and orders nothing
// across connections, so a case writes from another connection only once
// this read has answered.
func watchSettled(t *testing.T, st app.Store, sub app.Subscription, scope domain.ChangeScope) {
	t.Helper()
	sub.Watch(scope)
	if _, err := st.Statuses().All(context.Background()); err != nil {
		t.Fatalf("read after the watch: %v", err)
	}
}

// nextOf returns the next change of the given entity, failing on an item
// change on the way, since the case expects none.
func nextOf(t *testing.T, sub app.Subscription, entity domain.Entity) domain.Change {
	t.Helper()
	for {
		c := next(t, sub)
		if c.Entity == entity {
			return c
		}
		if c.Entity == domain.EntityItem {
			t.Errorf("unexpected change %s", describeChange(c))
		}
	}
}

func itemRef(it domain.Item) string { return strconv.FormatInt(it.ID, 10) }
