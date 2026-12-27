package tui

import (
	"image/color"
	"log/slog"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/app"
	"github.com/zion-off/blanc/internal/domain"
)

type fieldKind int

const (
	fieldTitle fieldKind = iota + 1
	fieldAssignee
	fieldNotes
	fieldMetaKey
	fieldMetaValue
)

type widgetKind int

const (
	lineInput widgetKind = iota
	wrappedInput
	textArea
)

type fieldSpec struct {
	name        string
	op          string
	widget      widgetKind
	minRows     int
	placeholder string
	clean       func(string) string
	save        func(s itemSaves, t editTarget, key, value string) tea.Cmd
}

func keep(s string) string { return s }

var fieldSpecs = map[fieldKind]fieldSpec{
	fieldTitle: {
		name: "title", op: opEditTitle, widget: wrappedInput, minRows: 1, clean: strings.TrimSpace,
		save: func(s itemSaves, t editTarget, _, v string) tea.Cmd { return s.setTitle(t.list, t.item, v) },
	},
	fieldAssignee: {
		name: "assignee", op: opAssignItem, clean: strings.TrimSpace,
		save: func(s itemSaves, t editTarget, _, v string) tea.Cmd { return s.setAssignee(t.list, t.item, v) },
	},
	fieldNotes: {
		name: "notes", op: opEditNotes, widget: textArea, minRows: inspectorNotesRows, clean: strings.TrimSpace,
		save: func(s itemSaves, t editTarget, _, v string) tea.Cmd { return s.setNotes(t.list, t.item, v) },
	},
	fieldMetaKey: {name: "metadata key", placeholder: "key", clean: strings.TrimSpace},
	fieldMetaValue: {
		name: "metadata value", op: opSetMeta, clean: keep,
		save: func(s itemSaves, t editTarget, key, v string) tea.Cmd { return s.setMeta(t.list, t.item, key, v) },
	},
}

type editTarget struct{ list, item int64 }

type editRequest struct {
	target editTarget
	kind   fieldKind
	key    string
}

type itemSource interface {
	item(list, item int64) (domain.Item, bool)
}

type editSession struct {
	editRequest
	adding  bool
	initial string
	save    *saveState
	widget  fieldWidget
	menu    *suggestionMenu
	stop    func()
}

type inlineEditor struct {
	th      *theme
	saves   func(owner saveOwner) itemSaves
	source  itemSource
	suggest *suggester
	log     *slog.Logger
	s       *editSession
	drawn   bool
}

func newInlineEditor(th *theme, saves func(owner saveOwner) itemSaves, source itemSource, suggest *suggester, log *slog.Logger) *inlineEditor {
	return &inlineEditor{th: th, saves: saves, source: source, suggest: suggest, log: log}
}

func (e *inlineEditor) active() bool { return e.s != nil }

// list is the list of the item being edited, or 0.
func (e *inlineEditor) list() int64 {
	if e.s == nil {
		return 0
	}
	return e.s.target.list
}

// item is the item being edited, or 0.
func (e *inlineEditor) item() int64 {
	if e.s == nil {
		return 0
	}
	return e.s.target.item
}

func (e *inlineEditor) menu() *suggestionMenu {
	if e.s == nil {
		return nil
	}
	return e.s.menu
}

func (e *inlineEditor) at(t editTarget) (*editSession, bool) {
	if e.s == nil || e.s.target != t {
		return nil, false
	}
	return e.s, true
}

func (e *inlineEditor) editing(t editTarget, kind fieldKind, key string) bool {
	s, ok := e.at(t)
	return ok && !s.adding && s.kind == kind && s.key == key
}

