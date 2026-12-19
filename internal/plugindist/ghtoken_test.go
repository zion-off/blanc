package plugindist

import (
	"context"
	"errors"
	"testing"
)

func TestGHToken_AsksTheCLIOnce(t *testing.T) {
	calls := 0
	token := newGHToken(func(context.Context) (string, error) {
		calls++
		return "from-gh", nil
	}, quietLog())
	for range 3 {
		if got := token.Get(context.Background()); got != "from-gh" {
			t.Fatalf("token = %q", got)
		}
	}
	if calls != 1 {
		t.Errorf("gh was asked %d times, want 1", calls)
	}
}

func TestGHToken_NoTokenWhenTheCLIFails(t *testing.T) {
	calls := 0
	token := newGHToken(func(context.Context) (string, error) {
		calls++
		return "", errors.New("gh: not logged in")
	}, quietLog())
	for range 2 {
		if got := token.Get(context.Background()); got != "" {
			t.Fatalf("token = %q, want none", got)
		}
	}
	if calls != 1 {
		t.Errorf("gh was asked %d times, want 1", calls)
	}
}

func TestEndpoint_TokenPrefersTheEnvironmentOverTheCLI(t *testing.T) {
	asked := false
	fallback := func(context.Context) string {
		asked = true
		return "from-gh"
	}
	if got := (Endpoint{Token: "env", Fallback: fallback}).token(context.Background()); got != "env" || asked {
		t.Errorf("token = %q, gh asked = %v", got, asked)
	}
	if got := (Endpoint{Fallback: fallback}).token(context.Background()); got != "from-gh" {
		t.Errorf("token = %q, want the gh one", got)
	}
	if got := (Endpoint{}).token(context.Background()); got != "" {
		t.Errorf("token = %q, want none", got)
	}
}

func TestEndpointFrom_OnlyAsksTheCLIForGitHubItself(t *testing.T) {
	env := func(values map[string]string) func(string) string {
		return func(key string) string { return values[key] }
	}
	if EndpointFrom(env(nil), quietLog()).Fallback == nil {
		t.Error("no gh fallback for api.github.com")
	}
	if EndpointFrom(env(map[string]string{EnvToken: "t"}), quietLog()).Fallback != nil {
		t.Error("gh fallback although GITHUB_TOKEN is set")
	}
	if EndpointFrom(env(map[string]string{EnvAPIURL: "https://ghe.example/api/v3"}), quietLog()).Fallback != nil {
		t.Error("gh fallback for another API address")
	}
}
