package storetest

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

const day = 24 * time.Hour

// listAt creates a list named name, created and last updated at, after
// change has had its say, and returns it as stored.
func listAt(t *testing.T, st app.Store, name string, at time.Time, change ...func(*domain.List)) domain.List {
	t.Helper()
	l, err := domain.NewList(name, "", domain.UserAuthor, at)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range change {
		c(&l)
	}
	if err := st.Lists().Create(context.Background(), &l); err != nil {
		t.Fatalf("create list %q: %v", name, err)
	}
	return storedList(t, st, l.ID)
}

func withoutAutoArchive(l *domain.List) { l.AutoArchive = false }

func withoutAutoDelete(l *domain.List) { l.AutoDelete = false }

// itemAt creates an item in the list listID, created and last updated at.
func itemAt(t *testing.T, st app.Store, listID int64, title string, at time.Time) domain.Item {
	t.Helper()
	it, err := domain.NewItem(0, domain.ItemDraft{Title: title}, domain.UserAuthor, at)
	if err != nil {
		t.Fatal(err)
	}
	return createItems(t, st, listID, domain.PlaceBottom(), it.Input())[0]
}

// writeList writes l, as change leaves it at the time at, over the list as
// stored, and returns the list as stored after the write.
func writeList(t *testing.T, st app.Store, l domain.List, at time.Time, change func(*domain.List, time.Time)) domain.List {
	t.Helper()
	held := l
	change(&held, at)
	stored, err := st.Lists().Update(context.Background(), held, l.UpdatedAt)
	if err != nil {
		t.Fatalf("update list %d: %v", l.ID, err)
	}
	return stored
}

func archive(l *domain.List, at time.Time) { l.SetArchived(true, domain.UserAuthor, at) }

func unarchive(l *domain.List, at time.Time) { l.SetArchived(false, domain.UserAuthor, at) }

func rename(name string) func(*domain.List, time.Time) {
	return func(l *domain.List, at time.Time) {
		l.Apply(domain.ListPatch{Name: &name}, domain.UserAuthor, at)
	}
}

// archivedListAt creates a list and archives it at the time at.
func archivedListAt(t *testing.T, st app.Store, name string, at time.Time, change ...func(*domain.List)) domain.List {
	t.Helper()
	return writeList(t, st, listAt(t, st, name, epoch, change...), at, archive)
}

func sweepLists(t *testing.T, st app.Store, s domain.Sweep) domain.SweepResult {
	t.Helper()
	swept, err := st.Retention().Sweep(context.Background(), s)
	if err != nil {
		t.Fatalf("sweep %+v: %v", s, err)
	}
	return swept
}

func expectActivity(t *testing.T, what string, l domain.List, want time.Time) {
	t.Helper()
	if !l.ActivityAt.Equal(want) {
		t.Errorf("%s: activity_at of list %q = %v, want %v", what, l.Name, l.ActivityAt, want)
	}
}

// expectUnchanged reports a list that is no longer stored as it was.
func expectUnchanged(t *testing.T, st app.Store, what string, was domain.List) {
	t.Helper()
	if got := storedList(t, st, was.ID); !reflect.DeepEqual(got, was) {
		t.Errorf("%s: list is %+v, want it unchanged: %+v", what, got, was)
	}
}
