package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

var now = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func TestNewList(t *testing.T) {
	l, err := domain.NewList("  Groceries ", " sam ", domain.UserAuthor, now)
	if err != nil || l.Name != "Groceries" || l.Assignee != "sam" || !l.UpdatedAt.Equal(now) {
		t.Fatalf("NewList = %+v, %v", l, err)
	}
	for _, bad := range []string{"", "  ", "42", "a\nb", strings.Repeat("x", domain.MaxNameLen+1)} {
		if _, err := domain.NewList(bad, "", domain.UserAuthor, now); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("NewList(%q): got %v, want ErrInvalid", bad, err)
		}
	}
}

func TestIsDigits(t *testing.T) {
	for s, want := range map[string]bool{"1": true, "001": true, "": false, "+1": false, "-3": false, "1e0": false, " 1": false, "\uff11": false} {
		if got := domain.IsDigits(s); got != want {
			t.Errorf("IsDigits(%q) = %v, want %v", s, got, want)
		}
	}
}

func TestParseAssignee(t *testing.T) {
	for raw, want := range map[string]string{"": "", "  claude:abc ": "claude:abc", strings.Repeat("a", 100): strings.Repeat("a", 100)} {
		if got, err := domain.ParseAssignee(raw); err != nil || got != want {
			t.Errorf("ParseAssignee(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	for _, raw := range []string{"a\nb", "a\rb", strings.Repeat("é", 101)} {
		if _, err := domain.ParseAssignee(raw); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("ParseAssignee(%q) = %v, want invalid", raw, err)
		}
	}
}

func TestListApply_IsAtomic(t *testing.T) {
	l, _ := domain.NewList("Work", "sam", domain.UserAuthor, now)
	badName, goodAssignee := "", "alex"
	if err := l.Apply(domain.ListPatch{Name: &badName, Assignee: &goodAssignee}, domain.UserAuthor, now.Add(time.Hour)); err == nil {
		t.Fatal("expected error")
	}
	if l.Assignee != "sam" || !l.UpdatedAt.Equal(now) {
		t.Errorf("failed patch mutated the list: %+v", l)
	}
}

func TestListSetArchived(t *testing.T) {
	l, _ := domain.NewList("Work", "", domain.UserAuthor, now)
	later := now.Add(time.Hour)
	l.SetArchived(true, domain.UserAuthor, later)
	if !l.Archived || l.UpdatedAt.Before(later) {
		t.Errorf("SetArchived(true) = %+v", l)
	}
	l.SetArchived(false, domain.UserAuthor, later.Add(time.Hour))
	if l.Archived {
		t.Errorf("SetArchived(false) left the list archived: %+v", l)
	}
}

func TestChangesAlwaysAdvanceUpdatedAt(t *testing.T) {
	l, _ := domain.NewList("Work", "", domain.UserAuthor, now)
	it, _ := domain.NewItem(1, domain.ItemDraft{Title: "task"}, domain.UserAuthor, now)
	if !l.UpdatedAt.Equal(l.CreatedAt) || !it.UpdatedAt.Equal(it.CreatedAt) {
		t.Fatalf("a new record must have UpdatedAt == CreatedAt: %+v, %+v", l, it)
	}
	name, title := "Home", "renamed"
	changes := map[string]struct {
		stamp  func() time.Time
		change func(at time.Time)
	}{
		"list apply":   {func() time.Time { return l.UpdatedAt }, func(at time.Time) { l.Apply(domain.ListPatch{Name: &name}, domain.UserAuthor, at) }},
		"list archive": {func() time.Time { return l.UpdatedAt }, func(at time.Time) { l.SetArchived(!l.Archived, domain.UserAuthor, at) }},
		"item apply":   {func() time.Time { return it.UpdatedAt }, func(at time.Time) { it.Apply(domain.ItemPatch{Title: &title}, domain.UserAuthor, at) }},
		"item move":    {func() time.Time { return it.UpdatedAt }, func(at time.Time) { it.MoveTo(2, domain.UserAuthor, at) }},
	}
	clocks := map[string]time.Time{
		"same instant":    now,
		"earlier clock":   now.Add(-time.Hour),
		"sub-microsecond": now.Add(999 * time.Nanosecond),
		"later clock":     now.Add(time.Minute),
	}
	for name, c := range changes {
		for clock, at := range clocks {
			before := c.stamp()
			c.change(at)
			after := c.stamp()
			if !after.After(before) || after.Sub(before) < time.Microsecond {
				t.Errorf("%s with %s: UpdatedAt %v -> %v, want an advance of at least 1µs", name, clock, before, after)
			}
			if !after.Equal(time.UnixMicro(after.UnixMicro()).In(after.Location())) {
				t.Errorf("%s with %s: UpdatedAt %v does not survive a microsecond round trip", name, clock, after)
			}
		}
	}
	if it.ListID != 2 {
		t.Errorf("MoveTo did not set the list: %+v", it)
	}
}

func TestPartitionArchived(t *testing.T) {
	a := domain.ListSummary{List: domain.List{ID: 1}}
	b := domain.ListSummary{List: domain.List{ID: 2, Archived: true}}
	c := domain.ListSummary{List: domain.List{ID: 3}}
	active, archived := domain.PartitionArchived([]domain.ListSummary{a, b, c})
	if len(active) != 2 || active[0].ID != 1 || active[1].ID != 3 || len(archived) != 1 || archived[0].ID != 2 {
		t.Errorf("PartitionArchived = %+v, %+v", active, archived)
	}
}

func TestListSummaryCountByCategory(t *testing.T) {
	categories := map[string]domain.Category{"todo": domain.CategoryOpen, "doing": domain.CategoryActive, "done": domain.CategoryClosed, "dropped": domain.CategoryClosed}
	items := []domain.Item{{Status: "todo"}, {Status: "doing"}, {Status: "done"}, {Status: "dropped"}, {Status: "unknown"}}
	stale := domain.ListSummary{List: domain.List{ID: 7}, Open: 9, Active: 9, Closed: 9}
	got := stale.CountByCategory(items, func(status string) domain.Category { return categories[status] })
	if got.ID != 7 || got.Open != 2 || got.Active != 1 || got.Closed != 2 {
		t.Errorf("CountByCategory = %+v, want list 7 with 2 open, 1 active and 2 closed", got)
	}
}

func TestNewItem(t *testing.T) {
	it, err := domain.NewItem(3, domain.ItemDraft{Title: " Write tests ", Notes: " some\nnotes "}, domain.UserAuthor, now)
	if err != nil {
		t.Fatal(err)
	}
	if it.Title != "Write tests" || it.Status != domain.StatusTodo || it.Notes != "some\nnotes" || it.ListID != 3 || it.Rank != "" {
		t.Errorf("NewItem = %+v", it)
	}
	if _, err := domain.NewItem(3, domain.ItemDraft{Title: "x", Assignee: "a\nb"}, domain.UserAuthor, now); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("multi-line assignee: got %v", err)
	}
	if _, err := domain.NewItem(3, domain.ItemDraft{Title: strings.Repeat("x", domain.MaxTitleLen+1)}, domain.UserAuthor, now); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("long title: got %v", err)
	}
}

