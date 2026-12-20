package tui

import (
	"log/slog"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/domain"
)

const (
	itemFormContentWidth = 58
	itemFormLabelWidth   = 11
	itemFormNotesRows    = 4
	itemFormPrevZone     = 2
)

type itemFormField int

const (
	formTitle itemFormField = iota
	formAssignee
	formStatus
	formNotes
	formFields
)

var itemFormLabels = [formFields]string{"Title", "Assignee", "Status", "Notes"}

var itemFormHints = [formFields]string{
	"enter add · tab next field · esc cancel",
	"↓↑ suggestions · enter add · tab next field",
	"←→ change status · enter add · tab next field",
	"enter adds a line · ctrl+s add · tab next field",
}

type itemFormModal struct {
	closeHook
	th        *theme
	title     string
	titleIn   textinput.Model
	assignee  textinput.Model
	notes     textarea.Model
	menu      *suggestionMenu
	statuses  []domain.Status
	statusIdx int
	focus     itemFormField
	save      *saveState
	bar       *buttonBar
	guard     *buttonGuard
	submit    func(save *saveState, draft domain.ItemDraft) tea.Cmd
	log       *slog.Logger
	width     int
	notesRows int
}

func newItemFormModal(th *theme, title string, statuses []domain.Status, submit func(save *saveState, draft domain.ItemDraft) tea.Cmd, log *slog.Logger) *itemFormModal {
	menu := newSuggestionMenu(th, "")
	menu.padX = inputFieldPad
	save := &saveState{}
	notes := newNotesArea(th, th.fillOnCard)
	notes.CharLimit = domain.MaxNotesLen
	notes.Placeholder = "optional"
	assignee := newLineInput(th, "")
	assignee.Placeholder = "optional"
	m := &itemFormModal{
		th: th, title: title, titleIn: newLineInput(th, ""), assignee: assignee, notes: notes, menu: menu,
		statuses: statuses, statusIdx: defaultStatusIndex(statuses), save: save, submit: submit, log: log,
		bar:       newButtonBar(th, save.showing, "Add", "Cancel"),
		notesRows: itemFormNotesRows,
	}
	m.titleIn.CharLimit, m.assignee.CharLimit = inputCharLimit, inputCharLimit
	m.guard = newButtonGuard("new item", m.layout().buttons)
	m.setWidth(itemFormContentWidth)
	m.setFocus(formTitle)
	return m
}

func defaultStatusIndex(statuses []domain.Status) int {
	for i, s := range statuses {
		if s.Key == domain.StatusTodo {
			return i
		}
	}
	return 0
}

func (*itemFormModal) centeredOnWindow() {}

func (m *itemFormModal) saving() saveGuard { return m.save }

func (m *itemFormModal) fieldWidth() int { return m.painter().fieldWidth() }

func (m *itemFormModal) painter() itemFormPainter { return itemFormPainter{th: m.th, width: m.width} }

func (m *itemFormModal) layout() itemFormLayout {
	menuRows := 0
	if m.focus == formAssignee {
		menuRows = m.menu.rows()
	}
	return layoutItemForm(menuRows, m.notesRows)
}

func (m *itemFormModal) resize(termW, termH int) {
	room := termH - boxChromeH - itemFormRowsFor(0, 0)
	m.notesRows = clamp(room-suggestMaxRows, 1, itemFormNotesRows)
	m.menu.limit(room - m.notesRows)
	m.setWidth(dialogWidth(termW, itemFormContentWidth))
}

func (m *itemFormModal) setWidth(w int) {
	m.width = w
	text := m.fieldWidth() - 2*inputFieldPad
	sizeInput(&m.titleIn, text-1)
	sizeInput(&m.assignee, text-1)
	m.notes.SetWidth(text)
	m.notes.SetHeight(m.notesRows)
}

func (m *itemFormModal) setFocus(f itemFormField) {
	m.focus = f
	m.titleIn.Blur()
	m.assignee.Blur()
	m.notes.Blur()
	switch f {
	case formTitle:
		m.titleIn.Focus()
	case formAssignee:
		m.assignee.Focus()
		m.menu.filter(m.assignee.Value())
	case formNotes:
		m.notes.Focus()
	}
}

