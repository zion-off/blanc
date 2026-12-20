package domain

import (
	"strings"
	"unicode/utf8"
)

const (
	MaxNameLen     = 100
	MaxTitleLen    = 500
	MaxNotesLen    = 10000
	MaxAssigneeLen = 100
)

// validText reports text that is not valid UTF-8, which no store could
// keep and return byte for byte.
func validText(field, value string) error {
	if !utf8.ValidString(value) {
		return Invalid("%s must be valid UTF-8", field)
	}
	return nil
}

func singleLine(field, value string, max int, required bool) (string, error) {
	if err := validText(field, value); err != nil {
		return "", err
	}
	value = strings.TrimSpace(value)
	if required && value == "" {
		return "", Invalid("%s must not be empty", field)
	}
	if utf8.RuneCountInString(value) > max {
		return "", Invalid("%s must be at most %d characters", field, max)
	}
	if strings.ContainsAny(value, "\r\n") {
		return "", Invalid("%s must be a single line", field)
	}
	return value, nil
}

func ParseAssignee(raw string) (string, error) {
	return singleLine("assignee", raw, MaxAssigneeLen, false)
}

func IsDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
