package main

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store"
	"github.com/zion-off/blanc/internal/store/sqlite"
	"github.com/zion-off/blanc/internal/xdg"
)

func openScratch(t *testing.T, dir string) {
	t.Helper()
	open := withScratchDir(sqlite.Factory(xdg.System()))
	st, err := open(context.Background(), store.Spec{Options: store.Options{optionScratchDir: dir}, Builtins: domain.BuiltinStatuses()}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("open scratch dir %s: %v", dir, err)
	}
	defer st.Close()
	lists, err := st.Lists().All(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(lists) == 0 {
		if err := st.Lists().Create(context.Background(), &domain.List{Name: "kept"}); err != nil {
			t.Fatal(err)
		}
		return
	}
	if lists[0].Name != "kept" {
		t.Fatalf("lists = %+v, want the list written by the earlier open", lists)
	}
}

func TestScratchDirKeepsExistingData(t *testing.T) {
	cases := map[string]func(t *testing.T) (dir, dbPath string){
		"absolute": func(t *testing.T) (string, string) {
			dir := t.TempDir()
			return dir, filepath.Join(dir, scratchFileName)
		},
		"relative": func(t *testing.T) (string, string) {
			cwd := t.TempDir()
			t.Chdir(cwd)
			return "scratch", filepath.Join(cwd, "scratch", scratchFileName)
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			dir, dbPath := setup(t)
			openScratch(t, dir)
			openScratch(t, dir)
			if _, err := os.Stat(dbPath); err != nil {
				t.Errorf("database not at %s: %v", dbPath, err)
			}
		})
	}
}
