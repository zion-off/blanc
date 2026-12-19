package plugindist

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

const (
	releasesPage   = 100
	maxPages       = 5
	releasesWindow = time.Minute
)

type Asset struct {
	Name   string `json:"name"`
	URL    string `json:"browser_download_url"`
	APIURL string `json:"url"`
}

type Release struct {
	Tag        string  `json:"tag_name"`
	Draft      bool    `json:"draft"`
	Prerelease bool    `json:"prerelease"`
	Assets     []Asset `json:"assets"`
}

type ReleaseList struct {
	Releases  []Release
	Truncated bool
}

type ReleaseClient struct {
	endpoint Endpoint
	http     *http.Client
	log      *slog.Logger
}

func NewReleaseClient(endpoint Endpoint, log *slog.Logger) *ReleaseClient {
	return &ReleaseClient{endpoint: endpoint, http: newHTTPClient(), log: logger(log)}
}

func (c *ReleaseClient) Releases(ctx context.Context) (ReleaseList, error) {
	ctx, cancel := context.WithTimeout(ctx, releasesWindow)
	defer cancel()
	token := c.endpoint.token(ctx)
	if token != "" && c.endpoint.insecure() {
		c.log.WarnContext(ctx, "github token sent over plain http", "api", c.endpoint.api())
	}
	var list ReleaseList
	for page := 1; page <= maxPages; page++ {
		batch, err := c.page(ctx, page, token)
		if err != nil {
			return ReleaseList{}, fmt.Errorf("read the release list: %w", err)
		}
		list.Releases = append(list.Releases, batch...)
		if len(batch) < releasesPage {
			c.log.DebugContext(ctx, "release list read", "repo", c.endpoint.repo(), "releases", len(list.Releases), "pages", page)
			return list, nil
		}
	}
	list.Truncated = true
	c.log.WarnContext(ctx, "release list truncated", "repo", c.endpoint.repo(), "releases", len(list.Releases), "pages", maxPages)
	return list, nil
}

func (c *ReleaseClient) page(ctx context.Context, page int, token string) ([]Release, error) {
	url := fmt.Sprintf("%s/repos/%s/releases?per_page=%d&page=%d", c.endpoint.api(), c.endpoint.repo(), releasesPage, page)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := send(ctx, c.http, req, c.log)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var batch []Release
	if err := json.NewDecoder(resp.Body).Decode(&batch); err != nil {
		return nil, err
	}
	if token != "" {
		c.useAPIAssets(batch)
	}
	return batch, nil
}

func (c *ReleaseClient) useAPIAssets(releases []Release) {
	prefix := fmt.Sprintf("%s/repos/%s/releases/assets/", c.endpoint.api(), c.endpoint.repo())
	for i := range releases {
		for j := range releases[i].Assets {
			if asset := &releases[i].Assets[j]; hasPrefixFold(asset.APIURL, prefix) {
				asset.URL = asset.APIURL
			}
		}
	}
}
