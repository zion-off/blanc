package process

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/zion-off/blanc/plugins/claude-code/internal/execx"
)

type Ancestry struct{ runner execx.Runner }

func NewAncestry(runner execx.Runner) Ancestry { return Ancestry{runner: runner} }

func (a Ancestry) Descends(ctx context.Context, pid, ancestor int) (bool, error) {
	result, err := a.runner.Run(ctx, execx.Command{Name: "ps", Args: []string{"-A", "-o", "pid=", "-o", "ppid="}})
	if err != nil {
		return false, fmt.Errorf("list processes: %w", err)
	}
	parents := parseParents(string(result.Stdout))
	if _, ok := parents[pid]; !ok {
		return false, fmt.Errorf("process %d is not in the process list", pid)
	}
	for range len(parents) {
		parent, ok := parents[pid]
		if !ok || parent <= 0 {
			return false, nil
		}
		if parent == ancestor {
			return true, nil
		}
		pid = parent
	}
	return false, nil
}

func parseParents(out string) map[int]int {
	parents := map[int]int{}
	for line := range strings.Lines(out) {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		pid, pidErr := strconv.Atoi(fields[0])
		parent, parentErr := strconv.Atoi(fields[1])
		if pidErr == nil && parentErr == nil {
			parents[pid] = parent
		}
	}
	return parents
}
