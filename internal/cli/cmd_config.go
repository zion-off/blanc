package cli

import (
	"context"

	"github.com/spf13/pflag"
)

type configShow struct{ jsonFlag }

func (c *configShow) Spec() Spec {
	return Spec{
		Name:    "config show",
		Summary: "print the resolved configuration without opening the store",
		Notes:   "Values of options whose name contains password, secret, token or key are masked. Each plugin is listed with its path, timeout, menu timeout, version, protocol version, subscriptions and any problem; a plugin is asked describe when its cached answer is missing or out of date.",
		MaxArgs: 0,
	}
}

func (c *configShow) Bind(fs *pflag.FlagSet) { c.bindJSON(fs) }

func (c *configShow) Run(ctx context.Context, call *Call) error {
	cfg, err := call.LoadConfig()
	if err != nil {
		return err
	}
	writeWarnings(call.Env.Stderr, cfg.Warnings)
	view := newConfigView(cfg, call.Plugins(ctx, cfg))
	if c.JSON {
		return call.WriteJSON(view)
	}
	return call.WriteFields(view.fields())
}
