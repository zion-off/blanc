package tui

import (
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/domain"
)

const (
	newListFieldWidth = 22
	newListFieldMin   = 10
)

type newListField struct {
	active bool
	input  textinput.Model
	save   *noticeSave
}

func newNewListField(th *theme) *newListField {
	input := textinput.New()
	input.Prompt = ""
	input.CharLimit = domain.MaxNameLen
	styleInput(&input, th)
	return &newListField{input: input}
}

func (f *newListField) open() tea.Cmd {
	f.active = true
	f.save = &noticeSave{}
	f.save.whenSaved(f.close)
	f.input.SetValue("")
	return f.input.Focus()
}

func (f *newListField) admits(msg tea.Msg) bool { return admitted(f.save, msg, f.close) }

func (f *newListField) progress() string { return f.save.progress() }

func (f *newListField) close() {
	f.active = false
	f.input.Blur()
	f.input.SetValue("")
}

func (f *newListField) update(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	f.input, cmd = f.input.Update(msg)
	return cmd
}

func (f *newListField) value() string { return strings.TrimSpace(f.input.Value()) }

func (f *newListField) text() (before, after string) {
	runes := []rune(f.input.Value())
	pos := clamp(f.input.Position(), 0, len(runes))
	return string(runes[:pos]), string(runes[pos:])
}

func validateListName(name string, active, archived []domain.ListSummary) error {
	if _, err := domain.NewList(name, "", domain.UserAuthor, time.Time{}); err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	if l, ok := namedList(active, name); ok {
		return domain.AlreadyExists("list", l.Name)
	}
	if l, ok := namedList(archived, name); ok {
		return domain.AlreadyExists("archived list", l.Name)
	}
	return nil
}

func namedList(lists []domain.ListSummary, name string) (domain.ListSummary, bool) {
	for _, l := range lists {
		if domain.SameListName(l.Name, name) {
			return l, true
		}
	}
	return domain.ListSummary{}, false
}
