package plugindist

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

const headerTimeout = 30 * time.Second

func newHTTPClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = headerTimeout
	return &http.Client{Transport: transport}
}

func logger(log *slog.Logger) *slog.Logger {
	if log == nil {
		return slog.New(slog.DiscardHandler)
	}
	return log
}

func send(ctx context.Context, client *http.Client, req *http.Request, log *slog.Logger) (*http.Response, error) {
	started := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		log.DebugContext(ctx, "http request failed", "url", req.URL.Redacted(), "error", err)
		return nil, err
	}
	log.DebugContext(ctx, "http request", "url", req.URL.Redacted(), "status", resp.StatusCode, "elapsed", time.Since(started))
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, statusError(resp)
	}
	return resp, nil
}

func statusError(resp *http.Response) error {
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		return fmt.Errorf("github answered %s; if it is rate limiting you, set %s", resp.Status, EnvToken)
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return fmt.Errorf("github answered %s; it rejected the token, so sign in again with the gh cli or correct %s", resp.Status, EnvToken)
	}
	if resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("github answered %s; if the repository is private, sign in with the gh cli or set %s", resp.Status, EnvToken)
	}
	return fmt.Errorf("github answered %s", resp.Status)
}
