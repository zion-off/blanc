package storetest

import (
	"context"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store/external/wire"
)

// farFuture is later than any store's clock, so a delete, which counts at
// the store's clock, cannot raise an activity_at that is already there.
var farFuture = time.Date(2200, 1, 1, 0, 0, 0, 0, time.UTC)

// sameSecond is a step within one second, so its time has a fraction that
// the whole second before it lacks: compared as text, ...:05.5Z sorts
// before ...:05Z, so a store that compares times as text gets it wrong.
const sameSecond = 500 * time.Millisecond

// testActivity checks activity_at: created_at at first, then raised by
// list updates and by item creates, updates, moves (in both lists) and
// deletes, never lowered, and never reported as a change by itself. A
// delete counts at the store's clock, which the case takes to be later
// than its epoch. Times compare as instants, even within one second.
func testActivity(t *testing.T, connect Connect) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	st := connect(t)
	t.Cleanup(func() { st.Close() })
	sub, err := st.Changes().Subscribe(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer sub.Close()

	work, home := listAt(t, st, "Work", epoch), listAt(t, st, "Home", epoch)
	expectActivity(t, "a new list", work, epoch)
	for _, l := range []domain.List{work, home} {
		if c := nextOf(t, sub, domain.EntityList); c.Op != domain.OpCreated || c.Ref != strconv.FormatInt(l.ID, 10) {
			t.Fatalf("change = %s, want list %d created", describeChange(c), l.ID)
		}
	}

	task := itemAt(t, st, work.ID, "task", epoch.Add(time.Hour))
	expectActivity(t, "after an item was created", storedList(t, st, work.ID), epoch.Add(time.Hour))
	task = updateItems(t, st, domain.ItemUpdate{Item: edit(t, task, epoch.Add(2*time.Hour), "edited"), ReadAt: task.UpdatedAt}).Items[0]
	expectActivity(t, "after an item was updated", storedList(t, st, work.ID), task.UpdatedAt)

	renamed := writeList(t, st, storedList(t, st, work.ID), epoch.Add(3*time.Hour), rename("Office"))
	expectActivity(t, "the record a list update returns", renamed, renamed.UpdatedAt)
	expectListChange(t, sub, domain.OpUpdated, renamed, "the renamed list, and no change for the activity raised before it")

	moved := updateItems(t, st, domain.ItemUpdate{Item: moveTo(task, home.ID, epoch.Add(4*time.Hour)), ReadAt: task.UpdatedAt}).Items[0]
	expectActivity(t, "the list an item left", storedList(t, st, work.ID), moved.UpdatedAt)
	expectActivity(t, "the list an item moved to", storedList(t, st, home.ID), moved.UpdatedAt)

	itemAt(t, st, work.ID, "older", epoch)
	expectActivity(t, "after an item older than the last activity was created", storedList(t, st, work.ID), moved.UpdatedAt)
	behind := writeList(t, st, storedList(t, st, work.ID), epoch.Add(3*time.Hour+time.Minute), rename("Work"))
	expectActivity(t, "a list update older than the last activity", behind, moved.UpdatedAt)
	expectListChange(t, sub, domain.OpUpdated, behind, "the list renamed back, and no change for the activity raised by items")

	doomed := itemAt(t, st, work.ID, "doomed", epoch)
	if err := st.Items().Delete(ctx, []int64{doomed.ID}); err != nil {
		t.Fatal(err)
	}
	if got := storedList(t, st, work.ID); !got.ActivityAt.After(moved.UpdatedAt) {
		t.Errorf("activity_at after an item was deleted = %v, want the store's clock, later than %v", got.ActivityAt, moved.UpdatedAt)
	}
	itemAt(t, st, home.ID, "far ahead", farFuture)
	gone := itemAt(t, st, home.ID, "gone", epoch)
	if err := st.Items().Delete(ctx, []int64{gone.ID}); err != nil {
		t.Fatal(err)
	}
	expectActivity(t, "a delete while the last activity is ahead of the store's clock", storedList(t, st, home.ID), farFuture)

	marker := writeList(t, st, storedList(t, st, home.ID), epoch.Add(5*time.Hour), rename("House"))
	expectListChange(t, sub, domain.OpUpdated, marker, "the renamed list, and no change for the activity raised by deletes")

	quick := listAt(t, st, "Quick", epoch)
	soon := itemAt(t, st, quick.ID, "soon", epoch.Add(sameSecond))
	expectActivity(t, "an item written later in the same second", storedList(t, st, quick.ID), soon.UpdatedAt)
}

