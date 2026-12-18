package render_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/zion-off/blanc/internal/cli/render"
)

func TestTableAlignedHasUppercaseHeaders(t *testing.T) {
	var out bytes.Buffer
	table := render.Table{Headers: []string{"id", "name"}, Rows: [][]string{{"1", "Work"}, {"22", "Home"}}}
	if err := table.Write(&out, true); err != nil {
		t.Fatal(err)
	}
	want := "ID  NAME\n1   Work\n22  Home\n"
	if out.String() != want {
		t.Errorf("aligned = %q, want %q", out.String(), want)
	}
}

func TestTableMachineOutputIsTabSeparatedWithoutHeaders(t *testing.T) {
	var out bytes.Buffer
	table := render.Table{Headers: []string{"id", "name"}, Rows: [][]string{{"1", "a\tb\nc"}}}
	if err := table.Write(&out, false); err != nil {
		t.Fatal(err)
	}
	if out.String() != "1\ta b c\n" {
		t.Errorf("machine = %q", out.String())
	}
}

func TestFields(t *testing.T) {
	fields := []render.Field{{Name: "ID", Value: "1"}, {Name: "Log level", Value: "info"}, {Name: "Notes", Value: "a\nb"}}

	var aligned bytes.Buffer
	if err := render.WriteFields(&aligned, fields, true); err != nil {
		t.Fatal(err)
	}
	if want := "ID:         1\nLog level:  info\nNotes:      a\n            b\n"; aligned.String() != want {
		t.Errorf("aligned = %q, want %q", aligned.String(), want)
	}

	var machine bytes.Buffer
	if err := render.WriteFields(&machine, fields, false); err != nil {
		t.Fatal(err)
	}
	if want := "id\t1\nlog_level\tinfo\nnotes\ta\\nb\n"; machine.String() != want {
		t.Errorf("machine = %q, want %q", machine.String(), want)
	}
}

func TestJSONPrettyOnlyWhenAsked(t *testing.T) {
	var compact, pretty bytes.Buffer
	value := map[string]string{"html": "<b>"}
	if err := render.JSON(&compact, value, false); err != nil {
		t.Fatal(err)
	}
	if err := render.JSON(&pretty, value, true); err != nil {
		t.Fatal(err)
	}
	if compact.String() != "{\"html\":\"<b>\"}\n" {
		t.Errorf("compact = %q", compact.String())
	}
	if !strings.Contains(pretty.String(), "\n  \"html\"") {
		t.Errorf("pretty = %q", pretty.String())
	}
}

func TestColorEnabled(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	cases := []struct {
		name string
		tty  bool
		env  map[string]string
		want bool
	}{
		{"terminal", true, nil, true},
		{"piped", false, nil, false},
		{"NO_COLOR", true, map[string]string{"NO_COLOR": "1"}, false},
		{"dumb terminal", true, map[string]string{"TERM": "dumb"}, false},
	}
	for _, tc := range cases {
		if got := render.ColorEnabled(tc.tty, env(tc.env)); got != tc.want {
			t.Errorf("%s: ColorEnabled = %v, want %v", tc.name, got, tc.want)
		}
	}
	if (render.Style{Color: true}).Error("x") == "x" || (render.Style{}).Error("x") != "x" {
		t.Error("Style.Error must add color only when enabled")
	}
}

func TestMachineFieldsEscapeBackslashSoEscapesDecodeUnambiguously(t *testing.T) {
	literal := []render.Field{{Name: "Notes", Value: `x\ny`}}
	newline := []render.Field{{Name: "Notes", Value: "x\ny"}}

	var a, b bytes.Buffer
	if err := render.WriteFields(&a, literal, false); err != nil {
		t.Fatal(err)
	}
	if err := render.WriteFields(&b, newline, false); err != nil {
		t.Fatal(err)
	}
	if want := "notes\tx\\\\ny\n"; a.String() != want {
		t.Errorf("literal backslash = %q, want %q", a.String(), want)
	}
	if want := "notes\tx\\ny\n"; b.String() != want {
		t.Errorf("newline = %q, want %q", b.String(), want)
	}
}
