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

	zoe := createItems(t, st, uber.ID, domain.PlaceBottom(), draftItem(t, uber.ID, domain.ItemDraft{Title: "Read the ΟΔΥΣΣΕΥΣ chapter", Assignee: "ZOË"}))[0]
	newItem(t, st, uber.ID, "Unrelated", domain.StatusTodo)

	if got := listItems(t, st, uber.ID, domain.ItemFilter{Assignee: "zoë"}); len(got) != 1 || got[0].ID != zoe.ID {
		t.Errorf("assignee filter zoë = %+v; want the item assigned to ZOË", got)
	}
	if got := listItems(t, st, uber.ID, domain.ItemFilter{Text: "οδυσσευς"}); len(got) != 1 || got[0].ID != zoe.ID {
		t.Errorf("text search οδυσσευς = %+v; want the item titled with ΟΔΥΣΣΕΥΣ", got)
	}

	strasse := newList(t, st, "Straße")
	if got, err := st.Lists().FindByName(ctx, "STRASSE"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("find_by_name STRASSE = %+v, %v; want not found: ß and SS are not equal under simple folding", got, err)
	}
	if got, err := st.Lists().FindByName(ctx, "STRAßE"); err != nil || got.ID != strasse.ID {
		t.Errorf("find_by_name STRAßE = %+v, %v; want list %d named Straße", got, err, strasse.ID)
	}

	newList(t, st, "Ärger")
	other := newList(t, st, "Other")
	other.Name = "ärger"
	if _, err := st.Lists().Update(ctx, other, listReadAt(t, st, other.ID)); !errors.Is(err, domain.ErrAlreadyExists) {
		t.Errorf("rename Other to ärger while Ärger exists: got %v, want ErrAlreadyExists", err)
	}
}