// expectListChange waits for the next list change, which must carry l.
func expectListChange(t *testing.T, sub app.Subscription, op domain.Op, l domain.List, what string) {
	t.Helper()
	c := nextOf(t, sub, domain.EntityList)
	if c.Op != op || c.List == nil || !reflect.DeepEqual(*c.List, l) {
		t.Errorf("change = %s, want %s: list %s as stored", describeChange(c), what, op)
	}
}

// testArchivedAt checks archived_at: set to the updated_at of the write
// that archives a list, kept while it stays archived, cleared when it is
// unarchived, and, like activity_at, ignored when a write sends it.
func testArchivedAt(t *testing.T, connect Connect) {
	st := connect(t)
	t.Cleanup(func() { st.Close() })

	work := listAt(t, st, "Work", epoch)
	if !work.ArchivedAt.IsZero() {
		t.Errorf("a new list has archived_at %v, want none", work.ArchivedAt)
	}
	archived := writeList(t, st, work, epoch.Add(time.Hour), archive)
	if !archived.ArchivedAt.Equal(archived.UpdatedAt) {
		t.Errorf("archived_at = %v, want the updated_at of the archiving write, %v", archived.ArchivedAt, archived.UpdatedAt)
	}
	renamed := writeList(t, st, archived, epoch.Add(2*time.Hour), rename("Office"))
	if !renamed.ArchivedAt.Equal(archived.ArchivedAt) {
		t.Errorf("archived_at after a rename = %v, want it kept at %v", renamed.ArchivedAt, archived.ArchivedAt)
	}
	restored := writeList(t, st, renamed, epoch.Add(3*time.Hour), unarchive)
	if !restored.ArchivedAt.IsZero() {
		t.Errorf("archived_at after unarchiving = %v, want none", restored.ArchivedAt)
	}
	again := writeList(t, st, restored, epoch.Add(4*time.Hour), archive)
	if !again.ArchivedAt.Equal(again.UpdatedAt) {
		t.Errorf("archived_at after archiving again = %v, want %v", again.ArchivedAt, again.UpdatedAt)
	}
	if got := storedList(t, st, work.ID); !reflect.DeepEqual(got, again) {
		t.Errorf("read = %+v, want the list the update returned, %+v", got, again)
	}

	born := listAt(t, st, "Born archived", epoch, func(l *domain.List) { l.Archived = true })
	if !born.ArchivedAt.Equal(born.UpdatedAt) {
		t.Errorf("a list created archived has archived_at %v, want its updated_at %v", born.ArchivedAt, born.UpdatedAt)
	}

	forged := listAt(t, st, "Forged", epoch, func(l *domain.List) {
		l.ArchivedAt, l.ActivityAt = epoch.Add(day), epoch.Add(-day)
	})
	if !forged.ArchivedAt.IsZero() || !forged.ActivityAt.Equal(epoch) {
		t.Errorf("a create that sends archived_at and activity_at stored %+v, want them ignored", forged)
	}
	forgedUpdate := writeList(t, st, forged, epoch.Add(time.Hour), func(l *domain.List, at time.Time) {
		rename("Forged again")(l, at)
		l.ArchivedAt, l.ActivityAt = epoch.Add(day), epoch.Add(-day)
	})
	if !forgedUpdate.ArchivedAt.IsZero() || !forgedUpdate.ActivityAt.Equal(forgedUpdate.UpdatedAt) {
		t.Errorf("an update that sends archived_at and activity_at stored %+v, want them ignored", forgedUpdate)
	}
}

