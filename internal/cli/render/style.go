package render

type Style struct {
	Color bool
}

const (
	red   = "\x1b[31m"
	reset = "\x1b[0m"
)

func (s Style) Error(text string) string {
	if !s.Color {
		return text
	}
	return red + text + reset
}

func ColorEnabled(isTerminal bool, getenv func(string) string) bool {
	return isTerminal && getenv("NO_COLOR") == "" && getenv("TERM") != "dumb"
}
