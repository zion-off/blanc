package domain

// AutoScrollMode says when a list view scrolls past its finished items.
type AutoScrollMode string

const (
	AutoScrollOff    AutoScrollMode = "off"
	AutoScrollOpen   AutoScrollMode = "open"
	AutoScrollFollow AutoScrollMode = "follow"
)

func ParseAutoScrollMode(s string) (AutoScrollMode, error) {
	switch m := AutoScrollMode(s); m {
	case AutoScrollOff, AutoScrollOpen, AutoScrollFollow:
		return m, nil
	}
	return "", Invalid("%q must be one of off, open, follow", s)
}
