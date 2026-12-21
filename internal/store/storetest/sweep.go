package storetest

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

// testSweepArchive checks that a sweep archives exactly the lists that are
// not archived, have auto_archive and were last active before the cut-off,
// stamps each with the sweep's time and author, and returns their ids in
// order. Times compare as instants, even within one second.
func testSweepArchive(t *testing.T, connect Connect) {
	st := connect(t)
	t.Cleanup(func() { st.Close() })
	cutoff := epoch.Add(5 * day)

	idle := listAt(t, st, "Idle", epoch)
	busy := listAt(t, st, "Busy", epoch)
	itemAt(t, st, busy.ID, "recent", epoch.Add(10*day))
	busy = storedList(t, st, busy.ID)
	exempt := listAt(t, st, "Exempt", epoch, withoutAutoArchive)
	archived := archivedListAt(t, st, "Archived", epoch.Add(time.Hour))
	edge := listAt(t, st, "Edge", cutoff)
	later := listAt(t, st, "Idle too", epoch.Add(day))

	sweeper := parseAuthor(t, "blanc:retention")
	now := epoch.Add(20 * day)
	swept := sweepLists(t, st, domain.Sweep{Now: now, By: sweeper, ArchiveIdleBefore: cutoff})
	if want := []int64{idle.ID, later.ID}; !slices.Equal(swept.Archived, want) || len(swept.Deleted) != 0 {
		t.Fatalf("sweep = %+v, want lists %v archived, in id order, and none deleted", swept, want)
	}
	for _, l := range []domain.List{idle, later} {
		got := storedList(t, st, l.ID)
		if !got.Archived || !got.ArchivedAt.Equal(now) || !got.UpdatedAt.Equal(now) || got.UpdatedBy != sweeper || !got.ActivityAt.Equal(now) {
			t.Errorf("list %q after the sweep = %+v, want it archived with archived_at, updated_at and activity_at %v and updated_by %v", l.Name, got, now, sweeper)
		}
		if got.Name != l.Name || got.CreatedBy != l.CreatedBy || !got.CreatedAt.Equal(l.CreatedAt) || !got.AutoArchive || !got.AutoDelete {
			t.Errorf("list %q after the sweep = %+v, want its other fields kept from %+v", l.Name, got, l)
		}
	}
	expectUnchanged(t, st, "a list active after the cut-off", busy)
	expectUnchanged(t, st, "a list without auto_archive", exempt)
	expectUnchanged(t, st, "a list already archived", archived)
	expectUnchanged(t, st, "a list last active at the cut-off itself", edge)

	if again := sweepLists(t, st, domain.Sweep{Now: now.Add(time.Hour), By: sweeper, ArchiveIdleBefore: cutoff}); len(again.Archived) != 0 || len(again.Deleted) != 0 {
		t.Errorf("a second sweep = %+v, want nothing left to do", again)
	}

	quiet := listAt(t, st, "Quiet", epoch)
	if swept := sweepLists(t, st, domain.Sweep{Now: now, By: sweeper, ArchiveIdleBefore: epoch.Add(sameSecond)}); !slices.Equal(swept.Archived, []int64{quiet.ID}) {
		t.Errorf("a sweep with a cut-off later in the same second = %+v, want list %d archived", swept, quiet.ID)
	}
}

// testSweepDelete checks that a sweep deletes exactly the archived lists
// with auto_delete that were archived before the cut-off, with their
// items, and returns their ids in order.
func testSweepDelete(t *testing.T, connect Connect) {
	ctx := context.Background()
	st := connect(t)
	t.Cleanup(func() { st.Close() })

	old := archivedListAt(t, st, "Old", epoch.Add(day))
	task := itemAt(t, st, old.ID, "task", epoch)
	older := archivedListAt(t, st, "Older", epoch.Add(time.Hour))
	edge := archivedListAt(t, st, "Edge", epoch.Add(5*day))
	cutoff := edge.ArchivedAt
	recent := archivedListAt(t, st, "Recent", epoch.Add(10*day))
	kept := archivedListAt(t, st, "Kept", epoch.Add(day), withoutAutoDelete)
	active := listAt(t, st, "Active", epoch)
	restored := writeList(t, st, archivedListAt(t, st, "Restored", epoch.Add(day)), epoch.Add(2*day), unarchive)
	old = storedList(t, st, old.ID)

	swept := sweepLists(t, st, domain.Sweep{Now: epoch.Add(40 * day), By: domain.UserAuthor, DeleteArchivedBefore: cutoff})
	if want := []int64{old.ID, older.ID}; !slices.Equal(swept.Deleted, want) || len(swept.Archived) != 0 {
		t.Fatalf("sweep = %+v, want lists %v deleted, in id order, and none archived", swept, want)
	}
	for _, l := range []domain.List{old, older} {
		if _, err := st.Lists().Get(ctx, l.ID); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("list %q after the sweep: %v, want not_found", l.Name, err)
		}
	}
	if items, err := st.Items().Get(ctx, []int64{task.ID}); err != nil || len(items) != 0 {
		t.Errorf("the item of a deleted list = %+v, %v; want it deleted with its list", items, err)
	}
	expectUnchanged(t, st, "a list archived at the cut-off itself", edge)
	expectUnchanged(t, st, "a list archived after the cut-off", recent)
	expectUnchanged(t, st, "a list without auto_delete", kept)
	expectUnchanged(t, st, "a list that is not archived", active)
	expectUnchanged(t, st, "a list that was archived and then unarchived", restored)
}

