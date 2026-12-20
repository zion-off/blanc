package sqlite_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

func TestAMalformedEntryFailsTheBatchBeforeAnEarlierStaleEntry(t *testing.T) {
	ctx := context.Background()
	st := openStore(t, filepath.Join(t.TempDir(), "blanc.db"))
	list := createList(t, st, "Work")
	stale := createItem(t, st, list.ID, domain.ItemDraft{Title: "stale"})
	malformed := createItem(t, st, list.ID, domain.ItemDraft{Title: "malformed"})

	_, err := st.Items().Update(ctx, []domain.ItemUpdate{
		{Item: stale, ReadAt: stale.UpdatedAt.Add(-time.Second)},
		{Item: malformed},
	})
	var batch *domain.BatchError
	if !errors.As(err, &batch) || batch.Index != 1 || batch.ID != malformed.ID || !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("update = %#v, want invalid naming entry 1, the one without expected_updated_at", err)
	}
}

func TestAListUpdateWithoutTheTimeItWasReadIsInvalid(t *testing.T) {
	st := openStore(t, filepath.Join(t.TempDir(), "blanc.db"))
	list := createList(t, st, "Work")
	list.Name = "Home"
	if _, err := st.Lists().Update(context.Background(), list, time.Time{}); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("update = %v, want invalid", err)
	}
}
