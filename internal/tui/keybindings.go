package tui

import (
	"fmt"
	"io"
	"log/slog"
	"slices"
	"sort"
	"strings"
)

type actionSpec struct {
	kind  actionKind
	name  string
	group string
	desc  string
	keys  []string
}

const (
	groupGeneral = "General"
	groupCards   = "Cards and lists"
	groupItems   = "Items"
)

var actionSpecs = []actionSpec{
	{actQuit, nameQuit, groupGeneral, "Quit", []string{"q", "ctrl+c"}},
	{actHelp, nameHelp, groupGeneral, "Show this help", []string{"?"}},
	{actReload, nameReload, groupGeneral, "Reload everything", []string{"ctrl+r"}},

	{actFocusNext, nameNextPane, groupCards, "Focus the next card (in a maximized list: the next list)", []string{"l", "right", "tab"}},
	{actFocusPrev, namePrevPane, groupCards, "Focus the previous card", []string{"h", "left", "shift+tab"}},
	{actBoard, nameBoard, groupCards, "Show or close the board: all lists by status", []string{"f"}},
	{actToggleInspector, nameToggleInspector, groupCards, "Open or close the inspector", []string{"t"}},
	{actMaximize, nameMaximize, groupCards, "Maximize or restore the card (board: inspector)", []string{"z"}},
	{actHideCard, nameHideCard, groupCards, "Hide the focused card or column", []string{"c"}},
	{actUndoHide, nameUndoHide, groupCards, "Undo the last hide", []string{"u"}},
	{actToggleAutoHide, nameAutoHide, groupCards, "Turn auto-hide on or off for the focused list", []string{"C"}},
	{actChooseLists, nameChooseLists, groupCards, "Choose which lists are shown", []string{"v"}},
	{actChooseStatuses, nameChooseStatuses, groupCards, "Choose which status columns the board shows", []string{"S"}},
	{actMoveCardLeft, nameMoveCardLeft, groupCards, "Move the card left (board: the item)", []string{"H"}},
	{actMoveCardRight, nameMoveCardRight, groupCards, "Move the card right (board: the item)", []string{"L"}},
	{actNewList, nameNewList, groupCards, "New list", []string{"n"}},
	{actRenameList, nameRenameList, groupCards, "Rename the focused list", []string{"r"}},
	{actAssignList, nameAssignList, groupCards, "Set the assignee of the focused list", []string{"@"}},
	{actDeleteList, nameDeleteList, groupCards, "Delete the focused list", []string{"X"}},
	{actArchiveList, nameArchiveList, groupCards, "Archive the focused list", []string{"Z"}},
	{actShowArchived, nameShowArchived, groupCards, "Show the archived lists", []string{"V"}},
	{actListActions, nameListActions, groupCards, "Run a plugin action on the focused list", []string{"P"}},

	{actDown, nameMoveDown, groupItems, "Select the next item (count: 5j)", []string{"j", "down"}},
	{actUp, nameMoveUp, groupItems, "Select the previous item (count: 5k)", []string{"k", "up"}},
	{actTop, nameGoTop, groupItems, "Go to the first item (or item: 3gg)", []string{"gg", "home"}},
	{actBottom, nameGoBottom, groupItems, "Go to the last item (or item: 3G)", []string{"G", "end"}},
	{actHalfPageDown, nameHalfPageDown, groupItems, "Half page down", []string{"ctrl+d", "pgdown"}},
	{actHalfPageUp, nameHalfPageUp, groupItems, "Half page up", []string{"ctrl+u", "pgup"}},
	{actToggle, nameToggleDone, groupItems, "Toggle done", []string{"x", "space"}},
	{actAddEnd, nameAddEnd, groupItems, "Add an item at the end", []string{"a"}},
	{actAddBelow, nameAddBelow, groupItems, "Add an item below", []string{"o"}},
	{actAddAbove, nameAddAbove, groupItems, "Add an item above", []string{"O"}},
	{actEditTitle, nameEditTitle, groupItems, "Edit the title", []string{"e", "i", "enter"}},
	{actPeek, namePeek, groupItems, "Show the details of the item", []string{"I"}},
	{actEditNotes, nameEditNotes, groupItems, "Edit the notes", []string{"N"}},
	{actEditMeta, nameEditMeta, groupItems, "Edit the metadata of the item (maximized view)", []string{"M"}},
	{actAssign, nameAssign, groupItems, "Set the assignee of the item", []string{"A"}},
	{actDelete, nameDelete, groupItems, "Delete the item", []string{"dd", "D"}},
	{actMoveDown, nameMoveItemDown, groupItems, "Move the item down (count: 3J)", []string{"J"}},
	{actMoveUp, nameMoveItemUp, groupItems, "Move the item up (count: 3K)", []string{"K"}},
	{actStatus, nameStatusPicker, groupItems, "Change the status or add a new one", []string{"s"}},
	{actMoveToList, nameMoveToList, groupItems, "Move the item to another list", []string{"m"}},
	{actItemActions, nameItemActions, groupItems, "Run a plugin action on the item", []string{"p"}},
	{actFilter, nameFilter, groupItems, "Search the focused list", []string{"/"}},
	{actClearFilter, nameClearFilter, groupItems, "Clear the search, or restore a maximized card", []string{"esc"}},
}

