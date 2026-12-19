package text

import (
	"strings"
	"unicode/utf8"
)

const ellipsis = "…"

func OneLine(s string, limit int) string {
	return Truncate(strings.Join(strings.Fields(s), " "), limit)
}

func Truncate(s string, limit int) string {
	if limit <= 0 || utf8.RuneCountInString(s) <= limit {
		return s
	}
	runes := []rune(s)
	return strings.TrimRight(string(runes[:limit-1]), " ") + ellipsis
}

func ShortenHome(path, home string) string {
	if home == "" || (path != home && !strings.HasPrefix(path, home+"/")) {
		return path
	}
	return "~" + strings.TrimPrefix(path, home)
}

func ExpandHome(path, home string) string {
	if home == "" || (path != "~" && !strings.HasPrefix(path, "~/")) {
		return path
	}
	return home + strings.TrimPrefix(path, "~")
}
