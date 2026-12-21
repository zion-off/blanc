package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/pflag"

	"github.com/zion-off/blanc/internal/app"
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
	shared := domain.ItemDraft{Notes: c.notes, Status: c.status, Assignee: c.assignee, Meta: meta}
	created, addErr := addAll(ctx, svc, list.ID, titles, shared, at)
	if len(created) == 0 {
		return addErr
	}
	reportErr := c.report(call, list, created, fromStdin)
	if addErr != nil {
		return addErr
	}
	return reportErr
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

func addAll(ctx context.Context, svc *app.Services, listID int64, titles []string, shared domain.ItemDraft, at domain.Placement) ([]domain.Item, error) {
	created := make([]domain.Item, 0, len(titles))
	for i, title := range titles {
		draft := shared
		draft.Title = title
		written, err := svc.Items.Add(ctx, listID, at, []domain.ItemDraft{draft})
		if err != nil {
			if len(titles) > 1 {
				return created, fmt.Errorf("title %d of %d (%d added): %w", i+1, len(titles), len(created), err)
			}
			return created, err
		}
		item := written.Items[0]
		created = append(created, item)
		at = followingPlacement(at, item.ID)
	}
	return created, nil
}

func followingPlacement(at domain.Placement, previous int64) domain.Placement {
	if at.Kind == domain.PlacedBottom {
		return at
	}
	return domain.PlaceAfter(previous)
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
