package domain

import (
	"strings"
	"time"
	"unicode/utf8"
)

type Item struct {
	ID       int64
	ListID   int64
	Title    string
	Notes    string
	Status   string
	Assignee string
	Rank     string
	Authorship
	CreatedAt time.Time
	UpdatedAt time.Time
}

type ItemDraft struct {
	Title    string
	Notes    string
	Status   string
	Assignee string
}

type ItemPatch struct {
	Title    *string
	Notes    *string
	Status   *string
	Assignee *string
}

type ItemFilter struct {
	Statuses []string
	Assignee string
	Text     string
}

func NewItem(listID int64, draft ItemDraft, rank string, now time.Time) (Item, error) {
	status := strings.TrimSpace(draft.Status)
	if status == "" {
		status = StatusTodo
	}
	it := Item{ListID: listID, Rank: rank}
	patch := ItemPatch{Title: &draft.Title, Notes: &draft.Notes, Status: &status, Assignee: &draft.Assignee}
	if err := it.Apply(patch, now); err != nil {
		return Item{}, err
	}
	it.CreatedAt, it.UpdatedAt = now, now
	return it, nil
}

func (it *Item) Apply(p ItemPatch, now time.Time) error {
	next := *it
	if p.Title != nil {
		title, err := singleLine("title", *p.Title, MaxTitleLen, true)
		if err != nil {
			return err
		}
		next.Title = title
	}
	if p.Notes != nil {
		if utf8.RuneCountInString(*p.Notes) > MaxNotesLen {
			return Invalid("notes must be at most %d characters", MaxNotesLen)
		}
		next.Notes = strings.TrimSpace(*p.Notes)
	}
	if p.Status != nil {
		status := strings.TrimSpace(*p.Status)
		if status == "" {
			return Invalid("status must not be empty")
		}
		next.Status = status
	}
	if p.Assignee != nil {
		assignee, err := singleLine("assignee", *p.Assignee, MaxAssigneeLen, false)
		if err != nil {
			return err
		}
		next.Assignee = assignee
	}
	next.UpdatedAt = revised(it.UpdatedAt, now)
	*it = next
	return nil
}

func (it *Item) Place(listID int64, rank string, now time.Time) {
	it.ListID, it.Rank = listID, rank
	it.UpdatedAt = revised(it.UpdatedAt, now)
}
