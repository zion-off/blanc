package cli

import (
	"bufio"
	"context"
	"fmt"
	"strings"

	"github.com/spf13/pflag"

	"github.com/zion-off/blanc/internal/app"
)

func confirmPrompt(ctx context.Context, env Env, question string) (bool, error) {
	fmt.Fprintf(env.Stderr, "%s [y/N] ", question)
	line, err := readLine(ctx, env)
	answer := strings.ToLower(strings.TrimSpace(line))
	return answer == "y" || answer == "yes", err
}

func readLine(ctx context.Context, env Env) (string, error) {
	answers := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(env.Stdin).ReadString('\n')
		answers <- line
	}()
	select {
	case <-ctx.Done():
		fmt.Fprintln(env.Stderr)
		return "", ctx.Err()
	case line := <-answers:
		return strings.TrimRight(line, "\r\n"), nil
	}
}

func (c *Call) askInput(ctx context.Context, action string, in app.ActionInput) (string, error) {
	if !c.Env.StdinTTY {
		return "", usagef("action '%s' asks for input; pass --input TEXT when stdin is not a terminal", action)
	}
	question := in.Prompt
	if in.Default != "" {
		question += " [" + in.Default + "]"
	}
	fmt.Fprintf(c.Env.Stderr, "%s: ", question)
	answer, err := readLine(ctx, c.Env)
	if answer == "" {
		return in.Default, err
	}
	return answer, err
}

type yesFlag struct {
	Yes bool
}

func (y *yesFlag) bindYes(fs *pflag.FlagSet) {
	fs.BoolVarP(&y.Yes, "yes", "y", false, "do not ask for confirmation")
}

func (c *Call) confirmDestructive(ctx context.Context, yes bool, action, question string) error {
	if yes {
		return nil
	}
	if !c.Env.StdinTTY {
		return usagef("refusing to %s without --yes when stdin is not a terminal", action)
	}
	ok, err := confirmPrompt(ctx, c.Env, question)
	if err != nil {
		return err
	}
	if !ok {
		return errCancelled
	}
	return nil
}
