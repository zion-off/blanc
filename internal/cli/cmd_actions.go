package cli

import (
	"context"
	"fmt"
	"slices"

	"github.com/spf13/pflag"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/cli/render"
	"github.com/zion-off/blanc/internal/domain"
)

type subjects interface {
	noun() string
	operand() string
	find(ctx context.Context, svc *app.Services, ref string) (app.Subject, error)
}

type itemSubjects struct{}

func (itemSubjects) noun() string { return "item" }

func (itemSubjects) operand() string { return "ID" }

func (itemSubjects) find(ctx context.Context, svc *app.Services, ref string) (app.Subject, error) {
	id, err := parseID("item", ref)
	if err != nil {
		return app.Subject{}, err
	}
	item, err := svc.Items.Get(ctx, id)
	if err != nil {
		return app.Subject{}, withHint(err, itemHint)
	}
	return app.ItemSubject(item), nil
}

type listSubjects struct{}

func (listSubjects) noun() string { return "list" }

func (listSubjects) operand() string { return "LIST" }

func (listSubjects) find(ctx context.Context, svc *app.Services, ref string) (app.Subject, error) {
	list, err := resolveList(ctx, svc, ref)
	if err != nil {
		return app.Subject{}, err
	}
	return app.ListSubject(list), nil
}

func openSubject(ctx context.Context, call *Call, of subjects) (*app.Services, app.Subject, error) {
	svc, err := call.Services(ctx)
	if err != nil {
		return nil, app.Subject{}, err
	}
	subject, err := of.find(ctx, svc, call.Args[0])
	return svc, subject, err
}

func offeredActions(ctx context.Context, svc *app.Services, subject app.Subject) ([]app.Action, error) {
	actions, err := svc.Actions.Actions(ctx, subject)
	return actions, interrupted(ctx, err)
}

type actionsLs struct {
	jsonFlag
	of subjects
}

func (c *actionsLs) Spec() Spec {
	return Spec{Name: c.of.noun() + " actions", Args: c.of.operand(), Summary: "list the actions a plugin offers on the " + c.of.noun(), MinArgs: 1, MaxArgs: 1}
}

func (c *actionsLs) Bind(fs *pflag.FlagSet) { c.bindJSON(fs) }

func (c *actionsLs) Run(ctx context.Context, call *Call) error {
	svc, subject, err := openSubject(ctx, call, c.of)
	if err != nil {
		return err
	}
	actions, err := offeredActions(ctx, svc, subject)
	if err != nil {
		return err
	}
	if c.JSON {
		return call.WriteJSON(actionViews(actions))
	}
	if len(actions) == 0 {
		call.Notice("no actions for %s %s", c.of.noun(), call.Args[0])
		return nil
	}
	table := render.Table{Headers: []string{"id", "label"}}
	for _, a := range actions {
		table.Rows = append(table.Rows, []string{a.ID, a.Label})
	}
	return call.WriteTable(table)
}

type actionRun struct {
	jsonFlag
	input string
	of    subjects
}

func (c *actionRun) Spec() Spec {
	return Spec{
		Name:    c.of.noun() + " run",
		Args:    c.of.operand() + " ACTION",
		Summary: "run a plugin action on the " + c.of.noun(),
		Notes:   "An action that asks for input takes it from --input, or asks on the terminal.",
		MinArgs: 2,
		MaxArgs: 2,
	}
}

func (c *actionRun) Bind(fs *pflag.FlagSet) {
	fs.StringVar(&c.input, "input", "", "answer the action's prompt with `TEXT`")
	c.bindJSON(fs)
}

func (c *actionRun) Run(ctx context.Context, call *Call) error {
	svc, subject, err := openSubject(ctx, call, c.of)
	if err != nil {
		return err
	}
	req, label, err := c.prepare(ctx, call, svc, subject)
	if err != nil {
		return err
	}
	message, err := svc.Actions.Run(ctx, subject, req)
	if err != nil {
		return interrupted(ctx, err)
	}
	if c.JSON {
		return call.WriteJSON(runView{Message: message})
	}
	if message == "" {
		call.Confirm("ran %q", label)
		return nil
	}
	_, err = fmt.Fprintln(call.Env.Stdout, message)
	return err
}

// prepare asks for the action to run, with its input, and names it for
// the confirmation. The plugin runs an action named by its id straight
// away; only on a terminal without --input does blanc list the actions
// first, to ask for the input the action wants.
func (c *actionRun) prepare(ctx context.Context, call *Call, svc *app.Services, subject app.Subject) (app.RunRequest, string, error) {
	id := call.Args[1]
	switch {
	case call.Changed("input"):
		return app.RunRequest{ID: id, Input: &c.input}, id, nil
	case !call.Env.StdinTTY:
		return app.RunRequest{ID: id}, id, nil
	}
	action, err := c.offered(ctx, svc, subject, call.Args[0], id)
	if err != nil {
		return app.RunRequest{}, "", err
	}
	if action.Input == nil {
		return action.Request(""), action.Label, nil
	}
	input, err := call.askInput(ctx, action.ID, *action.Input)
	return action.Request(input), action.Label, err
}

func (c *actionRun) offered(ctx context.Context, svc *app.Services, subject app.Subject, ref, id string) (app.Action, error) {
	actions, err := offeredActions(ctx, svc, subject)
	if err != nil {
		return app.Action{}, err
	}
	i := slices.IndexFunc(actions, func(a app.Action) bool { return a.ID == id })
	if i < 0 {
		hint := fmt.Sprintf("run 'blanc %s actions %s' to see them", c.of.noun(), ref)
		return app.Action{}, withHint(domain.NotFound("action", id), hint)
	}
	return actions[i], nil
}

func interrupted(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}
