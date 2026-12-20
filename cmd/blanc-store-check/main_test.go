package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store"
	"github.com/zion-off/blanc/internal/store/external/server"
	"github.com/zion-off/blanc/internal/store/sqlite"
	"github.com/zion-off/blanc/internal/store/storetest"
	"github.com/zion-off/blanc/internal/xdg"
)

const brokenEnv = "BLANC_STORE_CHECK_TEST_BROKEN_BACKEND"

var goodBackend string

type idOrderedItems struct{ app.ItemRepository }

// ByLists orders each list by id instead of (rank, id), as a store that
// ignores ranks would.
func (r idOrderedItems) ByLists(ctx context.Context, scope domain.ListScope, f domain.ItemFilter) ([]domain.ListItems, error) {
	lists, err := r.ItemRepository.ByLists(ctx, scope, f)
	for _, l := range lists {
		sort.SliceStable(l.Items, func(i, j int) bool { return l.Items[i].ID < l.Items[j].ID })
	}
	return lists, err
}

type brokenStore struct{ app.Store }

func (s brokenStore) Items() app.ItemRepository { return idOrderedItems{s.Store.Items()} }

type stalledStatuses struct{ app.StatusRepository }

// All never answers, as a store stuck on a lock would.
func (stalledStatuses) All(ctx context.Context) ([]domain.Status, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

// stallingStore is a broken store that also never lists its statuses.
type stallingStore struct{ brokenStore }

func (s stallingStore) Statuses() app.StatusRepository {
	return stalledStatuses{s.brokenStore.Statuses()}
}

const stallMode = "stall"

func runBrokenBackend() {
	open := func(ctx context.Context, spec store.Spec, log *slog.Logger) (app.Store, error) {
		path := spec.Options["scratch_dir"]
		if path != "" {
			spec.Options["path"] = filepath.Join(path, "broken.db")
		}
		st, err := sqlite.Factory(xdg.System())(ctx, spec, log)
		if err != nil {
			return nil, err
		}
		if os.Getenv(brokenEnv) == stallMode {
			return stallingStore{brokenStore{st}}, nil
		}
		return brokenStore{st}, nil
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	server.Serve(context.Background(), os.Stdin, os.Stdout, open, log)
	os.Exit(0)
}

func TestMain(m *testing.M) {
	if raw := os.Getenv(childEnv); raw != "" {
		runChild(raw)
		return
	}
	if os.Getenv(brokenEnv) != "" {
		runBrokenBackend()
	}
	dir, err := os.MkdirTemp("", "blanc-store-check-test-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	goodBackend = filepath.Join(dir, "blanc-store-sqlite")
	build := exec.Command("go", "build", "-o", goodBackend, "github.com/zion-off/blanc/cmd/blanc-store-sqlite")
	build.Env = append(os.Environ(), "GOFLAGS=-p=4")
	if out, err := build.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build blanc-store-sqlite: %v\n%s", err, out)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func runTool(args ...string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	code = run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestPassesAgainstTheReferenceBackend(t *testing.T) {
	code, out, errOut := runTool(goodBackend)
	if code != exitOK {
		t.Fatalf("exit %d\nstdout:\n%s\nstderr:\n%s", code, out, errOut)
	}
	for _, name := range []string{
		"lists", "items", "statuses", "feed", "moves", "search", "folding", "conflicts", "item-rules", "list-order", "missing-status",
		"move-target", "duplicate-subscription", "builtin-reseed", "builtin-statuses", "authorship", "by-lists", "items-get",
		"create-batch", "update-batch", "delete-batch", "placement", "feed-records", "version",
		"protocol", "many-ids", "concurrent-placement", "fresh-ids", "feed-rules", "watch-order",
		"batch-checks",
	} {
		if !regexp.MustCompile(`(?m)^PASS ` + name + ` \(\d+ms\)$`).MatchString(out) {
			t.Errorf("missing PASS line for %s in:\n%s", name, out)
		}
	}
	if !regexp.MustCompile(`(?m)^\d+ passed, 0 failed, 3 skipped \(`).MatchString(out) || !strings.Contains(out, "SKIP ties") || !strings.Contains(out, "SKIP corrupt-ranks") || !strings.Contains(out, "SKIP respaced-in-batch") {
		t.Errorf("missing summary in:\n%s", out)
	}
	if errOut != "" {
		t.Errorf("stderr must stay quiet without -v, got %q", errOut)
	}
}

func TestListPrintsTheCasesWithoutABackend(t *testing.T) {
	code, out, errOut := runTool("--list")
	if code != exitOK || errOut != "" || out != strings.Join(storetest.CaseNames(), "\n")+"\n" {
		t.Errorf("--list: exit %d, stdout %q, stderr %q; want every case, one per line", code, out, errOut)
	}
	code, out, _ = runTool("--list", "--run", "^(lists|ties)$", filepath.Join(t.TempDir(), "missing"))
	if code != exitOK || out != "lists\nties\n" {
		t.Errorf("--list --run with a missing backend: exit %d, stdout %q; want the selected cases and no backend started", code, out)
	}
	if code, _, errOut := runTool("--list", "--run", "^nonexistent-case$"); code != exitUsage || !strings.Contains(errOut, "matched no cases") {
		t.Errorf("--list matching nothing: exit %d, stderr %q", code, errOut)
	}
}

func TestRunFilterSelectsCases(t *testing.T) {
	code, out, _ := runTool("--run", "^(lists|statuses)$", goodBackend)
	if code != exitOK || !strings.Contains(out, "PASS lists") || !strings.Contains(out, "PASS statuses") || strings.Contains(out, "items") {
		t.Errorf("exit %d, output:\n%s", code, out)
	}
	if !strings.Contains(out, "2 passed, 0 failed") {
		t.Errorf("summary wrong:\n%s", out)
	}
}

func TestBrokenBackendFailsAndNamesTheCase(t *testing.T) {
	t.Setenv(brokenEnv, "1")
	code, out, _ := runTool("--run", "^items$", os.Args[0])
	if code != exitFailure {
		t.Fatalf("exit %d, want 1; output:\n%s", code, out)
	}
	if !regexp.MustCompile(`(?m)^FAIL items \(\d+ms\)$`).MatchString(out) {
		t.Errorf("output does not name the failing case:\n%s", out)
	}
	if !strings.Contains(out, "contract.go:") || !strings.Contains(out, "0 passed, 1 failed") {
		t.Errorf("failure detail or summary missing:\n%s", out)
	}
}

func TestARunCutShortSaysSo(t *testing.T) {
	t.Setenv(brokenEnv, stallMode)
	code, out, _ := runTool("--timeout", "5s", "--run", "^(items|statuses)$", os.Args[0])
	if code != exitFailure || !strings.Contains(out, "FAIL items") {
		t.Fatalf("exit %d, want 1 naming the failed case; output:\n%s", code, out)
	}
	if !strings.Contains(out, "FAIL suite") || !strings.Contains(out, "0 passed, 1 failed") {
		t.Errorf("a run that stopped before its last case must say so:\n%s", out)
	}
}

func TestBrokenBackendDoesNotFailUnrelatedCases(t *testing.T) {
	t.Setenv(brokenEnv, "1")
	code, out, _ := runTool("--run", "^(lists|statuses)$", os.Args[0])
	if code != exitOK {
		t.Errorf("exit %d for cases the broken backend still satisfies:\n%s", code, out)
	}
}

func TestUnstartableBackendFailsEveryCase(t *testing.T) {
	code, out, _ := runTool("--run", "^lists$", filepath.Join(t.TempDir(), "missing"))
	if code != exitFailure || !strings.Contains(out, "FAIL lists") || !strings.Contains(out, "start backend") {
		t.Errorf("exit %d, output:\n%s", code, out)
	}
}

func TestVerboseShowsBackendLogs(t *testing.T) {
	code, out, errOut := runTool("-v", "--run", "^lists$", goodBackend)
	if code != exitOK || !strings.Contains(out, "PASS lists") {
		t.Fatalf("exit %d, output:\n%s", code, out)
	}
	if !strings.Contains(errOut, "backend handshake complete") {
		t.Errorf("-v should print backend and client logs to stderr, got %q", errOut)
	}
}

func TestOptionsReachTheBackend(t *testing.T) {
	dir := t.TempDir()
	code, out, errOut := runTool("--option", "path="+filepath.Join(dir, "custom.db"), "--run", "^statuses$", goodBackend)
	if code != exitOK {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(dir, "custom.db")); err != nil {
		t.Errorf("--option path=... was not honoured by the backend: %v", err)
	}
}

func TestUsageErrors(t *testing.T) {
	cases := map[string][]string{
		"no command":       {},
		"unknown flag":     {"--nope", "cmd"},
		"bad option":       {"--option", "novalue", "cmd"},
		"scratch override": {"--option", "scratch_dir=/x", "cmd"},
		"bad regex":        {"--run", "(", "cmd"},
		"bad timeout":      {"--timeout", "0s", "cmd"},
	}
	for name, args := range cases {
		code, out, errOut := runTool(args...)
		if code != exitUsage || out != "" || !strings.HasPrefix(errOut, "blanc-store-check: ") || !strings.Contains(errOut, "try 'blanc-store-check --help'") {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", name, code, out, errOut)
		}
	}
}

func TestRunMatchingNothingIsAUsageError(t *testing.T) {
	code, _, errOut := runTool("--run", "^nonexistent-case$", goodBackend)
	if code != exitUsage || !strings.Contains(errOut, "matched no cases") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
}

func TestArgumentsAfterTheCommandBelongToTheCommand(t *testing.T) {
	opts, _, err := parseArgs([]string{"-v", "python3", "backend.py", "--verbose", "--run", "x"})
	if err != nil {
		t.Fatal(err)
	}
	if !opts.verbose || opts.pattern != "" || opts.child.Command != "python3" ||
		strings.Join(opts.child.Args, " ") != "backend.py --verbose --run x" {
		t.Errorf("parsed %+v", opts)
	}
}

func TestHelpAndVersion(t *testing.T) {
	for _, arg := range []string{"--help", "-h"} {
		code, out, errOut := runTool(arg)
		if code != exitOK || !strings.HasPrefix(out, "Usage: blanc-store-check") || errOut != "" {
			t.Errorf("%s: exit %d, stderr %q", arg, code, errOut)
		}
	}
	code, out, _ := runTool("--version")
	if code != exitOK || out != "blanc-store-check dev\n" {
		t.Errorf("--version: exit %d, %q", code, out)
	}
}
