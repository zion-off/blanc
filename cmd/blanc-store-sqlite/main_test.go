package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunFlags(t *testing.T) {
	cases := []struct {
		args       []string
		code       int
		stdout     string
		stderr     string
		stdoutNot  string
		stderrNone bool
	}{
		{args: []string{"--help"}, code: exitOK, stdout: "Usage: blanc-store-sqlite", stderrNone: true},
		{args: []string{"-h"}, code: exitOK, stdout: "Usage: blanc-store-sqlite", stderrNone: true},
		{args: []string{"help"}, code: exitOK, stdout: "Usage: blanc-store-sqlite", stderrNone: true},
		{args: []string{"--version"}, code: exitOK, stdout: "blanc-store-sqlite dev\n", stderrNone: true},
		{args: []string{"--bogus"}, code: exitUsage, stderr: "unknown option '--bogus'; try 'blanc-store-sqlite --help'", stdoutNot: "Usage"},
	}
	for _, tc := range cases {
		var out, errOut bytes.Buffer
		code := run(tc.args, strings.NewReader(""), &out, &errOut, func(string) string { return "" })
		if code != tc.code {
			t.Errorf("%v: exit %d, want %d", tc.args, code, tc.code)
		}
		if !strings.Contains(out.String(), tc.stdout) {
			t.Errorf("%v: stdout %q does not contain %q", tc.args, out.String(), tc.stdout)
		}
		if !strings.Contains(errOut.String(), tc.stderr) || (tc.stderrNone && errOut.Len() > 0) {
			t.Errorf("%v: stderr %q, want %q", tc.args, errOut.String(), tc.stderr)
		}
		if tc.stdoutNot != "" && strings.Contains(out.String(), tc.stdoutNot) {
			t.Errorf("%v: stdout must not contain %q", tc.args, tc.stdoutNot)
		}
	}
}

func TestRunServesUntilEOF(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	input := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocol_version":2,"options":{},"builtin_statuses":[]}}` + "\n"
	var out, errOut bytes.Buffer
	if code := run(nil, strings.NewReader(input), &out, &errOut, func(string) string { return "" }); code != exitOK {
		t.Fatalf("exit %d, stderr: %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), `"name":"sqlite"`) {
		t.Errorf("stdout %q does not contain the initialize result", out.String())
	}
	if strings.Contains(out.String(), "level=") {
		t.Error("logs must go to stderr, never stdout")
	}
}
