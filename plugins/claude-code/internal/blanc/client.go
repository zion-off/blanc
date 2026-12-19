package blanc

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"

	"github.com/zion-off/blanc/plugins/claude-code/internal/execx"
	"github.com/zion-off/blanc/plugins/claude-code/internal/protocol"
)

type Ref struct {
	Kind protocol.Kind
	ID   int64
}

func (r Ref) String() string { return fmt.Sprintf("%s %d", r.Kind, r.ID) }

type List struct {
	ID   int64             `json:"id"`
	Name string            `json:"name"`
	Meta map[string]string `json:"meta"`
}

type Client struct {
	bin    string
	runner execx.Runner
	log    *slog.Logger
}

func NewClient(bin string, runner execx.Runner, log *slog.Logger) *Client {
	return &Client{bin: bin, runner: runner, log: log}
}

func (c *Client) Assign(ctx context.Context, ref Ref, assignee string) error {
	return c.edit(ctx, ref, "--assignee", assignee)
}

func (c *Client) SetMeta(ctx context.Context, ref Ref, key, value string) error {
	return c.edit(ctx, ref, "--meta", key+"="+value)
}

func (c *Client) Lists(ctx context.Context) ([]List, error) {
	active, err := c.lists(ctx, "list", "ls", "--json")
	if err != nil {
		return nil, err
	}
	archived, err := c.lists(ctx, "list", "ls", "--archived", "--json")
	if err != nil {
		return nil, err
	}
	return append(active, archived...), nil
}

func (c *Client) lists(ctx context.Context, args ...string) ([]List, error) {
	result, err := c.runner.Run(ctx, execx.Command{Name: c.bin, Args: args})
	if err != nil {
		return nil, fmt.Errorf("list the lists: %w", err)
	}
	var lists []List
	if err := json.Unmarshal(result.Stdout, &lists); err != nil {
		return nil, fmt.Errorf("parse the lists: %w", err)
	}
	return lists, nil
}

func (c *Client) edit(ctx context.Context, ref Ref, args ...string) error {
	full := append([]string{string(ref.Kind), "edit", strconv.FormatInt(ref.ID, 10), "--quiet"}, args...)
	if _, err := c.runner.Run(ctx, execx.Command{Name: c.bin, Args: full}); err != nil {
		c.log.Error("blanc command failed", "target", ref.String(), "args", full, "error", err)
		return fmt.Errorf("edit %s: %w", ref, err)
	}
	c.log.Info("blanc command ran", "target", ref.String(), "args", full)
	return nil
}
