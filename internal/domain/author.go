package domain

import "unicode"

const MaxAuthorLen = 100

var UserAuthor = Author{name: "user"}

// RetentionAuthor is the author of the archives and deletes a retention
// sweep makes, whichever process happens to run it.
var RetentionAuthor = Author{name: "blanc:retention"}

type Author struct{ name string }

func ParseAuthor(raw string) (Author, error) {
	value, err := singleLine("author", raw, MaxAuthorLen, true)
	if err != nil {
		return Author{}, err
	}
	if hasControl(value) {
		return Author{}, Invalid("author must not contain control characters")
	}
	return Author{name: value}, nil
}

func (a Author) String() string { return a.name }

func (a Author) IsZero() bool { return a.name == "" }

func (a Author) MarshalText() ([]byte, error) { return []byte(a.name), nil }

func (a *Author) UnmarshalText(text []byte) error {
	if len(text) == 0 {
		*a = Author{}
		return nil
	}
	parsed, err := ParseAuthor(string(text))
	if err != nil {
		return err
	}
	*a = parsed
	return nil
}

func hasControl(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}