// testSweepCutoffs checks that a cut-off left out turns its rule off, that
// a sweep with both deletes before it archives, so a list it archives
// stays, and that a sweep without its time or author is invalid.
func testSweepCutoffs(t *testing.T, connect Connect) {
	ctx := context.Background()
	st := connect(t)
	t.Cleanup(func() { st.Close() })
	idle := listAt(t, st, "Idle", epoch)
	old := archivedListAt(t, st, "Old", epoch.Add(time.Hour))
	now := epoch.Add(50 * day)

	for what, s := range map[string]domain.Sweep{
		"a sweep without now": {By: domain.UserAuthor, ArchiveIdleBefore: now, DeleteArchivedBefore: now},
		"a sweep without by":  {Now: now, ArchiveIdleBefore: now, DeleteArchivedBefore: now},
	} {
		_, err := st.Retention().Sweep(ctx, s)
		expectRequestError(t, what, err, domain.ErrInvalid)
	}
	if swept := sweepLists(t, st, domain.Sweep{Now: now, By: domain.UserAuthor}); len(swept.Archived) != 0 || len(swept.Deleted) != 0 {
		t.Errorf("a sweep without cut-offs = %+v, want nothing done", swept)
	}
	expectUnchanged(t, st, "a sweep that did nothing", idle)
	expectUnchanged(t, st, "a sweep that did nothing", old)

	swept := sweepLists(t, st, domain.Sweep{Now: now, By: domain.UserAuthor, ArchiveIdleBefore: now, DeleteArchivedBefore: now.Add(day)})
	if !slices.Equal(swept.Deleted, []int64{old.ID}) || !slices.Equal(swept.Archived, []int64{idle.ID}) {
		t.Errorf("a sweep with both cut-offs = %+v, want list %d deleted and list %d archived but not deleted", swept, old.ID, idle.ID)
	}
	if got := storedList(t, st, idle.ID); !got.Archived {
		t.Errorf("list archived by a sweep with both cut-offs = %+v, want it archived and kept", got)
	}
}

// testSweepFeed checks that each list a sweep archives or deletes reaches
// a subscriber on another connection as a change: the archived list with
// its stored record, the deleted one as deleted.
func testSweepFeed(t *testing.T, connect Connect) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	reader, writer := connect(t), connect(t)
	t.Cleanup(func() { reader.Close(); writer.Close() })
	idle := listAt(t, writer, "Idle", epoch)
	old := archivedListAt(t, writer, "Old", epoch.Add(time.Hour))
	task := itemAt(t, writer, old.ID, "task", epoch)

	sub, err := reader.Changes().Subscribe(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer sub.Close()
	watchSettled(t, reader, sub, domain.ChangeScope{AllLists: true})

	now := epoch.Add(50 * day)
	sweepLists(t, writer, domain.Sweep{Now: now, By: domain.UserAuthor, ArchiveIdleBefore: now, DeleteArchivedBefore: now})
	archived := storedList(t, writer, idle.ID)
	pending := map[string]domain.Change{
		"archived": listChange(domain.OpUpdated, archived),
		"deleted":  {Entity: domain.EntityList, Op: domain.OpDeleted, ListID: old.ID, Ref: strconv.FormatInt(old.ID, 10)},
	}
	for len(pending) > 0 {
		c := next(t, sub)
		switch {
		case c.Entity == domain.EntityItem && c.Op == domain.OpDeleted && c.Ref == itemRef(task):
			continue
		case c.Entity == domain.EntityList && c.Op == domain.OpUpdated:
			checkChange(t, c, pending["archived"])
			delete(pending, "archived")
		case c.Entity == domain.EntityList && c.Op == domain.OpDeleted:
			checkChange(t, c, pending["deleted"])
			delete(pending, "deleted")
		default:
			t.Fatalf("unexpected change %s after a sweep", describeChange(c))
		}
	}
}

// testSweepConcurrent sweeps from two connections at once: since a sweep
// is one atomic step, each list is archived or deleted by exactly one of
// them.
func testSweepConcurrent(t *testing.T, connect Connect) {
	const lists = 8
	first, second := connect(t), connect(t)
	t.Cleanup(func() { first.Close(); second.Close() })
	var idle, old []int64
	for i := range lists {
		idle = append(idle, listAt(t, first, "Idle "+strconv.Itoa(i), epoch).ID)
		old = append(old, archivedListAt(t, first, "Old "+strconv.Itoa(i), epoch.Add(time.Hour)).ID)
	}

	now := epoch.Add(50 * day)
	s := domain.Sweep{Now: now, By: domain.UserAuthor, ArchiveIdleBefore: now, DeleteArchivedBefore: now}
	results := make([]domain.SweepResult, 2)
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i, st := range []app.Store{first, second} {
		wg.Go(func() { results[i], errs[i] = st.Retention().Sweep(context.Background(), s) })
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("sweep %d: %v", i, err)
		}
	}
	expectOnce(t, "archived", idle, results[0].Archived, results[1].Archived)
	expectOnce(t, "deleted", old, results[0].Deleted, results[1].Deleted)
}

// expectOnce reports ids that two sweeps did not report exactly once
// between them.
func expectOnce(t *testing.T, what string, want, a, b []int64) {
	t.Helper()
	got := slices.Concat(a, b)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("two sweeps at once %s %v and %v, want each of %v exactly once", what, a, b, want)
	}
}
