package process_test

import (
	"context"
	"errors"
	"testing"

	"github.com/zion-off/blanc/plugins/claude-code/internal/execx"
	"github.com/zion-off/blanc/plugins/claude-code/internal/process"
)

type fakeRunner struct {
	out string
	err error
}

func (f fakeRunner) Run(context.Context, execx.Command) (execx.Result, error) {
	return execx.Result{Stdout: []byte(f.out)}, f.err
}

func TestDescends(t *testing.T) {
	const table = "    1     0\n  100     1\n  200   100\n  300   200\n  400     1\n"
	for name, tc := range map[string]struct {
		pid, ancestor int
		want          bool
	}{
		"parent":      {300, 200, true},
		"grandparent": {300, 100, true},
		"unrelated":   {400, 100, false},
		"itself":      {300, 300, false},
		"child":       {100, 300, false},
	} {
		got, err := process.NewAncestry(fakeRunner{out: table}).Descends(context.Background(), tc.pid, tc.ancestor)
		if err != nil || got != tc.want {
			t.Errorf("%s: Descends(%d, %d) = %v, %v", name, tc.pid, tc.ancestor, got, err)
		}
	}
}

func TestDescends_CannotTell(t *testing.T) {
	for name, runner := range map[string]fakeRunner{
		"ps fails":        {err: errors.New("no ps")},
		"process missing": {out: "1 0\n"},
	} {
		if _, err := process.NewAncestry(runner).Descends(context.Background(), 300, 100); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}
