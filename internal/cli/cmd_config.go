package cli

import (
	"context"
	"fmt"

	"github.com/spf13/pflag"
)

type configShow struct{ jsonFlag }

func (c *configShow) Spec() Spec {
	return Spec{
		Name:    "config show",
		Summary: "print the resolved configuration without opening the store",
		Notes:   "Values of options whose name contains password, secret, token or key are masked.",
		MaxArgs: 0,
	}
}

func (c *configShow) Bind(fs *pflag.FlagSet) { c.bindJSON(fs) }

func (c *configShow) Run(_ context.Context, call *Call) error {
	cfg, err := call.LoadConfig()
	if err != nil {
		return err
	}
	for _, warning := range cfg.Warnings {
		fmt.Fprintf(call.Env.Stderr, "blanc: warning: %s\n", warning)
	}
	view := newConfigView(cfg)
	if c.JSON {
		return call.WriteJSON(view)
	}
	return call.WriteFields(view.fields())
}