func (m *itemFormModal) update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		return m.key(msg)
	case tea.PasteMsg:
		return m.edit(msg), false
	case modalMouse:
		return m.mouse(msg)
	}
	return nil, false
}

func (m *itemFormModal) key(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	switch {
	case isCancelKey(msg):
		return nil, true
	case msg.String() == "ctrl+s":
		return m.commit()
	case msg.String() == "tab":
		m.move(1)
		return nil, false
	case msg.String() == "shift+tab":
		m.move(-1)
		return nil, false
	}
	switch m.focus {
	case formAssignee:
		return m.assigneeKey(msg)
	case formStatus:
		return m.statusInput(msg)
	case formNotes:
		return m.edit(msg), false
	}
	if msg.String() == "enter" {
		return m.commit()
	}
	return m.edit(msg), false
}

func (m *itemFormModal) move(delta int) {
	if delta > 0 && m.focus == formAssignee && m.menu.selected != noSelection {
		m.chooseAssignee(m.menu.selectedAssignee())
		return
	}
	m.setFocus(itemFormField((int(m.focus) + delta + int(formFields)) % int(formFields)))
}

func (m *itemFormModal) assigneeKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	switch outcome, value := m.menu.key(msg); outcome {
	case menuMoved:
		return nil, false
	case menuPick:
		m.chooseAssignee(value)
		return nil, false
	}
	if msg.String() == "enter" {
		return m.commit()
	}
	return m.edit(msg), false
}

func (m *itemFormModal) chooseAssignee(assignee string) {
	m.assignee.SetValue(assignee)
	m.assignee.CursorEnd()
	m.menu.filter(assignee)
	m.setFocus(formStatus)
}

func (m *itemFormModal) statusInput(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	switch msg.String() {
	case "left", "h":
		m.cycleStatus(-1)
	case "right", "l", "space":
		m.cycleStatus(1)
	case "enter":
		return m.commit()
	}
	return nil, false
}

func (m *itemFormModal) cycleStatus(delta int) {
	if n := len(m.statuses); n > 0 {
		m.statusIdx = (m.statusIdx + delta + n) % n
	}
}

func (m *itemFormModal) edit(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	switch m.focus {
	case formTitle:
		m.titleIn, cmd = m.titleIn.Update(msg)
	case formAssignee:
		m.assignee, cmd = m.assignee.Update(msg)
		m.menu.filter(m.assignee.Value())
	case formNotes:
		m.notes, cmd = m.notes.Update(msg)
	}
	return cmd
}

func (m *itemFormModal) commit() (tea.Cmd, bool) {
	title := strings.TrimSpace(m.titleIn.Value())
	if title == "" {
		m.setFocus(formTitle)
		m.save.reject("The title cannot be empty.")
		return nil, false
	}
	draft := domain.ItemDraft{
		Title:    title,
		Assignee: strings.TrimSpace(m.assignee.Value()),
		Status:   m.selectedStatus(),
		Notes:    m.notes.Value(),
	}
	return m.save.submit(func() tea.Cmd { return m.submit(m.save, draft) })
}

func (m *itemFormModal) selectedStatus() string {
	if len(m.statuses) == 0 {
		return ""
	}
	return m.statuses[m.statusIdx].Key
}

func (m *itemFormModal) mouse(msg modalMouse) (tea.Cmd, bool) {
	lay := m.layout()
	m.guard.observe(lay.buttons)
	m.bar.hover = noHover
	zone := lay.zoneAt(msg.y)
	switch {
	case msg.kind == mouseWheelUp || msg.kind == mouseWheelDown:
		m.wheel(msg.kind, zone == zoneMenu, lay.onNotesText(msg.y))
		return nil, false
	case zone == zoneButtons:
		return m.buttonMouse(msg)
	case zone == zoneMenu:
		return m.menuMouse(msg, msg.y-lay.menuTop)
	}
	m.menu.pointAt(noHover)
	if msg.kind != mousePress {
		return nil, false
	}
	switch zone {
	case zoneTitle:
		m.setFocus(formTitle)
	case zoneAssignee:
		m.setFocus(formAssignee)
	case zoneStatus:
		m.statusMouse(msg.x)
	case zoneNotes:
		m.setFocus(formNotes)
	}
	return nil, false
}

