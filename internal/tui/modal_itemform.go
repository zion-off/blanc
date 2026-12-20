package tui

import (
	"log/slog"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/zion-off/blanc/internal/domain"
)

const (
	itemFormContentWidth = 58
	itemFormLabelWidth   = 11
	itemFormNotesRows    = 4
	itemFormFieldRows    = 1 + 2*inputFieldPadRows
	itemFormTitleTop     = 2
	itemFormAssigneeTop  = itemFormTitleTop + itemFormFieldRows
	itemFormMenuRow      = itemFormAssigneeTop + itemFormFieldRows
	itemFormStatusTop    = itemFormMenuRow
	itemFormNotesTop     = itemFormStatusTop + itemFormFieldRows
	itemFormTitleRow     = itemFormTitleTop + inputFieldPadRows
	itemFormAssigneeRow  = itemFormAssigneeTop + inputFieldPadRows
	itemFormBaseRows     = itemFormNotesTop + 2*inputFieldPadRows + 3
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

type itemFormLayout struct {
	menuRows   int
	statusTop  int
	status     int
	notesTop   int
	notesFirst int
	buttons    int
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

func (m *itemFormModal) saving() saveGuard { return m.save }

func (m *itemFormModal) fieldWidth() int { return m.width - itemFormLabelWidth }

func (m *itemFormModal) resize(termW, termH int) {
	room := termH - boxChromeH - itemFormBaseRows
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

func sizeInput(in *textinput.Model, width int) {
	in.SetWidth(width)
	pos := in.Position()
	in.CursorEnd()
	in.SetCursor(pos)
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

func (m *itemFormModal) layout() itemFormLayout {
	var l itemFormLayout
	if m.focus == formAssignee {
		l.menuRows = m.menu.rows()
	}
	l.statusTop = itemFormStatusTop + l.menuRows
	l.status = l.statusTop + inputFieldPadRows
	l.notesTop = itemFormNotesTop + l.menuRows
	l.notesFirst = l.notesTop + inputFieldPadRows
	l.buttons = l.notesFirst + m.notesRows + inputFieldPadRows + 2
	return l
}

func (m *itemFormModal) update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		return m.key(msg)
	case tea.PasteMsg:
		return m.edit(msg), false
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

func (m *itemFormModal) view() string {
	lay := m.layout()
	body := slices.Concat(
		m.block([]string{m.inputRow(formTitle, m.titleIn)}, false),
		m.block([]string{m.inputRow(formAssignee, m.assignee)}, lay.menuRows > 0),
		m.menuView(lay.menuRows),
		m.block([]string{m.statusRow()}, false),
		m.block(m.notesView(), false),
	)
	body = append(body, m.save.noteLine(m.th, itemFormHints[m.focus], m.width), "", m.bar.render())
	return modalBox(m.th, m.title, body, m.width)
}

func (m *itemFormModal) menuView(rows int) []string {
	if rows == 0 {
		return nil
	}
	lines := m.menu.lines(m.fieldWidth(), m.menu.pointed())
	for i, line := range lines {
		lines[i] = m.th.cardPad(itemFormLabelWidth) + line
	}
	return lines
}

func (m *itemFormModal) block(content []string, attached bool) []string {
	rows := make([]string, 0, len(content)+2*inputFieldPadRows)
	for range inputFieldPadRows {
		rows = append(rows, m.padRow(lowerHalfBlock))
	}
	rows = append(rows, content...)
	for range inputFieldPadRows {
		if attached {
			rows = append(rows, m.th.cardPad(itemFormLabelWidth)+m.th.paint(nil, m.th.fillOnCard, 0, spaces(m.fieldWidth())))
			continue
		}
		rows = append(rows, m.padRow(upperHalfBlock))
	}
	return rows
}

func (m *itemFormModal) padRow(block string) string {
	return m.th.cardPad(itemFormLabelWidth) + m.th.halfPadRow(m.th.fillOnCard, m.th.card, block, m.fieldWidth())
}

func (m *itemFormModal) label(f itemFormField, shown bool) string {
	if !shown {
		return m.th.cardPad(itemFormLabelWidth)
	}
	fg, a := m.th.dim, attr(0)
	if m.focus == f && !m.save.busy() {
		fg, a = m.th.text, attrBold
	}
	return m.th.paint(fg, m.th.card, a, fit(itemFormLabels[f], itemFormLabelWidth))
}

func (m *itemFormModal) edge() string {
	return m.th.paint(nil, m.th.fillOnCard, 0, spaces(inputFieldPad))
}

func (m *itemFormModal) fieldFill(content string) string {
	text := m.fieldWidth() - 2*inputFieldPad
	row := ansi.Truncate(content, text, "")
	return m.edge() + row + m.th.paint(nil, m.th.fillOnCard, 0, spaces(text-textWidth(row))) + m.edge()
}

func (m *itemFormModal) inputRow(f itemFormField, in textinput.Model) string {
	if m.save.busy() {
		in.Blur()
	}
	return m.label(f, true) + m.fieldFill(in.View())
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
		rows[i] = m.label(formNotes, i == 0) + m.fieldFill(content)
	}
	return rows
}