var mouseOnlyNames = map[actionKind]string{
	actSelectItem:    "select-item",
	actMoveTo:        "move-item-to",
	actFocusCard:     "focus-card",
	actScrollColumns: "scroll-columns",
	actBack:          "restore",
	actTab:           "select-tab",
	actJumpCard:      "jump-card",
}

func kindName(k actionKind) string {
	for _, s := range actionSpecs {
		if s.kind == k {
			return s.name
		}
	}
	if n, ok := mouseOnlyNames[k]; ok {
		return n
	}
	return "none"
}

// renamedActions maps the earlier name of an action to its name, so a key
// override written for it still applies.
var renamedActions = map[string]string{"feed": nameBoard}

type effectiveAction struct {
	spec *actionSpec
	keys [][]string
}

type keymap struct {
	actions  []effectiveAction
	bindings []binding
}

func newKeymap(overrides map[string][]string, log *slog.Logger) *keymap {
	km := &keymap{actions: make([]effectiveAction, len(actionSpecs))}
	for i := range actionSpecs {
		spec := &actionSpecs[i]
		keys, err := parseAll(spec.keys)
		if err != nil {
			panic(fmt.Sprintf("invalid default keys for %s: %v", spec.name, err))
		}
		km.actions[i] = effectiveAction{spec: spec, keys: keys}
	}
	names := make([]string, 0, len(overrides))
	for name := range overrides {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		current, renamed := renamedActions[name]
		switch _, both := overrides[current]; {
		case !renamed:
			current = name
		case both:
			log.Warn("ignoring key override under an old action name; the new one is set too", "action", name, "renamed_to", current)
			continue
		default:
			log.Info("key override uses an old action name", "action", name, "renamed_to", current)
		}
		km.applyOverride(current, overrides[name], log)
	}
	km.bindings = km.compile()
	return km
}

func (km *keymap) indexOf(name string) int {
	for i, a := range km.actions {
		if a.spec.name == name {
			return i
		}
	}
	return -1
}

func (km *keymap) applyOverride(name string, raw []string, log *slog.Logger) {
	idx := km.indexOf(name)
	if idx < 0 {
		log.Warn("ignoring key override for unknown action", "action", name, "known", knownNames())
		return
	}
	var accepted [][]string
	for _, text := range raw {
		seq, err := parseSequence(text)
		if err != nil {
			log.Warn("ignoring unparsable key sequence", "action", name, "keys", text, "error", err)
			continue
		}
		if clash := firstConflict(seq, accepted); clash != nil {
			log.Warn("ignoring key sequence that conflicts with another key of the same action", "action", name, "keys", text)
			continue
		}
		accepted = append(accepted, seq)
	}
	if len(raw) > 0 && len(accepted) == 0 {
		log.Warn("no usable keys in override; keeping defaults", "action", name)
		return
	}
	km.actions[idx].keys = accepted
	for j := range km.actions {
		if j != idx {
			km.displace(j, idx, log)
		}
	}
}

func (km *keymap) displace(victim, winner int, log *slog.Logger) {
	v, w := &km.actions[victim], km.actions[winner]
	kept := v.keys[:0:0]
	for _, seq := range v.keys {
		if firstConflict(seq, w.keys) != nil {
			log.Warn("key override displaced another action's key",
				"keys", displayKeys(seq), "winner", w.spec.name, "loser", v.spec.name)
			continue
		}
		kept = append(kept, seq)
	}
	v.keys = kept
}

func (km *keymap) compile() []binding {
	var out []binding
	for _, a := range km.actions {
		for _, seq := range a.keys {
			out = append(out, binding{keys: seq, kind: a.spec.kind})
		}
	}
	return out
}

func (km *keymap) label(kind actionKind) string {
	for _, a := range km.actions {
		if a.spec.kind == kind && len(a.keys) > 0 {
			return displayKeys(a.keys[0])
		}
	}
	return ""
}

func (km *keymap) displays(a effectiveAction) []string {
	out := make([]string, len(a.keys))
	for i, seq := range a.keys {
		out[i] = displayKeys(seq)
	}
	return out
}

type BindingInfo struct {
	Action      string
	Description string
	Keys        []string
	Overridden  bool
}

