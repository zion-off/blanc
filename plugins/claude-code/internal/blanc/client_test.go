package blanc_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"strings"
	"testing"

	"github.com/zion-off/blanc/plugins/claude-code/internal/blanc"
	"github.com/zion-off/blanc/plugins/claude-code/internal/execx"
	"github.com/zion-off/blanc/plugins/claude-code/internal/protocol"
)

type fakeRunner struct {
	commands []execx.Command
	result   execx.Result
	err      error
}

func (f *fakeRunner) Run(_ context.Context, cmd execx.Command) (execx.Result, error) {
	f.commands = append(f.commands, cmd)
	return f.result, f.err
}

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestClient_EditsThroughTheBlancCommand(t *testing.T) {
	tests := []struct {
		name string
		call func(*blanc.Client) error
		want []string
	}{
		{"assign an item", func(c *blanc.Client) error {
			return c.Assign(context.Background(), blanc.Ref{Kind: protocol.KindItem, ID: 12}, "claude:abc")
		}, []string{"item", "edit", "12", "--quiet", "--assignee", "claude:abc"}},
		{"set a list's metadata", func(c *blanc.Client) error {
			return c.SetMeta(context.Background(), blanc.Ref{Kind: protocol.KindList, ID: 3}, "claude.delivery", "written")
		}, []string{"list", "edit", "3", "--quiet", "--meta", "claude.delivery=written"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner := &fakeRunner{}
			if err := tt.call(blanc.NewClient("/bin/blanc", runner, quiet())); err != nil {
				t.Fatal(err)
			}
			if len(runner.commands) != 1 || runner.commands[0].Name != "/bin/blanc" || !reflect.DeepEqual(runner.commands[0].Args, tt.want) {
				t.Errorf("commands = %+v", runner.commands)
			}
		})
	}
}

func TestClient_AFailedEditNamesTheRecord(t *testing.T) {
	runner := &fakeRunner{err: errors.New("boom")}
	err := blanc.NewClient("blanc", runner, quiet()).Assign(context.Background(), blanc.Ref{Kind: protocol.KindItem, ID: 9}, "x")
	if err == nil || !errors.Is(err, runner.err) {
		t.Fatalf("error = %v", err)
	}
	if got := err.Error(); got != "edit item 9: boom" {
		t.Errorf("error = %q", got)
	}
}

type scriptedRunner struct {
	outputs map[string]string
	args    [][]string
}

func (s *scriptedRunner) Run(_ context.Context, cmd execx.Command) (execx.Result, error) {
	s.args = append(s.args, cmd.Args)
	return execx.Result{Stdout: []byte(s.outputs[strings.Join(cmd.Args, " ")])}, nil
}

func TestClient_ReadsActiveAndArchivedListsAsJSONWithOneCommand(t *testing.T) {
	runner := &scriptedRunner{outputs: map[string]string{
		"list ls --all --json": `[{"id":3,"name":"Work","meta":{"claude.cwd":"/w"},"open":1},{"id":4,"name":"Old","archived":true,"meta":{"claude.cwd":"/old"}}]`,
	}}
	lists, err := blanc.NewClient("blanc", runner, quiet()).Lists(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(lists) != 2 || lists[0].ID != 3 || lists[0].Meta["claude.cwd"] != "/w" || lists[1].ID != 4 || lists[1].Meta["claude.cwd"] != "/old" {
		t.Errorf("lists = %+v", lists)
	}
	if len(runner.args) != 1 {
		t.Errorf("ran %d blanc commands, want one: %v", len(runner.args), runner.args)
	}
}

func TestClient_InvalidListOutputIsAnError(t *testing.T) {
	runner := &fakeRunner{result: execx.Result{Stdout: []byte("nope")}}
	if _, err := blanc.NewClient("blanc", runner, quiet()).Lists(context.Background()); err == nil {
		t.Error("expected an error")
	}
}
