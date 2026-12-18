package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/pflag"

	"github.com/zion-off/blanc/internal/cli/render"
)

type keyView struct {
	Action      string   `json:"action"`
	Keys        []string `json:"keys"`
	Description string   `json:"description"`
	Overridden  bool     `json:"overridden"`
}

type keys struct{ jsonFlag }

func (c *keys) Spec() Spec {
	return Spec{
		Name:    "keys",
		Summary: "list the interactive view's actions with their effective keys",
		Notes:   "Keys come from the [keys] table of the config file; the rest are defaults.",
		MaxArgs: 0,
	}
}

func (c *keys) Bind(fs *pflag.FlagSet) { c.bindJSON(fs) }

func (c *keys) Run(_ context.Context, call *Call) error {
	cfg, err := call.LoadConfig()
	if err != nil {
		return err
	}
	writeWarnings(call.Env.Stderr, cfg.Warnings)
	bindings := call.KeyCatalog().Bindings(cfg.Keys)
	views := make([]keyView, 0, len(bindings))
	for _, b := range bindings {
		views = append(views, keyView{Action: b.Action, Keys: nonNil(b.Keys), Description: b.Description, Overridden: b.Overridden})
	}
	if c.JSON {
		return call.WriteJSON(views)
	}
	table := render.Table{Headers: []string{"action", "keys", "description", "overridden"}}
	for _, v := range views {
		table.Rows = append(table.Rows, []string{v.Action, strings.Join(v.Keys, ","), v.Description, fmt.Sprint(v.Overridden)})
	}
	return call.WriteTable(table)
}
