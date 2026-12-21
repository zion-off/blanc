package external

import (
	"fmt"

	"github.com/zion-off/blanc/internal/domain"
	"github.com/zion-off/blanc/internal/store/external/wire"
)

// A backend is another program, so the client checks that a reply has the
// shape the request asks for before handing it on: callers index the
// results by the entries they sent.

// checkWritten reports a batch write whose reply does not hold one item
// for each entry sent.
func checkWritten(method string, res wire.ItemsWrittenResult, entries int) error {
	if len(res.Items) != entries {
		return protocolError("%s returned %d items for %d entries", method, len(res.Items), entries)
	}
	return nil
}

// checkListEntries reports an items.by_lists reply for explicit lists that
// does not hold one entry per distinct id, in the order first asked for.
func checkListEntries(scope domain.ListScope, lists []wire.ListItems) error {
	if scope.AllLists {
		return nil
	}
	want := distinct(scope.ListIDs)
	if len(lists) != len(want) {
		return protocolError("%s returned %d lists for %d distinct ids", wire.MethodItemsByLists, len(lists), len(want))
	}
	for i, l := range lists {
		if l.ListID != want[i] {
			return protocolError("%s returned list %d where list %d was asked for", wire.MethodItemsByLists, l.ListID, want[i])
		}
	}
	return nil
}

func distinct(ids []int64) []int64 {
	seen := make(map[int64]bool, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func protocolError(format string, args ...any) error {
	return fmt.Errorf("backend protocol error: "+format, args...)
}