func TestNewStatus(t *testing.T) {
	s, err := domain.NewStatus("in-review", "", domain.CategoryActive)
	if err != nil || s.Name != "in-review" || s.Builtin {
		t.Fatalf("NewStatus = %+v, %v", s, err)
	}
	for _, key := range []string{"", "In-Review", "1st", "has space", strings.Repeat("a", 33)} {
		if _, err := domain.NewStatus(key, "", domain.CategoryOpen); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("NewStatus(%q): got %v, want ErrInvalid", key, err)
		}
	}
	if _, err := domain.ParseCategory(" CLOSED "); err != nil {
		t.Errorf("ParseCategory should be forgiving: %v", err)
	}
}

func TestBuiltinStatuses(t *testing.T) {
	seen := map[string]bool{}
	for i, s := range domain.BuiltinStatuses() {
		if !s.Builtin || s.Position != i || seen[s.Key] {
			t.Errorf("builtin %d malformed: %+v", i, s)
		}
		seen[s.Key] = true
		if _, err := domain.NewStatus(s.Key, s.Name, s.Category); err != nil {
			t.Errorf("builtin %q violates its own validation: %v", s.Key, err)
		}
	}
}

func TestChangeInScope(t *testing.T) {
	item := domain.Change{Entity: domain.EntityItem, ListID: 2}
	moved := domain.Change{Entity: domain.EntityItem, ListID: 2, PreviousListID: 1}
	cases := []struct {
		name   string
		change domain.Change
		scope  domain.ChangeScope
		want   bool
	}{
		{"item in listed list", item, domain.ChangeScope{ListIDs: []int64{1, 2}}, true},
		{"item in other list", item, domain.ChangeScope{ListIDs: []int64{1}}, false},
		{"item with empty scope", item, domain.ChangeScope{}, false},
		{"item with all lists", item, domain.ChangeScope{AllLists: true}, true},
		{"item moved out of a listed list", moved, domain.ChangeScope{ListIDs: []int64{1}}, true},
		{"item moved into a listed list", moved, domain.ChangeScope{ListIDs: []int64{2}}, true},
		{"item moved between other lists", moved, domain.ChangeScope{ListIDs: []int64{3}}, false},
		{"list change ignores scope", domain.Change{Entity: domain.EntityList, ListID: 9}, domain.ChangeScope{}, true},
		{"status change ignores scope", domain.Change{Entity: domain.EntityStatus}, domain.ChangeScope{}, true},
		{"resync always passes", domain.Change{Op: domain.OpResync}, domain.ChangeScope{}, true},
	}
	for _, tc := range cases {
		if got := tc.change.InScope(tc.scope); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestTextMustBeValidUTF8(t *testing.T) {
	const bad = "bad\xffutf8"
	cases := map[string]error{}
	_, cases["list name"] = domain.NewList(bad, "", domain.UserAuthor, now)
	_, cases["list assignee"] = domain.NewList("Work", bad, domain.UserAuthor, now)
	_, cases["item title"] = domain.NewItem(1, domain.ItemDraft{Title: bad}, domain.UserAuthor, now)
	_, cases["item notes"] = domain.NewItem(1, domain.ItemDraft{Title: "x", Notes: bad}, domain.UserAuthor, now)
	_, cases["item assignee"] = domain.NewItem(1, domain.ItemDraft{Title: "x", Assignee: bad}, domain.UserAuthor, now)
	_, cases["metadata value"] = domain.NewItem(1, domain.ItemDraft{Title: "x", Meta: domain.Meta{"k": bad}}, domain.UserAuthor, now)
	_, cases["author"] = domain.ParseAuthor(bad)
	_, cases["status name"] = domain.NewStatus("review", bad, domain.CategoryActive)
	for field, err := range cases {
		if !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("%s %q: got %v, want ErrInvalid", field, bad, err)
		}
	}
}
