package domain

import (
	"strconv"
	"strings"
)

// ListRefID returns the id a list reference names. A reference that is all
// digits names a list by its id; any other names it by its name, and
// ListRefID reports false. A list name is never all digits, so the two
// cannot be confused.
func ListRefID(ref string) (int64, bool) {
	if !IsDigits(ref) {
		return 0, false
	}
	id, err := strconv.ParseInt(ref, 10, 64)
	if err != nil {
		return 0, false
	}
	return id, true
}

// SameListName reports whether two list names are the same name: list
// names are compared case-insensitively, with Unicode simple case folding.
func SameListName(a, b string) bool { return strings.EqualFold(a, b) }

// MatchesRef reports whether a list reference names the list, by its id or
// by its name.
func (l List) MatchesRef(ref string) bool {
	if id, ok := ListRefID(ref); ok {
		return l.ID == id
	}
	return SameListName(l.Name, ref)
}