func (e *inlineEditor) begin(req editRequest) tea.Cmd {
	spec, known := fieldSpecs[req.kind]
	if !known {
		e.log.Warn("inline edit not started; unknown field", "kind", int(req.kind), "item_id", req.target.item)
		return nil
	}
	if e.s != nil {
		e.log.Debug("inline edit not started; another is open", "field", spec.name)
		return nil
	}
	it, ok := e.source.item(req.target.list, req.target.item)
	if !ok {
		e.log.Debug("inline edit not started; item is gone", "field", spec.name, "item_id", req.target.item)
		return nil
	}
	s := &editSession{editRequest: req, initial: initialValue(it, req), save: &saveState{}}
	s.save.whenSaved(func() {
		e.log.Info("inline edit saved", "field", fieldSpecs[s.kind].name, "item_id", s.target.item)
		e.close()
	})
	cmd := e.mount(s, s.initial)
	e.s = s
	e.log.Debug("inline edit opened", "field", spec.name, "item_id", req.target.item)
	return tea.Batch(cmd, e.offerSuggestions(s, it))
}

func (e *inlineEditor) offerSuggestions(s *editSession, it domain.Item) tea.Cmd {
	if s.kind != fieldAssignee {
		return nil
	}
	s.menu = newSuggestionMenu(e.th, s.initial)
	read, stop := e.suggest.load(app.ItemSubject(it), s.menu)
	s.stop = stop
	return read
}

func initialValue(it domain.Item, req editRequest) string {
	switch req.kind {
	case fieldTitle:
		return it.Title
	case fieldAssignee:
		return it.Assignee
	case fieldNotes:
		return it.Notes
	case fieldMetaValue:
		return it.Meta[req.key]
	}
	return ""
}

func (e *inlineEditor) mount(s *editSession, text string) tea.Cmd {
	spec := fieldSpecs[s.kind]
	var cmd tea.Cmd
	switch spec.widget {
	case wrappedInput:
		s.widget, cmd = newWrappedWidget(e.th, text, spec.minRows)
	case textArea:
		s.widget, cmd = newAreaWidget(e.th, text, spec.minRows)
	default:
		s.widget, cmd = newLineWidget(e.th, text, spec.placeholder)
	}
	return cmd
}

func (e *inlineEditor) close() {
	if e.s == nil {
		return
	}
	e.s.save.forget()
	if e.s.stop != nil {
		e.s.stop()
	}
	e.s = nil
}

func (e *inlineEditor) cancel(why string) {
	if e.s == nil {
		return
	}
	e.log.Debug("inline edit cancelled", "field", fieldSpecs[e.s.kind].name, "item_id", e.s.target.item, "why", why)
	e.close()
}

func (e *inlineEditor) admits(msg tea.Msg) bool {
	return e.s != nil && admitted(e.s.save, msg, func() { e.cancel("escape while saving") })
}

func (e *inlineEditor) key(msg tea.KeyPressMsg) tea.Cmd {
	if !e.admits(msg) {
		return nil
	}
	s := e.s
	if isCancelKey(msg) {
		e.cancel("escape")
		return nil
	}
	switch msg.String() {
	case "ctrl+d":
		if s.kind == fieldMetaValue && !s.adding {
			return e.remove()
		}
	}
	if cmd, handled := e.menuKey(msg); handled {
		return cmd
	}
	if s.widget.commits(msg) {
		return e.commit()
	}
	return e.edit(msg)
}

func (e *inlineEditor) menuKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	s := e.s
	if s.menu == nil {
		return nil, false
	}
	outcome, value := s.menu.key(msg)
	switch outcome {
	case menuMoved:
		return nil, true
	case menuComplete:
		cmd := e.mount(s, value)
		s.menu.filter(value)
		return cmd, true
	case menuPick:
		return e.save(value), true
	}
	return nil, false
}

func (e *inlineEditor) edit(msg tea.Msg) tea.Cmd {
	s := e.s
	cmd := s.widget.update(msg)
	if s.menu != nil {
		s.menu.filter(s.widget.value())
	}
	return cmd
}

func (e *inlineEditor) paste(msg tea.PasteMsg) tea.Cmd {
	if !e.admits(msg) {
		return nil
	}
	return e.edit(msg)
}

func (e *inlineEditor) pick(idx int) tea.Cmd {
	s := e.s
	if s.menu == nil || idx >= len(s.menu.matches) {
		return nil
	}
	assignee, picked := s.menu.pickAt(idx)
	if picked {
		return e.save(assignee)
	}
	s.menu.refusePick(e.log, idx, "item_id", s.target.item)
	return nil
}

