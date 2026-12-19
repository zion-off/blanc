package plugindist

import (
	"context"
	"log/slog"
	"strings"
)

const (
	EnvAPIURL  = "BLANC_API_URL"
	EnvToken   = "GITHUB_TOKEN"
	DefaultAPI = "https://api.github.com"
	Repository = "zion-off/blanc"
)

type Endpoint struct {
	API      string
	Repo     string
	Token    string
	Fallback func(ctx context.Context) string
}

func EndpointFrom(getenv func(string) string, log *slog.Logger) Endpoint {
	endpoint := Endpoint{API: getenv(EnvAPIURL), Token: getenv(EnvToken)}
	if endpoint.Token == "" && endpoint.API == "" {
		endpoint.Fallback = newGHToken(ghAuthToken, log).Get
	}
	return endpoint
}

func (e Endpoint) token(ctx context.Context) string {
	if e.Token != "" {
		return e.Token
	}
	if e.Fallback != nil {
		return e.Fallback(ctx)
	}
	return ""
}

func (e Endpoint) apiAsset(url string) bool {
	prefix := e.api() + "/repos/"
	if !hasPrefixFold(url, prefix) {
		return false
	}
	parts := strings.Split(url[len(prefix):], "/")
	return len(parts) > 4 && parts[2] == "releases" && parts[3] == "assets"
}

func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}

func (e Endpoint) WithRepo(repo string) Endpoint {
	e.Repo = repo
	return e
}

func (e Endpoint) api() string {
	if e.API == "" {
		return DefaultAPI
	}
	return strings.TrimRight(e.API, "/")
}

func (e Endpoint) repo() string {
	if e.Repo == "" {
		return Repository
	}
	return e.Repo
}

func (e Endpoint) insecure() bool { return strings.HasPrefix(e.api(), "http://") }
