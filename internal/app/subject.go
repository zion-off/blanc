package app

import "github.com/zion-off/blanc/internal/domain"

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
