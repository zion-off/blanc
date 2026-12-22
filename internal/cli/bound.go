package cli

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/spf13/pflag"
)

type bound struct {
	cmd    Command
	spec   Spec
	local  *pflag.FlagSet
	fs     *pflag.FlagSet
	global Global
}

func bindCommand(cmd Command) *bound {
	b := &bound{cmd: cmd, spec: cmd.Spec()}
	b.local = quietFlagSet(b.spec.Name)
	b.local.SortFlags = false
	cmd.Bind(b.local)
	b.fs = quietFlagSet(b.spec.Name)
	b.fs.SortFlags = false
	b.fs.AddFlagSet(b.local)
	b.global.Bind(b.fs)
	return b
}

func quietFlagSet(name string) *pflag.FlagSet {
	fs := pflag.NewFlagSet(name, pflag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	return fs
}

func (b *bound) parse(args []string) ([]string, error) {
	if err := b.fs.Parse(args); err != nil {
		if flag := misusedLaunchFlag(err); flag != "" {
			return nil, usagef("%s applies only to the interactive view, not to '%s'; run 'blanc' without a command", flag, b.spec.Name)
		}
		return nil, usagef("%v; try 'blanc %s --help'", err, b.spec.Name)
	}
	return b.fs.Args(), nil
}

func (b *bound) enableJSON() error {
	if b.fs.Lookup("json") == nil {
		return usagef("--json applies only to commands that print data, not to '%s'; try 'blanc %s --help'", b.spec.Name, b.spec.Name)
	}
	return b.fs.Set("json", "true")
}

func (b *bound) checkArity(args []string, subcommands []*bound) error {
	n := len(args)
	tooMany := b.spec.MaxArgs >= 0 && n > b.spec.MaxArgs
	switch {
	case n < b.spec.MinArgs:
		return b.arityError("missing argument")
	case !tooMany:
		return nil
	case len(subcommands) > 0:
		return b.subcommandError(args[b.spec.MaxArgs], subcommands)
	}
	return b.arityError(fmt.Sprintf("unexpected argument '%s'", args[b.spec.MaxArgs]))
}

func (b *bound) subcommandError(word string, subcommands []*bound) error {
	name := b.spec.Name + " " + word
	if slices.ContainsFunc(subcommands, func(s *bound) bool { return s.spec.Name == name }) {
		return usagef("put options after the whole command: 'blanc %s [OPTION]...'", name)
	}
	return usagef("unknown command '%s'; try 'blanc %s --help'", name, b.spec.Name)
}

func (b *bound) arityError(problem string) error {
	return usagef("%s: %s (usage: %s); try 'blanc %s --help'", b.spec.Name, problem, b.synopsis(), b.spec.Name)
}

func (b *bound) words() []string { return strings.Fields(b.spec.Name) }

func (b *bound) synopsis() string {
	return strings.TrimSpace(b.spec.Name + " " + b.spec.Args)
}

func (b *bound) flagSynopsis() string {
	var parts []string
	b.local.VisitAll(func(f *pflag.Flag) {
		varName, _ := pflag.UnquoteUsage(f)
		part := "--" + f.Name
		if f.Value.Type() != "bool" {
			part += " " + varName
		}
		parts = append(parts, "["+part+"]")
	})
	return strings.Join(parts, " ")
}