func Bindings(overrides map[string][]string) []BindingInfo {
	km := newKeymap(overrides, slog.New(slog.NewTextHandler(io.Discard, nil)))
	out := make([]BindingInfo, 0, len(km.actions))
	for _, a := range km.actions {
		defaults, _ := parseAll(a.spec.keys)
		out = append(out, BindingInfo{
			Action:      a.spec.name,
			Description: a.spec.desc,
			Keys:        km.displays(a),
			Overridden:  !equalSequences(a.keys, defaults),
		})
	}
	return out
}

func knownNames() []string {
	names := make([]string, len(actionSpecs))
	for i, s := range actionSpecs {
		names[i] = s.name
	}
	return names
}

type helpSection struct {
	title   string
	entries []helpEntry
}

type helpEntry struct {
	keys []string
	desc string
}

func (km *keymap) helpSections() []helpSection {
	var sections []helpSection
	for _, group := range []string{groupGeneral, groupCards, groupItems} {
		sec := helpSection{title: group}
		for _, a := range km.actions {
			if a.spec.group != group {
				continue
			}
			sec.entries = append(sec.entries, helpEntry{keys: km.displays(a), desc: a.spec.desc})
		}
		if group == groupCards {
			sec.entries = append(sec.entries, helpEntry{keys: []string{"1-9"}, desc: "Jump to card 1-9"})
		}
		sections = append(sections, sec)
	}
	return sections
}

func firstConflict(seq []string, others [][]string) []string {
	for _, other := range others {
		n := min(len(seq), len(other))
		if slices.Equal(seq[:n], other[:n]) {
			return other
		}
	}
	return nil
}

func equalSequences(a, b [][]string) bool {
	return slices.EqualFunc(a, b, slices.Equal[[]string])
}

func parseAll(texts []string) ([][]string, error) {
	out := make([][]string, 0, len(texts))
	for _, t := range texts {
		seq, err := parseSequence(t)
		if err != nil {
			return nil, err
		}
		out = append(out, seq)
	}
	return out, nil
}

var namedKeys = map[string]string{
	"enter": "enter", "esc": "esc", "escape": "esc", "tab": "tab", "space": "space",
	"up": "up", "down": "down", "left": "left", "right": "right",
	"home": "home", "end": "end", "pgup": "pgup", "pgdown": "pgdown",
	"backspace": "backspace", "delete": "delete", "insert": "insert",
}

func init() {
	for i := 1; i <= 12; i++ {
		name := fmt.Sprintf("f%d", i)
		namedKeys[name] = name
	}
}

func parseSequence(text string) ([]string, error) {
	fields := strings.Fields(text)
	switch {
	case len(fields) == 0:
		return nil, fmt.Errorf("empty key sequence")
	case len(fields) > 1:
		seq := make([]string, 0, len(fields))
		for _, f := range fields {
			key, err := parseKey(f)
			if err != nil {
				return nil, err
			}
			seq = append(seq, key)
		}
		return seq, nil
	}
	key, err := parseKey(fields[0])
	if err == nil {
		return []string{key}, nil
	}
	if hasModifier(fields[0]) {
		return nil, err
	}
	runes := []rune(fields[0])
	seq := make([]string, 0, len(runes))
	for _, r := range runes {
		key, err := parseKey(string(r))
		if err != nil {
			return nil, fmt.Errorf("%q is not a known key name or a sequence of single characters", fields[0])
		}
		seq = append(seq, key)
	}
	return seq, nil
}

func hasModifier(token string) bool {
	lower := strings.ToLower(token)
	for _, mod := range []string{"ctrl+", "alt+", "shift+"} {
		if strings.HasPrefix(lower, mod) && lower != mod[:len(mod)-1] {
			return true
		}
	}
	return false
}

func parseKey(token string) (string, error) {
	lower := strings.ToLower(token)
	if key, ok := namedKeys[lower]; ok {
		return key, nil
	}
	for _, mod := range []string{"ctrl+", "alt+", "shift+"} {
		if rest, ok := strings.CutPrefix(lower, mod); ok {
			inner, err := parseKey(rest)
			if err != nil || strings.Contains(inner, "+") || inner == "space" {
				return "", fmt.Errorf("%q has no valid key after %s", token, mod)
			}
			return mod + inner, nil
		}
	}
	runes := []rune(token)
	if len(runes) != 1 || runes[0] < 0x21 || runes[0] == 0x7f {
		return "", fmt.Errorf("%q is not a single printable character", token)
	}
	if runes[0] >= '0' && runes[0] <= '9' {
		return "", fmt.Errorf("digits are reserved for counts")
	}
	return token, nil
}

func displayKeys(seq []string) string {
	named := false
	parts := make([]string, len(seq))
	for i, k := range seq {
		parts[i] = k
		if len([]rune(parts[i])) > 1 {
			named = true
		}
	}
	if named {
		return strings.Join(parts, " ")
	}
	return strings.Join(parts, "")
}
