package plugins

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestSet_StatusDescribesEveryPluginAndReportsProblems(t *testing.T) {
	exec := replying(map[string]verbReplies{
		"blanc-plugin-claude": {"describe": stdout(`{"version":"0.3.1","subscribe":["list.updated"],"check":["item.updated"]}`)},
		"blanc-plugin-future": {"describe": stdout(`{"protocol_version":2,"subscribe":[{"event":"item.created"}]}`)},
	})
	set, _ := testSet(exec, Spec{Name: "claude", Timeout: 5 * time.Second, MenuLimit: 2 * time.Second, CheckLimit: 3 * time.Second}, Spec{Name: "missing"}, Spec{Name: "future"})
	got := set.Status(context.Background())
	if len(got) != 3 {
		t.Fatalf("status = %+v", got)
	}
	claude, missing, future := got[0], got[1], got[2]
	if claude.Name != "claude" || claude.Path != "/p/blanc-plugin-claude" || claude.Timeout != 5*time.Second || claude.MenuTimeout != 2*time.Second || claude.CheckTimeout != 3*time.Second || claude.Version != "0.3.1" ||
		claude.ProtocolVersion != 1 || !slices.Equal(claude.Subscribe, []string{"list.updated"}) || !slices.Equal(claude.Check, []string{"item.updated"}) || claude.Problem != "" {
		t.Errorf("claude = %+v", claude)
	}
	if missing.Path != "" || missing.Timeout != DefaultTimeout || missing.MenuTimeout != DefaultMenuTimeout || missing.CheckTimeout != DefaultCheckTimeout || !strings.Contains(missing.Problem, "not found") {
		t.Errorf("missing = %+v", missing)
	}
	if future.ProtocolVersion != 2 || future.Problem != "protocol version 2 is not supported" || future.Subscribe != nil {
		t.Errorf("future = %+v", future)
	}
	if verbs := exec.verbs("/p/blanc-plugin-missing"); len(verbs) != 0 {
		t.Errorf("ran a missing plugin: %q", verbs)
	}
	if verbs := exec.verbs("/p/blanc-plugin-future"); strings.Join(verbs, ",") != "describe" {
		t.Errorf("calls to a plugin of another protocol version = %q", verbs)
	}
}
