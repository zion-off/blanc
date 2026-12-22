package cli

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/cli/render"
)

func Run(ctx context.Context, deps Deps, args []string) int {
	a := &application{Deps: deps}
	err := a.dispatch(ctx, args)
	a.report(err)
	return exitCode(ctx, err)
}

type application struct {
	Deps
}

func (a *application) report(err error) {
	if err == nil || silent(err) {
		return
	}
	style := render.Style{Color: render.ColorEnabled(a.Env.StderrTTY, a.Env.Getenv)}
	for _, line := range messages(err) {
		fmt.Fprintf(a.Env.Stderr, "%s %s\n", style.Error("blanc:"), line)
	}
}

func (a *application) dispatch(ctx context.Context, args []string) error {
	root, rest, err := a.parseRoot(args)
	if err != nil {
		return err
	}
	if root.global.Version {
		return a.printVersion()
	}
	if root.global.Help {
		writeRootHelp(a.Env.Stdout, a.Registry)
		return nil
	}
	if len(rest) == 0 {
		if root.json {
			return usagef("--json applies only to commands that print data; run 'blanc COMMAND --json'")
		}
		return a.openInteractive(ctx, root.global, root.launch)
	}
	if used := root.launch.used(); len(used) > 0 {
		return usagef("%s applies only to the interactive view, not to '%s'; run 'blanc' without a command", strings.Join(used, ", "), rest[0])
	}
	if rest[0] == "help" {
		return a.help(rest[1:])
	}
	return a.runCommand(ctx, root, rest)
}

func (a *application) printVersion() error {
	_, err := fmt.Fprintf(a.Env.Stdout, "blanc %s\n", a.Version)
	return err
}

type rootOptions struct {
	global Global
	launch launchFlags
	json   bool
}

func (a *application) parseRoot(args []string) (rootOptions, []string, error) {
	var root rootOptions
	fs := quietFlagSet("blanc")
	fs.SetInterspersed(false)
	root.global.Bind(fs)
	root.launch.Bind(fs)
	fs.BoolVar(&root.json, "json", false, "print JSON")
	if err := fs.Parse(args); err != nil {
		return root, nil, usagef("%v; try 'blanc --help'", err)
	}
	root.launch.capture(fs)
	return root, fs.Args(), nil
}

func (a *application) openInteractive(ctx context.Context, global Global, flags launchFlags) (err error) {
	if !a.Env.StdinTTY || !a.Env.StdoutTTY {
		writeRootHelp(a.Env.Stderr, a.Registry)
		return errUsagePrinted
	}
	cfg, err := a.Config.Load(global)
	if err != nil {
		return err
	}
	global.Author = cfg.User.String()
	view, err := resolveView(flags, cfg.Views)
	if err != nil {
		return err
	}
	sess := newSession(a.Opener, OpenRequest{Global: global})
	defer sess.closeInto(&err)
	rt, err := sess.Runtime(ctx)
	if err != nil {
		return err
	}
	return a.TUI.Launch(ctx, rt, view)
}

func (a *application) help(topic []string) error {
	out := a.Env.Stdout
	switch {
	case len(topic) == 0:
		writeRootHelp(out, a.Registry)
	case a.Registry.find(strings.Join(topic, " ")) != nil:
		a.commandHelp(out, a.Registry.find(strings.Join(topic, " ")))
	case len(a.Registry.group(topic[0])) > 0 && len(topic) == 1:
		writeGroupHelp(out, topic[0], a.Registry.group(topic[0]))
	default:
		return usagef("unknown command '%s'; try 'blanc --help'", strings.Join(topic, " "))
	}
	return nil
}

func (a *application) commandHelp(w io.Writer, b *bound) {
	writeCommandHelp(w, b, a.Registry.group(b.spec.Name))
}

func (a *application) runCommand(ctx context.Context, root rootOptions, args []string) (err error) {
	b, operands := a.Registry.resolve(args)
	if b == nil {
		return a.unresolved(args)
	}
	cmdArgs, err := b.parse(operands)
	if err != nil {
		return err
	}
	if b.global.Version {
		return a.printVersion()
	}
	if b.global.Help {
		a.commandHelp(a.Env.Stdout, b)
		return nil
	}
	if root.json {
		if err := b.enableJSON(); err != nil {
			return err
		}
	}
	if err := b.checkArity(cmdArgs, a.Registry.group(b.spec.Name)); err != nil {
		return err
	}
	merged := root.global.Merge(b.global)
	sess := newSession(a.Opener, OpenRequest{Global: merged, MirrorLogs: merged.Verbose, Sweep: startupSweep(b.cmd)})
	defer sess.closeInto(&err)
	call := &Call{Args: cmdArgs, Flags: b.fs, Global: merged, Env: a.Env, session: sess, loader: a.Config, plugins: a.Plugins, keys: a.Keys, repos: a.PluginRepo, editor: a.ConfigEditor, updater: a.Updater}
	printer := &stderrPrinter{w: a.Env.Stderr}
	return b.cmd.Run(app.WithFailedChecks(app.WithProgress(ctx, printer.report), printer.failedCheck), call)
}

func (a *application) unresolved(args []string) error {
	members := a.Registry.group(args[0])
	if len(members) == 0 {
		return usagef("unknown command '%s'; try 'blanc --help'", args[0])
	}
	asked := groupFlags(args[1:])
	if asked.Version {
		return a.printVersion()
	}
	if asked.Help {
		writeGroupHelp(a.Env.Stdout, args[0], members)
		return nil
	}
	if len(args) > 1 && !isFlag(args[1]) {
		return usagef("unknown command '%s %s'; try 'blanc %s --help'", args[0], args[1], args[0])
	}
	writeGroupHelp(a.Env.Stderr, args[0], members)
	return errUsagePrinted
}

func groupFlags(args []string) Global {
	fs := quietFlagSet("group")
	var g Global
	g.Bind(fs)
	_ = fs.Parse(args)
	return g
}

func isFlag(arg string) bool { return len(arg) > 1 && arg[0] == '-' }

type stderrPrinter struct {
	mu sync.Mutex
	w  io.Writer
}

func (p *stderrPrinter) report(r app.Report) {
	p.mu.Lock()
	defer p.mu.Unlock()
	fmt.Fprintln(p.w, r.String())
}

func (p *stderrPrinter) failedCheck(f app.FailedCheck) {
	p.mu.Lock()
	defer p.mu.Unlock()
	fmt.Fprintf(p.w, "blanc: %s\n", f)
}
