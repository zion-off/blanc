package app

import (
	"fmt"

	"github.com/zion-off/blanc/internal/domain"
)

type Subject struct {
	Item *domain.Item
	List *domain.List
}

func ItemSubject(it domain.Item) Subject { return Subject{Item: &it} }

func ListSubject(l domain.List) Subject { return Subject{List: &l} }

func (s Subject) Assignee() string {
	switch {
	case s.Item != nil:
		return s.Item.Assignee
	case s.List != nil:
		return s.List.Assignee
	}
	return ""
}

// String names the subject as a person refers to it: item 3, or list
// "Work".
func (s Subject) String() string {
	switch {
	case s.Item != nil:
		return fmt.Sprintf("item %d", s.Item.ID)
	case s.List != nil:
		return fmt.Sprintf("list %q", s.List.Name)
	}
	return "no subject"
}