func (m *itemFormModal) wheel(kind mouseKind, inMenu, inNotes bool) {
	up := kind == mouseWheelUp
	switch {
	case inMenu && up:
		m.menu.scroll(-1)
	case inMenu:
		m.menu.scroll(1)
	case inNotes:
		for range wheelStep {
			if up {
				m.notes.CursorUp()
			} else {
				m.notes.CursorDown()
			}
		}
	}
}

func (m *itemFormModal) statusMouse(x int) {
	m.setFocus(formStatus)
	switch {
	case x < itemFormLabelWidth:
	case x < itemFormLabelWidth+inputFieldPad+itemFormPrevZone:
		m.cycleStatus(-1)
	default:
		m.cycleStatus(1)
	}
}

func (m *itemFormModal) menuMouse(msg modalMouse, row int) (tea.Cmd, bool) {
	idx, ok := m.menu.at(row)
	switch {
	case !ok:
		m.menu.pointAt(noHover)
	case msg.kind != mousePress:
		m.menu.pointAt(idx)
	default:
		if assignee, picked := m.menu.pickAt(idx); picked {
			m.chooseAssignee(assignee)
		} else {
			m.menu.refusePick(m.log, idx, "dialog", "new item")
		}
	}
	return nil, false
}

func (m *itemFormModal) buttonMouse(msg modalMouse) (tea.Cmd, bool) {
	msg = m.guard.filter(msg, m.log)
	idx := m.bar.at(msg.x)
	if msg.kind == mousePress {
		switch idx {
		case 0:
			return m.commit()
		case 1:
			return nil, true
		}
	}
	m.bar.hover = idx
	return nil, false
}

func (m *itemFormModal) view() string {
	lay := m.layout()
	p := m.painter()
	body := slices.Concat(
		p.block([]string{m.inputRow(formTitle, m.titleIn)}, false),
		p.block([]string{m.inputRow(formAssignee, m.assignee)}, lay.menuRows > 0),
		m.menuView(lay.menuRows),
		p.block([]string{m.statusRow()}, false),
		p.block(m.notesView(), false),
	)
	body = append(body, m.save.noteLine(m.th, itemFormHints[m.focus], m.width), "", m.bar.render(m.width))
	return modalBox(m.th, m.title, body, m.width)
}

func (m *itemFormModal) menuView(rows int) []string {
	if rows == 0 {
		return nil
	}
	return m.painter().indent(m.menu.lines(m.fieldWidth(), m.menu.pointed()))
}

func (m *itemFormModal) label(f itemFormField, shown bool) string {
	return m.painter().label(itemFormLabels[f], shown, m.focus == f && !m.save.busy())
}

func (m *itemFormModal) inputRow(f itemFormField, in textinput.Model) string {
	if m.save.busy() {
		in.Blur()
	}
	return m.label(f, true) + m.painter().fieldFill(in.View())
}

func (m *itemFormModal) statusRow() string {
	t := m.th
	fill := t.fillOnCard
	var l ln
	l.put(t, nil, fill, 0, spaces(inputFieldPad))
	l.put(t, t.dim, fill, 0, "‹")
	if len(m.statuses) > 0 {
		s := m.statuses[m.statusIdx]
		l.put(t, t.statusColor(s), fill, attrBold, " "+s.Name+" ")
	}
	l.put(t, t.dim, fill, 0, "›")
	l.fillTo(t, fill, m.fieldWidth())
	return m.label(formStatus, true) + l.String()
}

func (m *itemFormModal) notesView() []string {
	area := m.notes
	if m.save.busy() {
		area.Blur()
	}
	lines := strings.Split(area.View(), "\n")
	showingPlaceholder := m.notes.Value() == ""
	rows := make([]string, m.notesRows)
	for i := range rows {
		content := ""
		if i < len(lines) && (i == 0 || !showingPlaceholder) {
			content = lines[i]
		}
		rows[i] = m.label(formNotes, i == 0) + m.painter().fieldFill(content)
	}
	return rows
}
