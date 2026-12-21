package main

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/store"
)

func recordPath(got *store.Options) store.Factory {
	return func(_ context.Context, spec store.Spec, _ *slog.Logger) (app.Store, error) {
		*got = spec.Options
		return nil, nil
	}
}

func TestWithScratchDir(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cases := []struct {
		name     string
		opts     store.Options
		wantPath string
	}{
		{"scratch dir becomes the data location", store.Options{"scratch_dir": "/tmp/s"}, filepath.Join("/tmp/s", "blanc.db")},
		{"an explicit path wins", store.Options{"scratch_dir": "/tmp/s", "path": "/data/x.db"}, "/data/x.db"},
		{"no scratch dir leaves the options alone", store.Options{}, ""},
	}
	for _, tc := range cases {
		var got store.Options
		if _, err := withScratchDir(recordPath(&got))(context.Background(), store.Spec{Options: tc.opts}, log); err != nil {
			t.Fatal(err)
		}
		if got["path"] != tc.wantPath {
			t.Errorf("%s: path = %q, want %q", tc.name, got["path"], tc.wantPath)
		}
	}
}

func TestWithScratchDirDoesNotMutateCallersOptions(t *testing.T) {
	opts := store.Options{"scratch_dir": t.TempDir()}
	var got store.Options
	withScratchDir(recordPath(&got))(context.Background(), store.Spec{Options: opts}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if _, set := opts["path"]; set {
		t.Error("the caller's options were modified")
	}
}
