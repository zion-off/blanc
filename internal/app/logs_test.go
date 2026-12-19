package app_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

func loggedServices(t *testing.T, opts ...app.Option) (*app.Services, *bytes.Buffer) {
	t.Helper()
	logs := &bytes.Buffer{}
	log := slog.New(slog.NewTextHandler(logs, nil))
	clock := &fixedClock{now: time.Date(2026, 5, 6, 7, 8, 9, 0, time.UTC)}
	return app.NewServices(openSQLite(t), clock, log, opts...), logs
}

func TestLogs_NameTheAuthorOfEveryChange(t *testing.T) {
	ctx := context.Background()
	svc, logs := loggedServices(t, app.WithAuthor(author(t, "claude:abc")))
	list, err := svc.Lists.Create(ctx, "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	item, err := svc.Items.Add(ctx, list.ID, domain.ItemDraft{Title: "a"}, domain.PlaceBottom())
	if err != nil {
		t.Fatal(err)
	}
	title := "b"
	steps := []func() error{
		func() error { _, err := svc.Items.Update(ctx, item.ID, domain.ItemPatch{Title: &title}); return err },
		func() error { _, err := svc.Items.Move(ctx, item.ID, domain.PlaceTop()); return err },
		func() error { _, err := svc.Lists.Update(ctx, list.ID, domain.ListPatch{Name: &title}); return err },
		func() error { _, err := svc.Lists.SetArchived(ctx, list.ID, true); return err },
		func() error { return svc.Items.Delete(ctx, item.ID) },
		func() error { return svc.Lists.Delete(ctx, list.ID) },
	}
	for _, step := range steps {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
	changes := 0
	for _, line := range strings.Split(logs.String(), "\n") {
		if !strings.Contains(line, "level=INFO") {
			continue
		}
		changes++
		if !strings.Contains(line, "author=claude:abc") {
			t.Errorf("change log lacks the author: %s", line)
		}
	}
	if changes != 8 {
		t.Errorf("got %d change logs, want 8", changes)
	}
}

func TestLogs_NameTheMetadataKeysOfAnUpdateButNeverTheValues(t *testing.T) {
	ctx := context.Background()
	svc, logs := loggedServices(t)
	list, err := svc.Lists.Create(ctx, "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	draft := domain.ItemDraft{Title: "a", Meta: domain.Meta{"link": "https://example.test/?token=s3cret"}}
	item, err := svc.Items.Add(ctx, list.ID, draft, domain.PlaceBottom())
	if err != nil {
		t.Fatal(err)
	}
	patch := domain.ItemPatch{Meta: domain.MetaPatch{Set: domain.Meta{"pr": "12", "ci": "green"}, Unset: []string{"link"}}}
	if _, err := svc.Items.Update(ctx, item.ID, patch); err != nil {
		t.Fatal(err)
	}
	listPatch := domain.ListPatch{Meta: domain.MetaPatch{Set: domain.Meta{"mark.run": "tok-9"}}}
	if _, err := svc.Lists.Update(ctx, list.ID, listPatch); err != nil {
		t.Fatal(err)
	}

	out := logs.String()
	for _, want := range []string{`msg="item added"`, `meta_set=[link]`, `msg="item updated"`, `meta_set="[ci pr]"`, `meta_unset=[link]`, `msg="list updated"`, `meta_set=[mark.run]`} {
		if !strings.Contains(out, want) {
			t.Errorf("logs lack %s:\n%s", want, out)
		}
	}
	for _, secret := range []string{"s3cret", "green", "tok-9"} {
		if strings.Contains(out, secret) {
			t.Errorf("logs leak the metadata value %q:\n%s", secret, out)
		}
	}
}
