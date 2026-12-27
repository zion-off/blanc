package tui

import (
	"strconv"
	"strings"

	"github.com/zion-off/blanc/internal/domain"
)

type actionKind int

const (
	actNone actionKind = iota
	actQuit
	actHelp
	actReload
	actFocusNext
	actFocusPrev
	actDown
	actUp
	actTop
	actBottom
	actHalfPageDown
	actHalfPageUp
	actSelectItem
	actToggle
	actAddBelow
	actAddAbove
	actAddEnd
	actEditTitle
	actEditNotes
	actEditMeta
	actDelete
	actMoveDown
	actMoveUp
	actMoveTo
	actMoveToList
	actStatus
	actAssign
	actNewList
	actRenameList
	actAssignList
	actDeleteList
	actArchiveList
	actShowArchived
	actFilter
	actClearFilter
	actMaximize
	actHideCard
	actUndoHide
	actToggleAutoHide
	actChooseLists
	actMoveCardLeft
	actMoveCardRight
	actFocusCard
	actBack
	actTab
	actJumpCard
	actItemActions
	actListActions
	actPeek
	actBoard
	actChooseStatuses
	actToggleInspector
	actScrollColumns
)

type action struct {
	Kind      actionKind
	Count     int
	Delta     int
	TargetID  int64
	CardID    cardID
	DestID    int64
	Placement domain.Placement
}

func (a action) repeat() int { return max(1, a.Count) }

type binding struct {
	keys []string
	kind actionKind
}

type resolution struct {
	act      action
	matched  bool
	consumed bool
}

type resolver struct {
	bindings []binding
	pending  []string
	count    int
}

func newResolver(bindings []binding) *resolver {
	return &resolver{bindings: bindings}
}

func (r *resolver) reset() {
	r.pending = nil
	r.count = 0
}

func (r *resolver) pendingText() string {
	var b strings.Builder
	if r.count > 0 {
		b.WriteString(strconv.Itoa(r.count))
	}
	b.WriteString(strings.Join(r.pending, ""))
	return b.String()
}

func (r *resolver) feed(key string) resolution {
	if key == "esc" && (len(r.pending) > 0 || r.count > 0) {
		r.reset()
		return resolution{consumed: true}
	}
	if len(r.pending) == 0 && len(key) == 1 && key[0] >= '0' && key[0] <= '9' && (key != "0" || r.count > 0) {
		r.count = min(r.count*10+int(key[0]-'0'), 9999)
		return resolution{consumed: true}
	}
	sequence := append(append([]string(nil), r.pending...), key)
	exact, prefix := r.lookup(sequence)
	switch {
	case exact != nil && !prefix:
		act := action{Kind: exact.kind, Count: r.count}
		r.reset()
		return resolution{act: act, matched: true, consumed: true}
	case prefix:
		r.pending = sequence
		return resolution{consumed: true}
	}
	r.reset()
	return resolution{}
}

func (r *resolver) lookup(sequence []string) (exact *binding, prefix bool) {
	for i := range r.bindings {
		b := &r.bindings[i]
		if len(b.keys) < len(sequence) || !equalPrefix(b.keys, sequence) {
			continue
		}
		if len(b.keys) == len(sequence) {
			if exact == nil {
				exact = b
			}
		} else {
			prefix = true
		}
	}
	return exact, prefix
}

func equalPrefix(keys, sequence []string) bool {
	for i, k := range sequence {
		if keys[i] != k {
			return false
		}
	}
	return true
}
