package plugindist

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReleaseClient_FollowsPagesAndReportsTruncation(t *testing.T) {
	f := newFakeGitHub(t)
	for i := 0; i < 150; i++ {
		f.extra = append(f.extra, Release{Tag: fmt.Sprintf("v0.%d.0", i)})
	}
	f.pageLimit = 100
	list, err := f.releaseClient().Releases(context.Background())
	if err != nil || len(list.Releases) != 150 || list.Truncated {
		t.Fatalf("releases = %d truncated = %v, %v", len(list.Releases), list.Truncated, err)
	}
	got := f.requested()
	if len(got) != 2 || !strings.Contains(got[0], "per_page=100&page=1") || !strings.Contains(got[1], "per_page=100&page=2") {
		t.Errorf("requests = %v", got)
	}

	g := newFakeGitHub(t)
	for i := 0; i < maxPages*releasesPage+10; i++ {
		g.extra = append(g.extra, Release{Tag: fmt.Sprintf("v0.%d.0", i)})
	}
	g.pageLimit = 100
	list, err = g.releaseClient().Releases(context.Background())
	if err != nil || !list.Truncated || len(list.Releases) != maxPages*releasesPage {
		t.Fatalf("releases = %d truncated = %v, %v", len(list.Releases), list.Truncated, err)
	}
}

func TestReleaseClient_SendsTheTokenAndDownloaderKeepsItOffBrowserAddresses(t *testing.T) {
	f := newFakeGitHub(t)
	f.publish("plugins/x/v1.0.0", map[string][]byte{"a.tar.gz": []byte("a")})
	endpoint := f.endpoint()
	endpoint.Token = "secret"
	if _, err := NewReleaseClient(endpoint, quietLog()).Releases(context.Background()); err != nil {
		t.Fatal(err)
	}
	body, err := NewDownloader(endpoint, quietLog()).Open(context.Background(), f.srv.URL+"/dl/plugins/x/v1.0.0/a.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	body.Close()
	if got := f.lastAuth("/repos/zion-off/blanc/releases"); got != "Bearer secret" {
		t.Errorf("API authorization = %q", got)
	}
	if got := f.lastAuth("/dl/plugins/x/v1.0.0/a.tar.gz"); got != "" {
		t.Errorf("download authorization = %q, want none", got)
	}
}

func TestReleaseClient_WithATokenAssetsAreFetchedThroughTheAPI(t *testing.T) {
	f := newFakeGitHub(t)
	f.publish("plugins/x/v1.0.0", map[string][]byte{"a.tar.gz": []byte("a")})
	endpoint := f.endpoint()
	endpoint.Token = "secret"

	list, err := NewReleaseClient(endpoint, quietLog()).Releases(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	asset := list.Releases[0].Assets[0]
	if asset.URL != asset.APIURL {
		t.Fatalf("asset address = %q, want the API address %q", asset.URL, asset.APIURL)
	}
	body, err := NewDownloader(endpoint, quietLog()).Open(context.Background(), asset.URL)
	if err != nil {
		t.Fatal(err)
	}
	body.Close()
	if got := f.lastAuth(strings.TrimPrefix(asset.APIURL, f.srv.URL)); got != "Bearer secret" {
		t.Errorf("asset authorization = %q", got)
	}

	list, err = f.releaseClient().Releases(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if asset := list.Releases[0].Assets[0]; asset.URL == asset.APIURL {
		t.Errorf("without a token the asset address = %q, want the browser address", asset.URL)
	}
}

func TestDownloader_TheTokenOnlyGoesToReleaseAssetsOfTheAPI(t *testing.T) {
	f := newFakeGitHub(t)
	endpoint := f.endpoint()
	endpoint.Token = "secret"
	for _, path := range []string{"/repos/someone/else/contents/x", "/repos/someone/else/releases", "/user"} {
		if body, err := NewDownloader(endpoint, quietLog()).Open(context.Background(), f.srv.URL+path); err == nil {
			body.Close()
		}
		if got := f.lastAuth(path); got != "" {
			t.Errorf("%s received authorization %q", path, got)
		}
	}
}

func TestReleaseClient_AnAPIAddressOutsideTheRepositoryIsNotUsed(t *testing.T) {
	f := newFakeGitHub(t)
	f.publish("plugins/x/v1.0.0", map[string][]byte{"a.tar.gz": []byte("a")})
	f.extra = []Release{{Tag: "v9.9.9", Assets: []Asset{{Name: "a", URL: "browser", APIURL: f.srv.URL + "/repos/someone/else/releases/assets/1"}}}}
	endpoint := f.endpoint()
	endpoint.Token = "secret"

	list, err := NewReleaseClient(endpoint, quietLog()).Releases(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := list.Releases[len(list.Releases)-1].Assets[0].URL; got != "browser" {
		t.Errorf("asset address = %q, want the browser address", got)
	}
}

func TestReleaseClient_RateLimitSaysHowToRaiseIt(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "rate limited", http.StatusForbidden)
	}))
	defer srv.Close()
	_, err := NewReleaseClient(Endpoint{API: srv.URL}, quietLog()).Releases(context.Background())
	if err == nil || !strings.Contains(err.Error(), "GITHUB_TOKEN") {
		t.Fatalf("err = %v, want a hint about GITHUB_TOKEN", err)
	}
}

func TestReleaseClient_ARejectedTokenSaysSo(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "Bad credentials", http.StatusUnauthorized)
	}))
	defer srv.Close()
	_, err := NewReleaseClient(Endpoint{API: srv.URL, Token: "stale"}, quietLog()).Releases(context.Background())
	if err == nil || !strings.Contains(err.Error(), "rejected the token") {
		t.Fatalf("err = %v, want a hint that the token was rejected", err)
	}
}

func TestReleaseClient_AnErrorStatusIsReported(t *testing.T) {
	f := newFakeGitHub(t)
	_, err := NewReleaseClient(Endpoint{API: f.srv.URL + "/nowhere"}, quietLog()).Releases(context.Background())
	if err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("err = %v, want the 404", err)
	}
}

func TestDownloader_OnlyHTTPSUnlessTheAPIItselfIsHTTP(t *testing.T) {
	f := newFakeGitHub(t)
	f.publish("plugins/x/v1.0.0", map[string][]byte{"a.tar.gz": []byte("a")})
	url := f.srv.URL + "/dl/plugins/x/v1.0.0/a.tar.gz"

	_, err := NewDownloader(Endpoint{API: "https://api.github.com"}, quietLog()).Open(context.Background(), url)
	if err == nil || !strings.Contains(err.Error(), "only https") {
		t.Fatalf("err = %v, want a refusal", err)
	}
	for _, bad := range []string{"ftp://example.com/a", "file:///etc/passwd", "//example.com/a"} {
		if _, err := NewDownloader(f.endpoint(), quietLog()).Open(context.Background(), bad); err == nil {
			t.Errorf("Open(%q) succeeded", bad)
		}
	}
	body, err := NewDownloader(f.endpoint(), quietLog()).Open(context.Background(), url)
	if err != nil {
		t.Fatalf("http test server refused: %v", err)
	}
	body.Close()
}
