package app_test

import (
	"context"
	"strings"
	"testing"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

type countingIdentifier struct {
	name  string
	calls int
}

func (c *countingIdentifier) Identify(context.Context) (domain.Author, bool) {
	c.calls++
	author, err := domain.ParseAuthor(c.name)
	return author, err == nil
}

func TestCallerIdentifier_IsAskedOnceAtTheFirstChange(t *testing.T) {
	identifier := &countingIdentifier{name: "claude:abc"}
	svc, logs := loggedServices(t, app.WithCallerIdentifier(identifier))
	ctx := context.Background()
	if _, err := svc.Lists.All(ctx); err != nil {
		t.Fatal(err)
	}
	if identifier.calls != 0 {
		t.Fatalf("a read asked for the caller %d times", identifier.calls)
	}
	for _, name := range []string{"Work", "Home"} {
		list, err := svc.Lists.Create(ctx, name, "")
		if err != nil {
			t.Fatal(err)
		}
		if got := list.CreatedBy.String(); got != "claude:abc" {
			t.Errorf("created_by = %q", got)
		}
	}
	if identifier.calls != 1 {
		t.Errorf("asked %d times, want once", identifier.calls)
	}
	if !strings.Contains(logs.String(), "author=claude:abc") {
		t.Errorf("the log lacks the author:\n%s", logs)
	}
}

func TestCallerIdentifier_TheAuthorStandsWhenItCannotTell(t *testing.T) {
	svc, _ := loggedServices(t, app.WithAuthor(domain.UserAuthor), app.WithCallerIdentifier(&countingIdentifier{}))
	list, err := svc.Lists.Create(context.Background(), "Work", "")
	if err != nil {
		t.Fatal(err)
	}
	if got := list.CreatedBy.String(); got != "user" {
		t.Errorf("created_by = %q", got)
	}
}
