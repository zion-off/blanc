package domain

import "time"

type List struct {
	ID       int64
	Name     string
	Assignee string
	Archived bool
	// AutoArchive and AutoDelete let a retention sweep archive the list
	// when it has been idle, and delete it when it has been archived long
	// enough. A new list has both.
	AutoArchive bool
	AutoDelete  bool
	Authorship
	CreatedAt time.Time
	UpdatedAt time.Time
	// ArchivedAt is when the list was archived, zero while it is not. The
	// store keeps it and ignores the value a write sends.
	ArchivedAt time.Time
	// ActivityAt is the list's last activity: the latest of its own
	// updated_at and every write to its items. The store keeps it and
	// ignores the value a write sends.
	ActivityAt time.Time
}

type ListPatch struct {
	Name        *string
	Assignee    *string
	AutoArchive *bool
	AutoDelete  *bool
	Meta        MetaPatch
}

func (p ListPatch) Empty() bool {
	return p.Name == nil && p.Assignee == nil && p.AutoArchive == nil && p.AutoDelete == nil && p.Meta.Empty()
}

type ListSummary struct {
	List
	Open   int
	Active int
	Closed int
}

func (s ListSummary) Total() int { return s.Open + s.Active + s.Closed }

// CountByCategory returns the summary with its counts taken from items:
// each item counts toward the category categoryOf gives its status, and a
// category other than active or closed counts as open.
func (s ListSummary) CountByCategory(items []Item, categoryOf func(status string) Category) ListSummary {
	s.Open, s.Active, s.Closed = 0, 0, 0
	for _, it := range items {
		switch categoryOf(it.Status) {
		case CategoryActive:
			s.Active++
		case CategoryClosed:
			s.Closed++
		default:
			s.Open++
		}
	}
	return s
}

func PartitionArchived(summaries []ListSummary) (active, archived []ListSummary) {
	for _, s := range summaries {
		if s.Archived {
			archived = append(archived, s)
			continue
		}
		active = append(active, s)
	}
	return active, archived
}

func NewList(name, assignee string, by Author, now time.Time) (List, error) {
	l := List{AutoArchive: true, AutoDelete: true}
	if err := l.Apply(ListPatch{Name: &name, Assignee: &assignee}, by, now); err != nil {
		return List{}, err
	}
	l.create(by)
	l.CreatedAt, l.UpdatedAt = now, now
	return l, nil
}

func (l *List) Apply(p ListPatch, by Author, now time.Time) error {
	next := *l
	if p.Name != nil {
		name, err := singleLine("list name", *p.Name, MaxNameLen, true)
		if err != nil {
			return err
		}
		if IsDigits(name) {
			return Invalid("list name %q must not be only digits, to stay distinguishable from list ids", name)
		}
		next.Name = name
	}
	if p.Assignee != nil {
		assignee, err := ParseAssignee(*p.Assignee)
		if err != nil {
			return err
		}
		next.Assignee = assignee
	}
	if p.AutoArchive != nil {
		next.AutoArchive = *p.AutoArchive
	}
	if p.AutoDelete != nil {
		next.AutoDelete = *p.AutoDelete
	}
	if err := next.amend(p.Meta, by); err != nil {
		return err
	}
	next.UpdatedAt = revised(l.UpdatedAt, now)
	*l = next
	return nil
}

func (l *List) SetArchived(archived bool, by Author, now time.Time) {
	l.Archived = archived
	l.touch(by)
	l.UpdatedAt = revised(l.UpdatedAt, now)
}
