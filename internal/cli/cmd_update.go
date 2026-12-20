package cli

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/spf13/pflag"

	"github.com/zion-off/blanc/internal/selfupdate"
)

type update struct{ release string }

func (c *update) Spec() Spec {
	return Spec{
		Name:    "update",
		Summary: "update blanc to the latest release",
		Notes:   "Fetches install.sh from the blanc repository and runs it for the install prefix of the running blanc, which is the directory above its bin directory. That updates blanc, its store tools and its man page, like running the install script again. A release that is already installed is reported and left alone. --release installs that release instead, which also downgrades. Plugins are not touched; use 'blanc plugins update'. A blanc that Homebrew or Nix manages is refused. A configuration file that cannot be read does not stop the update; it only turns off logging to the log file.",
		MaxArgs: 0,
	}
}

func (c *update) Bind(fs *pflag.FlagSet) {
	fs.StringVar(&c.release, "release", "", "install release `VERSION` instead of the latest")
}

func (c *update) Run(ctx context.Context, call *Call) error {
	log, closeLog := c.openLog(call)
	defer closeLog()
	return call.updater(call.Env, log).Update(ctx, selfupdate.Request{Release: c.release, Quiet: call.Global.Quiet})
}

func (c *update) openLog(call *Call) (*slog.Logger, func()) {
	cfg, err := call.LoadConfig()
	if err != nil {
		fmt.Fprintf(call.Env.Stderr, "blanc: warning: %v; updating without logging to a file\n", err)
		return slog.New(slog.DiscardHandler), func() {}
	}
	writeWarnings(call.Env.Stderr, cfg.Warnings)
	log, closer := call.openLog(cfg)
	return log, func() { closer.Close() }
}
