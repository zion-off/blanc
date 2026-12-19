package plugins

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
)

type Described struct {
	ProtocolVersion int
	Version         string
}

func (d Described) Supported() bool { return d.ProtocolVersion == ProtocolVersion }

func Describe(ctx context.Context, path string, env []string, log *slog.Logger) (Described, error) {
	ctx, cancel := context.WithTimeout(ctx, describeTimeout)
	defer cancel()
	out := newOutput(stdoutLimit, loggedReports{ctx: ctx, log: log, attrs: []any{"path", path, "verb", "describe"}})
	res, err := processExecutor{}.execute(ctx, invocation{path: path, args: []string{"describe"}, env: env, stdout: out})
	value, decodeErr := out.close()
	switch {
	case ctx.Err() != nil:
		return Described{}, fmt.Errorf("describe: %w", ctx.Err())
	case err != nil:
		if line := firstLine(res.stderr); line != "" {
			return Described{}, fmt.Errorf("describe: %s", line)
		}
		return Described{}, fmt.Errorf("describe: %w", err)
	case out.cut:
		return Described{}, errors.New("describe: output is too large")
	case decodeErr != nil:
		return Described{}, fmt.Errorf("describe: %s", describeOutputError(decodeErr))
	}
	a, err := parseAnswer(value)
	if err != nil {
		return Described{}, fmt.Errorf("describe: %s", describeOutputError(err))
	}
	return Described{ProtocolVersion: protocolOf(a), Version: firstLine(a.Version)}, nil
}
