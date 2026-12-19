package plugindist

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func quietLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func sum(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

type published struct {
	tag      string
	archives map[string][]byte
	sums     map[string]string
}

type fakeGitHub struct {
	t         *testing.T
	srv       *httptest.Server
	mu        sync.Mutex
	releases  map[string][]published
	extra     []Release
	requests  []string
	auth      map[string]string
	pageLimit int
	private   map[string]bool
}

func newFakeGitHub(t *testing.T) *fakeGitHub {
	t.Helper()
	f := &fakeGitHub{t: t, auth: map[string]string{}, releases: map[string][]published{}, private: map[string]bool{}}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

const mainRepo = "zion-off/blanc"

func (f *fakeGitHub) publish(tag string, archives map[string][]byte) {
	f.publishIn(mainRepo, tag, archives)
}

func (f *fakeGitHub) publishIn(repo, tag string, archives map[string][]byte) {
	sums := map[string]string{}
	for name, data := range archives {
		sums[name] = sum(data)
	}
	f.releases[repo] = append(f.releases[repo], published{tag: tag, archives: archives, sums: sums})
}

func (f *fakeGitHub) lastAuth(path string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.auth[path]
}

func (f *fakeGitHub) requested() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.requests...)
}

func (f *fakeGitHub) endpoint() Endpoint { return Endpoint{API: f.srv.URL} }

func (f *fakeGitHub) releaseClient() *ReleaseClient {
	return NewReleaseClient(f.endpoint(), quietLog())
}

func (f *fakeGitHub) apiReleases(repo string) []Release {
	var out []Release
	for _, r := range f.releases[repo] {
		release := Release{Tag: r.tag}
		for name := range r.archives {
			release.Assets = append(release.Assets, f.asset(repo, r.tag, name))
		}
		release.Assets = append(release.Assets, f.asset(repo, r.tag, "checksums.txt"))
		out = append(out, release)
	}
	if repo == mainRepo {
		out = append(out, f.extra...)
	}
	return out
}

func (f *fakeGitHub) asset(repo, tag, name string) Asset {
	return Asset{
		Name:   name,
		URL:    f.srv.URL + "/dl/" + tag + "/" + name,
		APIURL: f.srv.URL + "/repos/" + repo + "/releases/assets/" + tag + "/" + name,
	}
}

func (f *fakeGitHub) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.requests = append(f.requests, r.URL.RequestURI())
	f.auth[r.URL.Path] = r.Header.Get("Authorization")
	f.mu.Unlock()
	switch {
	case strings.HasPrefix(r.URL.Path, "/repos/") && strings.Contains(r.URL.Path, "/releases/assets/"):
		repo, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/repos/"), "/releases/assets/")
		if f.private[repo] && r.Header.Get("Authorization") == "" || r.Header.Get("Accept") != "application/octet-stream" {
			http.NotFound(w, r)
			return
		}
		f.serveDownload(w, rest)
	case strings.HasPrefix(r.URL.Path, "/repos/") && strings.HasSuffix(r.URL.Path, "/releases"):
		repo := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/repos/"), "/releases")
		if f.private[repo] && r.Header.Get("Authorization") == "" {
			http.NotFound(w, r)
			return
		}
		all := f.apiReleases(repo)
		if f.pageLimit > 0 {
			var page int
			_, _ = fmt.Sscan(r.URL.Query().Get("page"), &page)
			start := (page - 1) * f.pageLimit
			end := min(start+f.pageLimit, len(all))
			if start > len(all) {
				start = len(all)
			}
			all = all[start:end]
		}
		_ = json.NewEncoder(w).Encode(all)
	case strings.HasPrefix(r.URL.Path, "/dl/"):
		if len(f.private) > 0 {
			http.NotFound(w, r)
			return
		}
		f.serveDownload(w, strings.TrimPrefix(r.URL.Path, "/dl/"))
	default:
		http.NotFound(w, r)
	}
}

func (f *fakeGitHub) serveDownload(w http.ResponseWriter, rest string) {
	for _, releases := range f.releases {
		for _, rel := range releases {
			prefix := rel.tag + "/"
			if !strings.HasPrefix(rest, prefix) {
				continue
			}
			name := strings.TrimPrefix(rest, prefix)
			if name == "checksums.txt" {
				for archive, hash := range rel.sums {
					fmt.Fprintf(w, "%s  %s\n", hash, archive)
				}
				return
			}
			if data, ok := rel.archives[name]; ok {
				_, _ = w.Write(data)
				return
			}
		}
	}
	http.NotFound(w, nil)
}
