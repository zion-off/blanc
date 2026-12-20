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

// ItemInput is an item to create: its content, authorship and times. The
// store gives it an id, the list it is created in and a rank.
type ItemInput struct {
	Title    string
	Notes    string
	Status   string
	Assignee string
	Authorship
	CreatedAt time.Time
	UpdatedAt time.Time
}

type ItemDraft struct {
	Title    string
	Notes    string
	Status   string
	Assignee string
	Meta     Meta
}

type ItemPatch struct {
	Title    *string
	Notes    *string
	Status   *string
	Assignee *string
	Creator  *Author
	Meta     MetaPatch
}

func (p ItemPatch) Empty() bool {
	return p.Title == nil && p.Notes == nil && p.Status == nil && p.Assignee == nil && p.Creator == nil && p.Meta.Empty()
}

type ItemFilter struct {
	Statuses []string
	Assignee string
	Text     string
}

func NewItem(listID int64, draft ItemDraft, by Author, now time.Time) (Item, error) {
	status := strings.TrimSpace(draft.Status)
	if status == "" {
		status = StatusTodo
	}
	it := Item{ListID: listID}
	patch := ItemPatch{Title: &draft.Title, Notes: &draft.Notes, Status: &status, Assignee: &draft.Assignee, Meta: MetaPatch{Set: draft.Meta}}
	if err := it.Apply(patch, by, now); err != nil {
		return Item{}, err
	}
	it.create(by)
	it.CreatedAt, it.UpdatedAt = now, now
	return it, nil
}

// Input is the item as an item to create.
func (it Item) Input() ItemInput {
	return ItemInput{
		Title: it.Title, Notes: it.Notes, Status: it.Status, Assignee: it.Assignee, Authorship: it.Authorship,
		CreatedAt: it.CreatedAt, UpdatedAt: it.UpdatedAt,
	}
}

func (it *Item) Apply(p ItemPatch, by Author, now time.Time) error {
	next := *it
	if p.Title != nil {
		title, err := singleLine("title", *p.Title, MaxTitleLen, true)
		if err != nil {
			return err
		}
		next.Title = title
	}
	if p.Notes != nil {
		if err := validText("notes", *p.Notes); err != nil {
			return err
		}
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
		assignee, err := ParseAssignee(*p.Assignee)
		if err != nil {
			return err
		}
		next.Assignee = assignee
	}
	if p.Creator != nil {
		if p.Creator.IsZero() {
			return Invalid("created_by must not be empty")
		}
		next.CreatedBy = *p.Creator
	}
	if err := next.amend(p.Meta, by); err != nil {
		return err
	}
	next.UpdatedAt = revised(it.UpdatedAt, now)
	*it = next
	return nil
}

// MoveTo records a move of the item to the list listID, which may be the
// list it is in. Its rank is unknown until the store picks one.
func (it *Item) MoveTo(listID int64, by Author, now time.Time) {
	it.ListID, it.Rank = listID, ""
	it.touch(by)
	it.UpdatedAt = revised(it.UpdatedAt, now)
}
