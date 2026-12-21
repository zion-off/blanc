package sqlite_test

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

// Every field is set to a value other than its zero value, so a field the
// change log leaves out of a record shows up as a difference.
func TestChangeRecordsCarryEveryFieldAsStored(t *testing.T) {
	ctx := context.Background()
	st := openStore(t, filepath.Join(t.TempDir(), "blanc.db"))
	sub, err := st.Changes().Subscribe(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer sub.Close()
	sub.Watch(domain.ChangeScope{AllLists: true})
	agent, err := domain.ParseAuthor("agent:records")
	if err != nil {
		t.Fatal(err)
	}
	created := time.Date(2026, 1, 2, 3, 4, 5, 6000, time.UTC)
	edited := created.Add(time.Hour)

	status, err := st.Statuses().Create(ctx, domain.Status{Key: "review", Name: "In review", Category: domain.CategoryActive, Position: 7})
	if err != nil {
		t.Fatal(err)
	}
	list := domain.List{Name: "Work", Assignee: "ana", Archived: true, CreatedAt: created, UpdatedAt: created,
		Authorship: domain.Authorship{Meta: domain.Meta{"team": "core"}, CreatedBy: domain.UserAuthor, UpdatedBy: domain.UserAuthor}}
	if err := st.Lists().Create(ctx, &list); err != nil {
		t.Fatal(err)
	}
	renamed := list
	renamed.Name, renamed.UpdatedBy, renamed.UpdatedAt = "Work 2", agent, edited
	storedList, err := st.Lists().Update(ctx, renamed, list.UpdatedAt)
	if err != nil {
		t.Fatal(err)
	}
	item := domain.Item{ListID: list.ID, Title: "task", Notes: "notes", Status: status.Key, Assignee: "bo",
		CreatedAt: created, UpdatedAt: edited,
		Authorship: domain.Authorship{Meta: domain.Meta{"source": "import"}, CreatedBy: domain.UserAuthor, UpdatedBy: agent}}
	written, err := st.Items().Create(ctx, list.ID, domain.PlaceBottom(), []domain.Item{item})
	if err != nil {
		t.Fatal(err)
	}

	want := []domain.Change{
		{Entity: domain.EntityStatus, Op: domain.OpCreated, Ref: status.Key, Status: &status},
		{Entity: domain.EntityList, Op: domain.OpCreated, ListID: list.ID, Ref: "1", List: &list},
		{Entity: domain.EntityList, Op: domain.OpUpdated, ListID: list.ID, Ref: "1", List: &storedList},
		{Entity: domain.EntityItem, Op: domain.OpCreated, ListID: list.ID, Ref: "1", Item: &written.Items[0]},
	}
	for _, w := range want {
		if got := nextChange(t, sub); !reflect.DeepEqual(got, w) {
			t.Errorf("change\n got %+v\nwant %+v", describe(got), describe(w))
		}
	}
}

// describe shows the record a change points to rather than its address.
func describe(c domain.Change) any {
	return struct {
		Change domain.Change
		Record any
	}{c, record(c)}
}

func record(c domain.Change) any {
	switch {
	case c.List != nil:
		return *c.List
	case c.Item != nil:
		return *c.Item
	case c.Status != nil:
		return *c.Status
	}
	return nil
}

func nextChange(t *testing.T, sub app.Subscription) domain.Change {
	t.Helper()
	select {
	case c, ok := <-sub.Changes():
		if !ok {
			t.Fatal("feed closed")
		}
		return c
	case <-time.After(10 * time.Second):
		t.Fatal("no change delivered")
	}
	return domain.Change{}
}