// testRetentionSwitches checks auto_archive and auto_delete: on for a new
// list, stored as a create or an update sends them, and returned by every
// read and change. Through the protocol a write that leaves them out turns
// them on.
func testRetentionSwitches(t *testing.T, connect Connect) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	st := connect(t)
	t.Cleanup(func() { st.Close() })
	sub, err := st.Changes().Subscribe(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer sub.Close()

	work := listAt(t, st, "Work", epoch)
	expectListChange(t, sub, domain.OpCreated, work, "the list created with both switches on")
	if !work.AutoArchive || !work.AutoDelete {
		t.Errorf("a new list = %+v, want auto_archive and auto_delete on", work)
	}
	kept := listAt(t, st, "Kept", epoch, withoutAutoArchive)
	expectListChange(t, sub, domain.OpCreated, kept, "the list created without auto_archive")
	if kept.AutoArchive || !kept.AutoDelete {
		t.Errorf("a list created without auto_archive = %+v", kept)
	}
	switched := writeList(t, st, work, epoch.Add(time.Hour), func(l *domain.List, at time.Time) {
		l.Apply(domain.ListPatch{AutoArchive: ptr(false), AutoDelete: ptr(false)}, domain.UserAuthor, at)
	})
	expectListChange(t, sub, domain.OpUpdated, switched, "the list with both switches turned off")
	if switched.AutoArchive || switched.AutoDelete {
		t.Errorf("a list updated with both switches off = %+v", switched)
	}
	back := writeList(t, st, kept, epoch.Add(time.Hour), func(l *domain.List, at time.Time) {
		l.Apply(domain.ListPatch{AutoArchive: ptr(true)}, domain.UserAuthor, at)
	})
	expectListChange(t, sub, domain.OpUpdated, back, "the list with auto_archive turned back on")
	if !back.AutoArchive || !back.AutoDelete {
		t.Errorf("a list updated with auto_archive back on = %+v", back)
	}

	all, err := st.Lists().All(ctx)
	if err != nil || !reflect.DeepEqual(all, []domain.List{switched, back}) {
		t.Errorf("lists.all = %+v, %v; want %+v", all, err, []domain.List{switched, back})
	}
	summaries, err := st.Lists().Summaries(ctx)
	if err != nil || len(summaries) != 2 || !reflect.DeepEqual(summaries[0].List, switched) || !reflect.DeepEqual(summaries[1].List, back) {
		t.Errorf("lists.summaries = %+v, %v; want the lists as stored", summaries, err)
	}

	t.Run("left out", func(t *testing.T) { testSwitchesLeftOut(t, st, switched) })
}

// testSwitchesLeftOut sends list writes without auto_archive and
// auto_delete, which blanc's own client never does.
func testSwitchesLeftOut(t *testing.T, st app.Store, held domain.List) {
	raw, isRaw := st.(rawCaller)
	if !isRaw {
		t.Skip("the store does not expose raw protocol calls")
	}
	ctx := context.Background()
	list := map[string]any{"id": 0, "name": "Bare", "assignee": "", "archived": false, "meta": map[string]string{},
		"created_by": "user", "updated_by": "user", "created_at": epoch, "updated_at": epoch}
	var created wire.ListResult
	if err := raw.Call(ctx, wire.MethodListsCreate, map[string]any{"list": list}, &created); err != nil {
		t.Fatal(err)
	}
	if got := created.List.ToDomain(); !got.AutoArchive || !got.AutoDelete {
		t.Errorf("lists.create without the switches stored %+v, want both on", got)
	}
	list["id"], list["name"], list["updated_at"] = held.ID, held.Name, held.UpdatedAt.Add(time.Hour)
	var updated wire.ListResult
	if err := raw.Call(ctx, wire.MethodListsUpdate, map[string]any{"list": list, "expected_updated_at": held.UpdatedAt}, &updated); err != nil {
		t.Fatal(err)
	}
	if got := updated.List.ToDomain(); !got.AutoArchive || !got.AutoDelete {
		t.Errorf("lists.update without the switches stored %+v, want both on", got)
	}
}
