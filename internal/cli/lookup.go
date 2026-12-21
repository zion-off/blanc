package cli

import (
	"context"
	"errors"
	"strconv"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

const (
	listHint   = "run 'blanc list ls' to see all lists"
	statusHint = "run 'blanc status ls' to see all statuses"
	itemHint   = "run 'blanc item ls LIST' to see items"
)

// writeHint is the hint for a not_found from an item write: the statuses
// when the write gives a status that does not exist, the items otherwise.
func writeHint(err error) string {
	var unknown *app.UnknownStatusError
	if errors.As(err, &unknown) {
		return statusHint
	}
	return itemHint
}

func resolveList(ctx context.Context, svc *app.Services, ref string) (domain.List, error) {
	list, err := svc.Lists.Find(ctx, ref)
	return list, withHint(err, listHint)
}

// requireUnseenStatuses fails if a status key matches no item and names no
// status. A key some item has needs no lookup.
func requireUnseenStatuses(ctx context.Context, svc *app.Services, keys []string, items []domain.Item) error {
	seen := map[string]bool{}
	for _, it := range items {
		seen[it.Status] = true
	}
	for _, key := range keys {
		if seen[key] {
			continue
		}
		if _, err := svc.Statuses.Get(ctx, key); err != nil {
			return withHint(err, statusHint)
		}
	}
	return nil
}

func parseID(kind, arg string) (int64, error) {
	id, err := strconv.ParseInt(arg, 10, 64)
	if err != nil || id <= 0 {
		return 0, usagef("invalid %s id '%s'; ids are positive numbers", kind, arg)
	}
	return id, nil
}

func parseIDs(kind string, args []string) ([]int64, error) {
	ids := make([]int64, 0, len(args))
	for _, arg := range args {
		id, err := parseID(kind, arg)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func distinct(ids []int64) []int64 {
	seen := make(map[int64]bool, len(ids))
	unique := make([]int64, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}
	return unique
}

func formatID(id int64) string { return strconv.FormatInt(id, 10) }

func formatIDs(ids []int64) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = formatID(id)
	}
	return out
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return strconv.Itoa(n) + " " + noun + "s"
}
