package cli_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/cli"
)

func TestStatusLifecycle(t *testing.T) {
	h := newHarness(t)
	out := h.must("status", "ls")
	for _, want := range []string{"todo\tTo do\topen\ttrue", "in-progress\tIn progress\tactive\ttrue", "done\tDone\tclosed\ttrue"} {
		if !strings.Contains(out, want) {
			t.Errorf("status ls lacks %q:\n%s", want, out)
		}
	}

	if out := h.must("status", "add", "in-review", "--name", "In review", "-c", "active"); out != "in-review\n" {
		t.Errorf("add output = %q", out)
	}
	if out := h.must("status", "ls"); !strings.Contains(out, "in-review\tIn review\tactive\tfalse") {
		t.Errorf("custom status missing:\n%s", out)
	}

	h.must("list", "add", "Work")
	h.must("item", "add", "Work", "x", "-s", "in-review")
	h.expectExit(cli.ExitFailure, "status", "rm", "in-review")
	if !strings.Contains(h.Err.String(), "in use") {
		t.Errorf("stderr = %q", h.Err)
	}
	h.must("item", "set-status", "1", "todo")
	h.must("status", "rm", "in-review")
}

func TestStatusErrors(t *testing.T) {
	h := newHarness(t)
	h.expectExit(cli.ExitUsage, "status", "add", "Bad Key")
	h.expectExit(cli.ExitUsage, "status", "add", "ok", "--category", "weird")
	h.expectExit(cli.ExitFailure, "status", "add", "todo")
	h.expectExit(cli.ExitUsage, "status", "rm", "todo")
	h.expectExit(cli.ExitFailure, "status", "rm", "ghost")
	if !strings.Contains(h.Err.String(), "run 'blanc status ls'") {
		t.Errorf("stderr = %q", h.Err)
	}
}

func TestStatusLsJSON(t *testing.T) {
	h := newHarness(t)
	var got []map[string]any
	if err := json.Unmarshal([]byte(h.must("status", "ls", "--json")), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 5 || got[0]["key"] != "todo" || got[0]["builtin"] != true {
		t.Errorf("json = %v", got)
	}
}

func TestWatchStreamsChangesAndExits130OnInterrupt(t *testing.T) {
	h := newHarness(t)
	h.must("list", "add", "Work")
	h.must("list", "add", "Other")

	watcher := newHarness(t)
	watcher.dbPath, watcher.opener = h.dbPath, h.opener
	watcher.resetIO()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan int, 1)
	go func() { done <- watcher.runCtx(ctx, "watch", "Work") }()

	writer := newHarness(t)
	writer.dbPath, writer.opener = h.dbPath, h.opener
	deadline := time.After(20 * time.Second)
	for !strings.Contains(watcherOut(watcher), "item\tcreated\t1\t1") {
		writer.must("item", "add", "Work", "ping")
		writer.must("item", "add", "Other", "ignored")
		select {
		case <-deadline:
			t.Fatalf("no change streamed; stdout = %q stderr = %q", watcherOut(watcher), watcher.Err)
		case <-time.After(100 * time.Millisecond):
		}
	}
	if strings.Contains(watcherOut(watcher), "\t2\t") {
		t.Errorf("change in another list leaked: %q", watcherOut(watcher))
	}

	cancel()
	select {
	case code := <-done:
		if code != cli.ExitInterrupted {
			t.Errorf("exit = %d, want %d", code, cli.ExitInterrupted)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("watch did not stop after interrupt")
	}
}

func watcherOut(h *harness) string { return h.Out.String() }

func TestWatchJSONLines(t *testing.T) {
	h := newHarness(t)
	h.must("list", "add", "Work")
	watcher := newHarness(t)
	watcher.dbPath, watcher.opener = h.dbPath, h.opener
	watcher.resetIO()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go watcher.runCtx(ctx, "watch", "--json")

	deadline := time.After(20 * time.Second)
	for !strings.Contains(watcherOut(watcher), `"entity":"item"`) {
		h.must("item", "add", "Work", "ping")
		select {
		case <-deadline:
			t.Fatalf("no json line; stdout = %q", watcherOut(watcher))
		case <-time.After(100 * time.Millisecond):
		}
	}
	line := strings.SplitN(watcherOut(watcher), "\n", 2)[0]
	var change map[string]any
	if err := json.Unmarshal([]byte(line), &change); err != nil {
		t.Fatalf("line %q is not JSON: %v", line, err)
	}
	if change["op"] != "created" {
		t.Errorf("change = %v", change)
	}
}

func TestWatchJSONNamesTheListAMovedItemLeft(t *testing.T) {
	h := newHarness(t)
	h.must("list", "add", "Work")
	h.must("list", "add", "Home")
	watcher := newHarness(t)
	watcher.dbPath, watcher.opener = h.dbPath, h.opener
	watcher.resetIO()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go watcher.runCtx(ctx, "watch", "--json")
	deadline := time.After(20 * time.Second)
	for !strings.Contains(watcherOut(watcher), `"entity":"item"`) {
		h.must("item", "add", "Work", "ping")
		select {
		case <-deadline:
			t.Fatalf("no json line; stdout = %q", watcherOut(watcher))
		case <-time.After(100 * time.Millisecond):
		}
	}

	id := strings.TrimSpace(h.must("item", "add", "Work", "mover"))
	h.must("item", "mv", id, "--list", "Home")
	h.must("item", "edit", id, "--title", "moved")
	var changes []map[string]any
	for len(changes) < 3 {
		select {
		case <-deadline:
			t.Fatalf("want 3 changes of item %s; stdout = %q", id, watcherOut(watcher))
		case <-time.After(20 * time.Millisecond):
		}
		changes = changesOf(t, watcherOut(watcher), id)
	}
	if move := changes[1]; move["op"] != "updated" || move["list_id"] != 2.0 || move["previous_list_id"] != 1.0 {
		t.Errorf("move = %v, want one change under list 2 that names list 1 as the previous list", move)
	}
	if edit, ok := changes[2]["previous_list_id"]; ok {
		t.Errorf("an edit within the list carries previous_list_id %v", edit)
	}
}

// changesOf returns the JSON lines of out about the item with the id.
func changesOf(t *testing.T, out, id string) []map[string]any {
	t.Helper()
	var changes []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		var change map[string]any
		if err := json.Unmarshal([]byte(line), &change); err != nil {
			t.Fatalf("line %q is not JSON: %v", line, err)
		}
		if change["entity"] == "item" && change["ref"] == id {
			changes = append(changes, change)
		}
	}
	return changes
}

func TestWatchUnknownListFails(t *testing.T) {
	h := newHarness(t)
	h.expectExit(cli.ExitFailure, "watch", "ghost")
}
