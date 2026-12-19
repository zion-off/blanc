package plugins

import (
	"context"
	"errors"
	"fmt"
)

type Described struct {
	ProtocolVersion int
	Version         string
}

func (d Described) Supported() bool { return d.ProtocolVersion == ProtocolVersion }

func Describe(ctx context.Context, path string, env []string) (Described, error) {
	ctx, cancel := context.WithTimeout(ctx, describeTimeout)
	defer cancel()
	res, err := processExecutor{}.execute(ctx, invocation{path: path, args: []string{"describe"}, env: env})
	switch {
	case ctx.Err() != nil:
		return Described{}, fmt.Errorf("describe: %w", ctx.Err())
	case err != nil:
		if line := firstLine(res.stderr); line != "" {
			return Described{}, fmt.Errorf("describe: %s", line)
		}
		return Described{}, fmt.Errorf("describe: %w", err)
	case res.truncated:
		return Described{}, errors.New("describe: output is too large")
	}
	a, err := parseAnswer(res.stdout)
	if err != nil {
		return Described{}, fmt.Errorf("describe: %s", describeOutputError(err))
	}
	return Described{ProtocolVersion: protocolOf(a), Version: firstLine(a.Version)}, nil
}
