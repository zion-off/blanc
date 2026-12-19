package plugindist

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
)

type Opener interface {
	Open(ctx context.Context, url string) (io.ReadCloser, error)
}

type Downloader struct {
	endpoint Endpoint
	http     *http.Client
	log      *slog.Logger
}

func NewDownloader(endpoint Endpoint, log *slog.Logger) *Downloader {
	return &Downloader{endpoint: endpoint, http: newHTTPClient(), log: logger(log)}
}

func (d *Downloader) Open(ctx context.Context, address string) (io.ReadCloser, error) {
	parsed, err := url.Parse(address)
	if err != nil {
		return nil, fmt.Errorf("download address %q: %w", address, err)
	}
	if parsed.Scheme != "https" && !(parsed.Scheme == "http" && d.endpoint.insecure()) {
		return nil, fmt.Errorf("refusing to download %s: only https addresses are accepted", parsed.Redacted())
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	if d.endpoint.apiAsset(address) {
		if token := d.endpoint.token(ctx); token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Accept", "application/octet-stream")
			d.log.DebugContext(ctx, "downloading through the github api", "url", parsed.Redacted())
		}
	}
	resp, err := send(ctx, d.http, req, d.log)
	if err != nil {
		return nil, err
	}
	return resp.Body, nil
}
