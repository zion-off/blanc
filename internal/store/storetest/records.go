package storetest

import (
	"context"
	"fmt"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

// testFeedRecords checks that every change carries the record as stored
// right after it, that a delete carries none, and that a batch reports
// each record it touched, in any order. Every field of the records it
// compares has a value, so a field a store leaves out of a change shows.
func testFeedRecords(t *testing.T, connect Connect) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	reader, writer := connect(t), connect(t)
	t.Cleanup(func() { reader.Close(); writer.Close() })

	sub, err := reader.Changes().Subscribe(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer sub.Close()
	watchSettled(t, reader, sub, domain.ChangeScope{AllLists: true})

	claude, mark := parseAuthor(t, "claude:abc"), parseAuthor(t, "mark:7")
	work := storedList(t, writer, fullList(t, writer, "Work", claude).ID)
	checkChange(t, next(t, sub), listChange(domain.OpCreated, work))
	home := storedList(t, writer, fullList(t, writer, "Home", claude).ID)
	checkChange(t, next(t, sub), listChange(domain.OpCreated, home))

	drafts := make([]domain.ItemInput, 3)
	for i, title := range []string{"one", "two", "three"} {
		drafts[i] = fullItem(t, title, claude, mark)
	}
	creation := createWritten(t, writer, work.ID, domain.PlaceBottom(), drafts...)
	created := creation.Items
	expectChanges(t, sub, writtenChanges(domain.OpCreated, creation)...)

	renamed := work
	renamed.Apply(domain.ListPatch{Name: ptr("Office")}, mark, epoch.Add(time.Hour))
	renamed.SetArchived(true, mark, epoch.Add(time.Hour))
	stored, err := writer.Lists().Update(ctx, renamed, work.UpdatedAt)
	if err != nil {
		t.Fatal(err)
	}
	checkChange(t, next(t, sub), listChange(domain.OpUpdated, stored))

	written := updateItems(t, writer,
		domain.ItemUpdate{Item: edit(t, created[0], epoch.Add(time.Hour), "first"), ReadAt: created[0].UpdatedAt},
		domain.ItemUpdate{Item: moveTo(created[1], home.ID, epoch.Add(time.Hour)), ReadAt: created[1].UpdatedAt},
	)
	expectChanges(t, sub, itemChange(domain.OpUpdated, written.Items[0], 0), itemChange(domain.OpUpdated, written.Items[1], work.ID))

	if err := writer.Items().Delete(ctx, []int64{created[2].ID}); err != nil {
		t.Fatal(err)
	}
	checkChange(t, next(t, sub), domain.Change{Entity: domain.EntityItem, Op: domain.OpDeleted, ListID: work.ID, Ref: strconv.FormatInt(created[2].ID, 10)})

	custom, _ := domain.NewStatus("someday", "Someday", domain.CategoryOpen)
	status, err := writer.Statuses().Create(ctx, custom)
	if err != nil {
		t.Fatal(err)
	}
	if status.Position == 0 {
		t.Errorf("a custom status was stored at position 0, before the built-ins: %+v", status)
	}
	checkChange(t, next(t, sub), domain.Change{Entity: domain.EntityStatus, Op: domain.OpCreated, Ref: status.Key, Status: &status})
	if err := writer.Statuses().Delete(ctx, status.Key); err != nil {
		t.Fatal(err)
	}
	checkChange(t, next(t, sub), domain.Change{Entity: domain.EntityStatus, Op: domain.OpDeleted, Ref: status.Key})
}

// fullList creates a list with an assignee and metadata, by author.
func fullList(t *testing.T, st app.Store, name string, by domain.Author) domain.List {
	t.Helper()
	l, err := domain.NewList(name, "sam", by, epoch)
	if err != nil {
		t.Fatal(err)
	}
	l.Meta = domain.Meta{"origin": name}
	if err := st.Lists().Create(context.Background(), &l); err != nil {
		t.Fatalf("create list %q: %v", name, err)
	}
	return l
}

// fullItem drafts an item with every field set, created by one author and
// last updated by another.
func fullItem(t *testing.T, title string, creator, updater domain.Author) domain.ItemInput {
	t.Helper()
	it, err := domain.NewItem(0, domain.ItemDraft{Title: title, Notes: "notes of " + title, Assignee: "sam", Status: domain.StatusInProgress, Meta: domain.Meta{"pr": title}}, creator, epoch)
	if err != nil {
		t.Fatal(err)
	}
	it.UpdatedBy = updater
	return it.Input()
}

func storedList(t *testing.T, st app.Store, id int64) domain.List {
	t.Helper()
	l, err := st.Lists().Get(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func listChange(op domain.Op, l domain.List) domain.Change {
	return domain.Change{Entity: domain.EntityList, Op: op, ListID: l.ID, Ref: strconv.FormatInt(l.ID, 10), List: &l}
}

func itemChange(op domain.Op, it domain.Item, previousListID int64) domain.Change {
	return domain.Change{Entity: domain.EntityItem, Op: op, ListID: it.ListID, Ref: strconv.FormatInt(it.ID, 10), PreviousListID: previousListID, Item: &it}
}

// writtenChanges is the changes of a batch write that created or updated
// its items in place: one per item with op, and an update per item
// respaced to make room.
func writtenChanges(op domain.Op, written domain.ItemsWritten) []domain.Change {
	changes := make([]domain.Change, 0, len(written.Items)+len(written.Respaced))
	for _, it := range written.Items {
		changes = append(changes, itemChange(op, it, 0))
	}
	for _, it := range written.Respaced {
		changes = append(changes, itemChange(domain.OpUpdated, it, 0))
	}
	return changes
}

// expectChanges waits for the given changes. The changes of different
// records may arrive in any order; those of one record arrive in the order
// given.
func expectChanges(t *testing.T, sub app.Subscription, want ...domain.Change) {
	t.Helper()
	type record struct {
		entity domain.Entity
		ref    string
	}
	pending := map[record][]domain.Change{}
	for _, c := range want {
		key := record{c.Entity, c.Ref}
		pending[key] = append(pending[key], c)
	}
	for range want {
		got := next(t, sub)
		key := record{got.Entity, got.Ref}
		queue := pending[key]
		if len(queue) == 0 {
			t.Fatalf("unexpected change %s", describeChange(got))
		}
		checkChange(t, got, queue[0])
		pending[key] = queue[1:]
	}
}

func checkChange(t *testing.T, got, want domain.Change) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("change = %s, want %s", describeChange(got), describeChange(want))
	}
}

func describeChange(c domain.Change) string {
	return fmt.Sprintf("{%s %s list_id=%d ref=%s previous_list_id=%d list=%+v item=%+v status=%+v}",
		c.Entity, c.Op, c.ListID, c.Ref, c.PreviousListID, deref(c.List), deref(c.Item), deref(c.Status))
}

func deref[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}
