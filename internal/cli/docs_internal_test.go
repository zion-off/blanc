package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/spf13/pflag"

	"github.com/zion-off/blanc/internal/theme"
)

func rootHelpText(reg *Registry) string {
	var sb strings.Builder
	writeRootHelp(&sb, reg)
	return sb.String()
}

const manPagePath = "../../man/blanc.1"

var roffFont = regexp.MustCompile(`\\f[A-Z]|\\&`)

func manText(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(manPagePath)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(raw), `\-`, "-")
	return roffFont.ReplaceAllString(text, "")
}

func flagNames(fs *pflag.FlagSet) []string {
	var names []string
	fs.VisitAll(func(f *pflag.Flag) {
		names = append(names, "--"+f.Name)
		if f.Shorthand != "" {
			names = append(names, "-"+f.Shorthand)
		}
	})
	return names
}

func mentionsFlag(text, flag string) bool {
	pattern := `(^|[\s\["',])` + regexp.QuoteMeta(flag) + `($|[\s\]",=])`
	return regexp.MustCompile(`(?m)` + pattern).MatchString(text)
}

func isShort(flag string) bool { return !strings.HasPrefix(flag, "--") }

func TestEveryCommandAndFlagIsInHelpAndManPage(t *testing.T) {
	reg := DefaultRegistry()
	root := rootHelpText(reg)
	man := manText(t)

	for _, want := range []string{"--version", "blanc help"} {
		if !strings.Contains(root, want) {
			t.Errorf("root help lacks %q", want)
		}
		if !strings.Contains(man, want) {
			t.Errorf("man page lacks %q", want)
		}
	}

	for _, b := range reg.all() {
		name := strings.Join(b.words(), " ")
		if !strings.Contains(root, name) {
			t.Errorf("root help lacks command %q", name)
		}
		if !strings.Contains(man, name) {
			t.Errorf("man page lacks command %q", name)
		}

		var own bytes.Buffer
		writeCommandHelp(&own, b, nil)
		for _, flag := range flagNames(b.local) {
			if !isShort(flag) && !mentionsFlag(root, flag) {
				t.Errorf("root help lacks %s of %q", flag, name)
			}
			if !mentionsFlag(own.String(), flag) {
				t.Errorf("help of %q lacks %s", name, flag)
			}
			if !manMentionsFlagNear(man, name, flag) {
				t.Errorf("man page does not document %s under %q", flag, name)
			}
		}
	}

	for _, flag := range flagNames(bindCommand(&listLs{}).fs) {
		if !mentionsFlag(root, flag) {
			t.Errorf("root help lacks global flag %s", flag)
		}
		if !mentionsFlag(man, flag) {
			t.Errorf("man page lacks global flag %s", flag)
		}
	}
}

func manMentionsFlagNear(man, command, flag string) bool {
	return mentionsFlag(commandBlock(man, command), flag)
}

func commandBlock(man, command string) string {
	lines := strings.Split(man, "\n")
	var block []string
	depth, inside := 0, false
	for i, line := range lines {
		if !inside {
			inside = line == ".TP" && i+1 < len(lines) && isHeadingFor(lines[i+1], command)
			continue
		}
		switch {
		case strings.HasPrefix(line, ".RS"):
			depth++
		case strings.HasPrefix(line, ".RE"):
			depth--
		case depth == 0 && (line == ".TP" || strings.HasPrefix(line, ".SS") || strings.HasPrefix(line, ".SH")):
			return strings.Join(block, "\n")
		}
		block = append(block, line)
	}
	return strings.Join(block, "\n")
}

func isHeadingFor(line, command string) bool {
	for _, macro := range []string{".BI ", ".B "} {
		if rest, ok := strings.CutPrefix(line, macro); ok {
			rest = strings.NewReplacer(`"`, "", `\-`, "-").Replace(rest)
			return rest == command || strings.HasPrefix(rest, command+" ")
		}
	}
	return false
}

func TestEnvironmentVariablesAreDocumentedEverywhere(t *testing.T) {
	root := rootHelpText(DefaultRegistry())
	man := manText(t)
	for _, line := range environmentLines() {
		name := strings.ReplaceAll(line[0], "<KEY>", "")
		if !strings.Contains(root, line[0]) {
			t.Errorf("root help lacks %s", line[0])
		}
		if !strings.Contains(man, name) {
			t.Errorf("man page lacks %s", name)
		}
	}
	for _, topic := range []string{"blanc-store-", ".blanc/config.toml", "[[hook]]", "[keys]", "log_level", "log_file", "backend", "[store.", "theme", "request_timeout", "max_restarts", "command", "blanc-store-check", "blanc-store-sqlite", "[view.", "corners", "[colors.dark]", "[colors.light]", "default", "maximized"} {
		if !strings.Contains(man, topic) {
			t.Errorf("man page lacks %q", topic)
		}
	}
}

func TestLaunchFlagsAreDocumentedEverywhere(t *testing.T) {
	var launch launchFlags
	fs := quietFlagSet("launch")
	launch.Bind(fs)
	root := rootHelpText(DefaultRegistry())
	man := manText(t)
	for _, flag := range flagNames(fs) {
		if !mentionsFlag(root, flag) {
			t.Errorf("root help lacks launch flag %s", flag)
		}
		if !mentionsFlag(man, flag) {
			t.Errorf("man page lacks launch flag %s", flag)
		}
	}
}

func TestEveryThemeTokenIsInTheManPage(t *testing.T) {
	man := manText(t)
	for _, token := range theme.Tokens() {
		if !strings.Contains(man, "\n.B "+token+"\n") {
			t.Errorf("man page does not describe the color token %q", token)
		}
	}
}

func TestManPageLintsCleanly(t *testing.T) {
	path, err := filepath.Abs(manPagePath)
	if err != nil {
		t.Fatal(err)
	}
	if mandoc, err := exec.LookPath("mandoc"); err == nil {
		if out, err := exec.Command(mandoc, "-T", "lint", path).CombinedOutput(); err != nil || len(out) > 0 {
			t.Errorf("mandoc -T lint: %v\n%s", err, out)
		}
		return
	}
	groff, err := exec.LookPath("groff")
	if err != nil {
		t.Skip("neither mandoc nor groff is installed")
	}
	if out, err := exec.Command(groff, "-man", "-ww", "-z", path).CombinedOutput(); err != nil || len(out) > 0 {
		t.Errorf("groff -ww: %v\n%s", err, out)
	}
}
