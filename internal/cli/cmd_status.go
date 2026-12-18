package cli

import (
	"context"
	"fmt"

	"github.com/spf13/pflag"

	"github.com/zion-off/blanc/internal/cli/render"
	"github.com/zion-off/blanc/internal/domain"
)

type statusLs struct{ jsonFlag }

func (c *statusLs) Spec() Spec {
	return Spec{Name: "status ls", Summary: "show the built-in and custom statuses", MaxArgs: 0}
}

func (c *statusLs) Bind(fs *pflag.FlagSet) { c.bindJSON(fs) }

func (c *statusLs) Run(ctx context.Context, call *Call) error {
	svc, err := call.Services(ctx)
	if err != nil {
		return err
	}
	statuses, err := svc.Statuses.All(ctx)
	if err != nil {
		return err
	}
	if c.JSON {
		views := make([]statusView, 0, len(statuses))
		for _, s := range statuses {
			views = append(views, newStatusView(s))
		}
		return call.WriteJSON(views)
	}
	table := render.Table{Headers: []string{"key", "name", "category", "builtin"}}
	for _, s := range statuses {
		table.Rows = append(table.Rows, []string{s.Key, s.Name, string(s.Category), fmt.Sprint(s.Builtin)})
	}
	return call.WriteTable(table)
}

type statusAdd struct {
	jsonFlag
	name     string
	category string
}

func (c *statusAdd) Spec() Spec {
	return Spec{Name: "status add", Args: "KEY", Summary: "add a custom status", MinArgs: 1, MaxArgs: 1}
}

func (c *statusAdd) Bind(fs *pflag.FlagSet) {
	fs.StringVar(&c.name, "name", "", "display `NAME` (default: the key)")
	fs.StringVarP(&c.category, "category", "c", string(domain.CategoryOpen), "`CATEGORY`: open, active or closed (default open)")
	c.bindJSON(fs)
}

func (c *statusAdd) Run(ctx context.Context, call *Call) error {
	category, err := domain.ParseCategory(c.category)
	if err != nil {
		return err
	}
	svc, err := call.Services(ctx)
	if err != nil {
		return err
	}
	status, err := svc.Statuses.Add(ctx, call.Args[0], c.name, category)
	if err != nil {
		return err
	}
	return call.Result(c.JSON, newStatusView(status), []string{status.Key}, fmt.Sprintf("added status %s (%s)", status.Key, status.Category))
}

type statusRm struct{}

func (c *statusRm) Spec() Spec {
	return Spec{Name: "status rm", Args: "KEY", Summary: "remove a custom status that no item uses", MinArgs: 1, MaxArgs: 1}
}

func (c *statusRm) Bind(fs *pflag.FlagSet) {}

func (c *statusRm) Run(ctx context.Context, call *Call) error {
	svc, err := call.Services(ctx)
	if err != nil {
		return err
	}
	if err := svc.Statuses.Remove(ctx, call.Args[0]); err != nil {
		return withHint(err, statusHint)
	}
	call.Confirm("removed status %s", call.Args[0])
	return nil
}
