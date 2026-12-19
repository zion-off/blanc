package verb_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/zion-off/blanc/plugins/claude-code/internal/session"
	"github.com/zion-off/blanc/plugins/claude-code/internal/verb"
)

type fakeSource struct {
	sessions []session.Session
	err      error
}

func (f fakeSource) Live() ([]session.Session, error) { return f.sessions, f.err }

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func shorten(path string) string { return strings.Replace(path, "/home/me", "~", 1) }

type suggestionsOutput struct {
	Suggestions []struct{ ID, Label, Detail string } `json:"suggestions"`
}

func runSuggest(t *testing.T, source session.Source) (suggestionsOutput, error) {
	t.Helper()
	var out bytes.Buffer
	err := verb.NewSuggest(source, shorten, quiet()).Run(context.Background(), nil, strings.NewReader(`{"subject":{"kind":"item"},"query":""}`), &out)
	var got suggestionsOutput
	if err == nil {
		if decodeErr := json.Unmarshal(out.Bytes(), &got); decodeErr != nil {
			t.Fatalf("output is not JSON: %v: %s", decodeErr, out.String())
		}
	}
	return got, err
}

func TestSuggest_OffersEveryLiveSessionAndANewOne(t *testing.T) {
	got, err := runSuggest(t, fakeSource{sessions: []session.Session{
		{ID: "abc", Name: "Fix the\nlogin bug", Status: "busy", Cwd: "/home/me/work/app"},
		{ID: "def", Name: "", Status: "idle", Cwd: "/srv"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Suggestions) != 3 {
		t.Fatalf("suggestions = %+v", got.Suggestions)
	}
	if first := got.Suggestions[0]; first.ID != "abc" || first.Label != "Fix the login bug" || first.Detail != "busy · ~/work/app" {
		t.Errorf("first = %+v", first)
	}
	if second := got.Suggestions[1]; second.Label != "def" {
		t.Errorf("a nameless session is labelled by its id: %+v", second)
	}
	if last := got.Suggestions[2]; last.ID != "new" || last.Label != "New Claude" {
		t.Errorf("last = %+v", last)
	}
}

func TestSuggest_WithoutSessionsStillOffersANewOne(t *testing.T) {
	got, err := runSuggest(t, fakeSource{})
	if err != nil || len(got.Suggestions) != 1 || got.Suggestions[0].ID != "new" {
		t.Errorf("suggestions = %+v, %v", got.Suggestions, err)
	}
}

func TestSuggest_ARegistryFailureIsReported(t *testing.T) {
	if _, err := runSuggest(t, fakeSource{err: errors.New("boom")}); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Errorf("error = %v", err)
	}
}