func (e *inlineEditor) point(t hitTarget) {
	if e.s == nil || e.s.menu == nil {
		return
	}
	idx := noHover
	if t.kind == hitInspectorSuggestion {
		idx = t.index
	}
	e.s.menu.pointAt(idx)
}

func (e *inlineEditor) clickAway() tea.Cmd {
	s := e.s
	if s.kind == fieldMetaKey {
		e.cancel("click away")
		return nil
	}
	return e.commit()
}

func (e *inlineEditor) commit() tea.Cmd {
	if e.s.kind == fieldMetaKey {
		return e.commitKey()
	}
	return e.save(e.s.widget.value())
}

func (e *inlineEditor) save(text string) tea.Cmd {
	s := e.s
	spec := fieldSpecs[s.kind]
	value := spec.clean(text)
	if !s.adding && value == s.initial {
		e.log.Debug("inline edit unchanged", "field", spec.name, "item_id", s.target.item)
		e.close()
		return nil
	}
	e.logSaving(spec.op)
	return spec.save(e.saves(s.save), s.target, s.key, value)
}

func (e *inlineEditor) remove() tea.Cmd {
	s := e.s
	e.logSaving(opUnsetMeta)
	return e.saves(s.save).unsetMeta(s.target.list, s.target.item, s.key)
}

func (e *inlineEditor) logSaving(op string) {
	e.log.Debug("inline edit saving", "field", fieldSpecs[e.s.kind].name, "op", op, "item_id", e.s.target.item)
}

func (e *inlineEditor) commitKey() tea.Cmd {
	s := e.s
	key := fieldSpecs[fieldMetaKey].clean(s.widget.value())
	it, ok := e.source.item(s.target.list, s.target.item)
	if !ok {
		e.cancel("item gone")
		return nil
	}
	value, exists := it.Meta[key]
	if !exists {
		if err := domain.ValidateMetaKey(key); err != nil {
			s.save.fail(err)
			e.log.Debug("metadata key rejected", "item_id", s.target.item, "error", err)
			return nil
		}
	}
	s.kind, s.key, s.adding, s.initial = fieldMetaValue, key, !exists, value
	e.log.Debug("inline edit moved to metadata value", "item_id", s.target.item, "key", key, "existing", exists)
	return e.mount(s, value)
}

func (e *inlineEditor) beginFrame() { e.drawn = false }

func (e *inlineEditor) endFrame() {
	if e.s != nil && !e.drawn {
		e.cancel("inspector not visible")
	}
}

func (e *inlineEditor) pendingKey(t editTarget) (kind fieldKind, key string, ok bool) {
	s, found := e.at(t)
	if !found {
		return 0, "", false
	}
	pending := s.kind == fieldMetaKey || (s.kind == fieldMetaValue && s.adding)
	return s.kind, s.key, pending
}

type editorBlock struct {
	lines  []string
	cursor int
	notes  []string
	noteFg color.Color
}

func (e *inlineEditor) block(width int, limits rowLimits) editorBlock {
	e.drawn = true
	widget := e.s.widget
	if e.s.save.busy() {
		widget = widget.blurred()
	}
	drawn := widget.view(width, limits)
	notes, fg := e.s.save.rows(e.th, width)
	return editorBlock{lines: drawn.lines, cursor: clamp(drawn.cursor, 0, len(drawn.lines)-1), notes: notes, noteFg: fg}
}

func (e *inlineEditor) wheel(dir int) bool {
	if e.s == nil {
		return false
	}
	scrolling, ok := e.s.widget.(scrollable)
	return ok && scrolling.scroll(dir)
}

func (e *inlineEditor) menuLines(width, maxRows int) (lines []string, first, picks int) {
	menu := e.s.menu
	if menu == nil {
		return nil, 0, 0
	}
	menu.limit(maxRows)
	lines = menu.lines(width, menu.pointed())
	return lines, menu.vp.offset, menu.visibleMatches()
}
