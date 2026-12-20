package storetest

import (
	"context"
	"errors"
	"testing"

	"github.com/zion-off/blanc/internal/domain"
)

func testFolding(t *testing.T, connect Connect) {
	ctx := context.Background()
	st := connect(t)
	t.Cleanup(func() { st.Close() })

	uber := newList(t, st, "Über")
	dup, _ := domain.NewList("über", "", domain.UserAuthor, epoch)
	if err := st.Lists().Create(ctx, &dup); !errors.Is(err, domain.ErrAlreadyExists) {
		t.Errorf("create über while Über exists: got %v, want ErrAlreadyExists (names compare with Unicode case folding)", err)
	}

	for _, name := range []string{"über", "ÜBER", "üBER"} {
		if got, err := st.Lists().FindByName(ctx, name); err != nil || got.ID != uber.ID {
			t.Errorf("find_by_name %q = %+v, %v; want list %d named Über", name, got, err, uber.ID)
		}
	}

	zoe, _ := domain.NewItem(uber.ID, domain.ItemDraft{Title: "Read the ΟΔΥΣΣΕΥΣ chapter", Assignee: "ZOË"}, "a0", domain.UserAuthor, epoch)
	if err := st.Items().Create(ctx, &zoe); err != nil {
		t.Fatalf("create item: %v", err)
	}
	newItem(t, st, uber.ID, "Unrelated", domain.StatusTodo, "a1")

	if got, err := st.Items().ByList(ctx, uber.ID, domain.ItemFilter{Assignee: "zoë"}); err != nil || len(got) != 1 || got[0].ID != zoe.ID {
		t.Errorf("assignee filter zoë = %+v, %v; want the item assigned to ZOË", got, err)
	}
	if got, err := st.Items().ByList(ctx, uber.ID, domain.ItemFilter{Text: "οδυσσευς"}); err != nil || len(got) != 1 || got[0].ID != zoe.ID {
		t.Errorf("text search οδυσσευς = %+v, %v; want the item titled with ΟΔΥΣΣΕΥΣ", got, err)
	}

	newList(t, st, "Ärger")
	other := newList(t, st, "Other")
	other.Name = "ärger"
	if _, err := st.Lists().Update(ctx, other, listReadAt(t, st, other.ID)); !errors.Is(err, domain.ErrAlreadyExists) {
		t.Errorf("rename Other to ärger while Ärger exists: got %v, want ErrAlreadyExists", err)
	}
}
