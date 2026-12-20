package storetest

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

func testAuthorship(t *testing.T, connect Connect) {
	ctx := context.Background()
	first, second := connect(t), connect(t)
	t.Cleanup(func() { first.Close(); second.Close() })

	claude, mark, reassigned, intruder := parseAuthor(t, "claude:abc"), parseAuthor(t, "mark:7"), parseAuthor(t, "reassigned"), parseAuthor(t, "intruder")
	list, err := domain.NewList("Work", "", domain.UserAuthor, epoch)
	if err != nil {
		t.Fatal(err)
	}
	list.Meta = domain.Meta{"mark.run": "7"}
	if err := first.Lists().Create(ctx, &list); err != nil {
		t.Fatalf("create list: %v", err)
	}
	item, err := domain.NewItem(list.ID, domain.ItemDraft{Title: "task", Meta: domain.Meta{"claude.session": "abc", "pr": "12"}}, "a0", claude, epoch)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Items().Create(ctx, &item); err != nil {
		t.Fatalf("create item: %v", err)
	}
	plain := newItem(t, first, list.ID, "plain", domain.StatusTodo, "a1")

	gotList, err := second.Lists().Get(ctx, list.ID)
	if err != nil || !reflect.DeepEqual(gotList.Meta, list.Meta) || gotList.CreatedBy != domain.UserAuthor || gotList.UpdatedBy != domain.UserAuthor {
		t.Fatalf("list read by another connection = %+v, %v", gotList, err)
	}
	gotItem, err := second.Items().Get(ctx, item.ID)
	if err != nil || !reflect.DeepEqual(gotItem.Meta, item.Meta) || gotItem.CreatedBy != claude || gotItem.UpdatedBy != claude {
		t.Fatalf("item read by another connection = %+v, %v", gotItem, err)
	}
	if got, err := second.Items().Get(ctx, plain.ID); err != nil || got.Meta == nil || len(got.Meta) != 0 {
		t.Errorf("an item without metadata must read back an empty map: %#v, %v", got.Meta, err)
	}

	changed := gotItem
	changed.Meta = domain.Meta{"claude.session": "def"}
	changed.UpdatedBy = domain.UserAuthor
	changed.CreatedBy = reassigned
	changed.UpdatedAt = epoch.Add(time.Minute)
	if err := second.Items().Update(ctx, changed, gotItem.UpdatedAt); err != nil {
		t.Fatalf("update item: %v", err)
	}
	updated, err := first.Items().Get(ctx, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(updated.Meta, domain.Meta{"claude.session": "def"}) || updated.UpdatedBy != domain.UserAuthor {
		t.Errorf("update must replace metadata and updated_by: %+v", updated)
	}
	if updated.CreatedBy != reassigned || !updated.CreatedAt.Equal(epoch) {
		t.Errorf("item update must replace created_by and never change created_at: %+v", updated)
	}

	changedList := gotList
	changedList.Meta = domain.Meta{}
	changedList.UpdatedBy = mark
	changedList.CreatedBy = intruder
	changedList.UpdatedAt = epoch.Add(time.Minute)
	if _, err := second.Lists().Update(ctx, changedList, gotList.UpdatedAt); err != nil {
		t.Fatalf("update list: %v", err)
	}
	summaries, err := first.Lists().Summaries(ctx)
	if err != nil || len(summaries) != 1 {
		t.Fatalf("Summaries = %+v, %v", summaries, err)
	}
	if s := summaries[0]; len(s.Meta) != 0 || s.UpdatedBy != mark || s.CreatedBy != domain.UserAuthor {
		t.Errorf("summaries must carry the authorship and metadata of the list: %+v", s)
	}
	items, err := first.Items().ByList(ctx, list.ID, domain.ItemFilter{})
	if err != nil || len(items) != 2 || items[0].CreatedBy != reassigned || items[0].Meta["claude.session"] != "def" {
		t.Errorf("ByList must carry authorship and metadata: %+v, %v", items, err)
	}
}

func parseAuthor(t *testing.T, raw string) domain.Author {
	t.Helper()
	a, err := domain.ParseAuthor(raw)
	if err != nil {
		t.Fatal(err)
	}
	return a
}
