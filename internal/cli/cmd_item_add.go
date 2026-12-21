package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/pflag"

	"github.com/zion-off/blanc/internal/domain"
)

const stdinMarker = "-"

type itemAdd struct {
	jsonFlag
	placement placementFlags
	notes     string
	status    string
	assignee  string
	meta      metaFlags
}

func (c *itemAdd) Spec() Spec {
	return Spec{
		Name:    "item add",
		Args:    "LIST [TITLE|-]",
		Summary: "add an item; with '-' add one item per line read from stdin",
		MinArgs: 1,
		MaxArgs: 2,
	}
}

func (c *itemAdd) Bind(fs *pflag.FlagSet) {
	fs.StringVarP(&c.notes, "notes", "n", "", "notes `TEXT`")
	fs.StringVarP(&c.status, "status", "s", "", "initial status `KEY` (default todo)")
	fs.StringVarP(&c.assignee, "assignee", "a", "", "assign the item to `USER`")
	c.meta.bind(fs)
	c.placement.bind(fs, false)
	c.bindJSON(fs)
}

func (c *itemAdd) Run(ctx context.Context, call *Call) error {
	svc, err := call.Services(ctx)
	if err != nil {
		return err
	}
	list, err := resolveList(ctx, svc, call.Args[0])
	if err != nil {
		return err
	}
	at, _, err := c.placement.resolve()
	if err != nil {
		return err
	}
	meta, err := c.meta.values()
	if err != nil {
		return err
	}
	titles, fromStdin, err := c.titles(call)
	if err != nil {
		return err
	}
	drafts := make([]domain.ItemDraft, len(titles))
	for i, title := range titles {
		drafts[i] = domain.ItemDraft{Title: title, Notes: c.notes, Status: c.status, Assignee: c.assignee, Meta: meta}
	}
	written, err := svc.Items.Add(ctx, list.ID, at, drafts)
	if err != nil {
		named := func(i int) string { return fmt.Sprintf("title %d of %d", i+1, len(titles)) }
		return failedEntry(withHint(err, statusHint), len(titles), named, "no items were added")
	}
	return c.report(call, list, written.Items, fromStdin)
}

func (c *itemAdd) titles(call *Call) ([]string, bool, error) {
	if len(call.Args) == 2 && call.Args[1] != stdinMarker {
		return []string{call.Args[1]}, false, nil
	}
	if call.Env.StdinTTY {
		return nil, false, usagef("item add: missing title; pass TITLE or pipe titles on stdin")
	}
	titles, err := readLines(call.Env.Stdin)
	if err != nil {
		return nil, false, fmt.Errorf("read titles from stdin: %w", err)
	}
	if len(titles) == 0 {
		return nil, false, usagef("item add: no titles on stdin")
	}
	return titles, true, nil
}

func (c *itemAdd) report(call *Call, list domain.List, created []domain.Item, fromStdin bool) error {
	refs := make([]string, len(created))
	for i, it := range created {
		refs[i] = formatID(it.ID)
	}
	var payload any
	var confirmation string
	if fromStdin {
		payload = itemViews(created)
		confirmation = fmt.Sprintf("added %s to %s", plural(len(created), "item"), list.Name)
	} else {
		payload = newItemView(created[0])
		confirmation = fmt.Sprintf("added item %d to %s", created[0].ID, list.Name)
	}
	return call.Result(c.JSON, payload, refs, confirmation)
}

func readLines(r io.Reader) ([]string, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	var lines []string
	for scanner.Scan() {
		if line := strings.TrimSpace(scanner.Text()); line != "" {
			lines = append(lines, line)
		}
	}
	return lines, scanner.Err()
}
