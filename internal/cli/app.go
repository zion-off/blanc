package cli

import (
	"context"
	"fmt"
	"strings"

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
	fmt.Fprintf(a.Env.Stderr, "%s %s\n", style.Error("blanc:"), message(err))
}

func (a *application) dispatch(ctx context.Context, args []string) error {
	root, rest, err := a.parseRoot(args)
	if err != nil {
		return err
	}
	if root.version {
		fmt.Fprintf(a.Env.Stdout, "blanc %s\n", a.Version)
		return nil
	}
	if root.global.Help {
		writeRootHelp(a.Env.Stdout, a.Registry)
		return nil
	}
	if len(rest) == 0 {
		return a.openInteractive(ctx, root.global, root.launch)
	}
	if used := root.launch.used(); len(used) > 0 {
		return usagef("%s applies only to the interactive view, not to '%s'; run 'blanc' without a command", strings.Join(used, ", "), rest[0])
	}
	if rest[0] == "help" {
		return a.help(rest[1:])
	}
	return a.runCommand(ctx, root.global, rest)
}

type rootOptions struct {
	global  Global
	launch  launchFlags
	version bool
}

func (a *application) parseRoot(args []string) (rootOptions, []string, error) {
	var root rootOptions
	fs := quietFlagSet("blanc")
	fs.SetInterspersed(false)
	root.global.Bind(fs)
	root.launch.Bind(fs)
	fs.BoolVar(&root.version, "version", false, "print the version")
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
	view, err := resolveView(flags, cfg.Views)
	if err != nil {
		return err
	}
	sess := newSession(a.Opener, global, false)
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
		writeCommandHelp(out, a.Registry.find(strings.Join(topic, " ")))
	case len(a.Registry.group(topic[0])) > 0 && len(topic) == 1:
		writeGroupHelp(out, topic[0], a.Registry.group(topic[0]))
	default:
		return usagef("unknown command '%s'; try 'blanc --help'", strings.Join(topic, " "))
	}
	return nil
}

func (a *application) runCommand(ctx context.Context, global Global, args []string) (err error) {
	b, operands := a.Registry.resolve(args)
	if b == nil {
		return a.unresolved(args)
	}
	cmdArgs, err := b.parse(operands)
	if err != nil {
		return err
	}
	if b.global.Help {
		writeCommandHelp(a.Env.Stdout, b)
		return nil
	}
	if err := b.checkArity(cmdArgs); err != nil {
		return err
	}
	merged := global.Merge(b.global)
	sess := newSession(a.Opener, merged, merged.Verbose)
	defer sess.closeInto(&err)
	call := &Call{Args: cmdArgs, Flags: b.fs, Global: merged, Env: a.Env, session: sess, loader: a.Config, keys: a.Keys}
	return b.cmd.Run(ctx, call)
}

func (a *application) unresolved(args []string) error {
	members := a.Registry.group(args[0])
	if len(members) == 0 {
		return usagef("unknown command '%s'; try 'blanc --help'", args[0])
	}
	if wantsHelp(args[1:]) {
		writeGroupHelp(a.Env.Stdout, args[0], members)
		return nil
	}
	if len(args) > 1 && !isFlag(args[1]) {
		return usagef("unknown command '%s %s'; try 'blanc %s --help'", args[0], args[1], args[0])
	}
	writeGroupHelp(a.Env.Stderr, args[0], members)
	return errUsagePrinted
}

func wantsHelp(args []string) bool {
	fs := quietFlagSet("help")
	var g Global
	g.Bind(fs)
	_ = fs.Parse(args)
	return g.Help
}

func isFlag(arg string) bool { return len(arg) > 1 && arg[0] == '-' }
