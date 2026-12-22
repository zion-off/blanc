package cli

import (
	"context"
	"fmt"

	"github.com/spf13/pflag"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/cli/render"
	"github.com/zion-off/blanc/internal/domain"
)

type retentionShow struct{ jsonFlag }

func (c *retentionShow) Spec() Spec {
	return Spec{
		Name:    "retention",
		Summary: "show when idle lists are archived and archived lists deleted",
		Notes:   retentionNotes(),
		MaxArgs: 0,
	}
}

func retentionNotes() string {
	return fmt.Sprintf("By default blanc archives a list after %d days without activity and deletes it after %d more days in the archive. Activity is any change to the list or its items. 'blanc list edit LIST --auto-archive off' or '--auto-delete off' exempts one list.\n\n"+
		"Every machine and agent that uses the store shares these settings. A period that was never set shows blanc's default; off means the rule is turned off. Like most commands that open the store, this one may apply the settings; 'blanc retention set' does not.",
		app.DefaultArchiveAfterDays, app.DefaultDeleteAfterDays)
}

func (c *retentionShow) Bind(fs *pflag.FlagSet) { c.bindJSON(fs) }

func (c *retentionShow) Run(ctx context.Context, call *Call) error {
	svc, err := call.Services(ctx)
	if err != nil {
		return err
	}
	policy, err := svc.Retention.Policy(ctx)
	if err != nil {
		return err
	}
	if c.JSON {
		return call.WriteJSON(newRetentionView(policy))
	}
	return call.WriteFields(retentionFields(policy))
}

type retentionSet struct {
	jsonFlag
	retentionChange
	archiveAfter, deleteAfter int
}

func (c *retentionSet) Spec() Spec {
	return Spec{
		Name:    "retention set",
		Summary: "change when idle lists are archived and archived lists deleted",
		Notes:   "DAYS is a whole number of days; 0 turns the rule off. The settings are kept in the store, for every machine and agent that uses it.",
		MaxArgs: 0,
	}
}

func (c *retentionSet) Bind(fs *pflag.FlagSet) {
	fs.IntVar(&c.archiveAfter, "archive-after", 0, "archive a list after `DAYS` without activity (0 turns it off)")
	fs.IntVar(&c.deleteAfter, "delete-after", 0, "delete an archived list after `DAYS` in the archive (0 turns it off)")
	c.bindJSON(fs)
}

func (c *retentionSet) patch(call *Call) (domain.RetentionPatch, error) {
	var patch domain.RetentionPatch
	if call.Changed("archive-after") {
		patch.ArchiveAfterDays = &c.archiveAfter
	}
	if call.Changed("delete-after") {
		patch.DeleteAfterDays = &c.deleteAfter
	}
	if patch.ArchiveAfterDays == nil && patch.DeleteAfterDays == nil {
		return patch, usagef("retention set: nothing to change; pass --archive-after or --delete-after")
	}
	return patch, nil
}

func (c *retentionSet) Run(ctx context.Context, call *Call) error {
	patch, err := c.patch(call)
	if err != nil {
		return err
	}
	svc, err := call.Services(ctx)
	if err != nil {
		return err
	}
	policy, err := svc.Retention.SetPolicy(ctx, patch)
	if err != nil {
		return err
	}
	confirmation := fmt.Sprintf("archive idle lists after %s; delete archived lists after %s", describePeriod(policy.ArchiveAfter), describePeriod(policy.DeleteAfter))
	return call.Result(c.JSON, newRetentionView(policy), nil, confirmation)
}

func retentionFields(policy app.RetentionPolicy) []render.Field {
	return []render.Field{
		{Name: "Archive idle lists after", Value: describePeriod(policy.ArchiveAfter)},
		{Name: "Delete archived lists after", Value: describePeriod(policy.DeleteAfter)},
	}
}

func describePeriod(p app.RetentionPeriod) string {
	text := "off"
	if !p.Off() {
		text = plural(p.Days, "day")
	}
	if p.Default {
		text += " (default)"
	}
	return text
}
