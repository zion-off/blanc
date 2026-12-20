package domain

import (
	"regexp"
	"strings"
)

type Category string

const (
	CategoryOpen   Category = "open"
	CategoryActive Category = "active"
	CategoryClosed Category = "closed"
)

func ParseCategory(s string) (Category, error) {
	switch c := Category(strings.ToLower(strings.TrimSpace(s))); c {
	case CategoryOpen, CategoryActive, CategoryClosed:
		return c, nil
	}
	return "", Invalid("category %q must be one of open, active, closed", s)
}

const (
	StatusTodo       = "todo"
	StatusInProgress = "in-progress"
	StatusBlocked    = "blocked"
	StatusDone       = "done"
	StatusCancelled  = "cancelled"
)

const (
	maxStatusKeyLen  = 32
	maxStatusNameLen = 40
)

var statusKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

type Status struct {
	Key      string
	Name     string
	Category Category
	Builtin  bool
	Position int
}

func NewStatus(key, name string, category Category) (Status, error) {
	key = strings.TrimSpace(key)
	if len(key) > maxStatusKeyLen || !statusKeyPattern.MatchString(key) {
		return Status{}, Invalid("status key %q must be lowercase letters, digits and dashes, start with a letter and be at most %d characters", key, maxStatusKeyLen)
	}
	if err := validText("status name", name); err != nil {
		return Status{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = key
	}
	if len([]rune(name)) > maxStatusNameLen || strings.ContainsAny(name, "\r\n\t") {
		return Status{}, Invalid("status name must be one line of at most %d characters", maxStatusNameLen)
	}
	if _, err := ParseCategory(string(category)); err != nil {
		return Status{}, err
	}
	return Status{Key: key, Name: name, Category: category}, nil
}

func (s Status) Closed() bool { return s.Category == CategoryClosed }

func BuiltinStatuses() []Status {
	return []Status{
		{Key: StatusTodo, Name: "To do", Category: CategoryOpen, Builtin: true, Position: 0},
		{Key: StatusInProgress, Name: "In progress", Category: CategoryActive, Builtin: true, Position: 1},
		{Key: StatusBlocked, Name: "Blocked", Category: CategoryActive, Builtin: true, Position: 2},
		{Key: StatusDone, Name: "Done", Category: CategoryClosed, Builtin: true, Position: 3},
		{Key: StatusCancelled, Name: "Cancelled", Category: CategoryClosed, Builtin: true, Position: 4},
	}
}
