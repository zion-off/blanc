package main

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func feedAll(lines ...string) []caseResult {
	var got []caseResult
	c := newCollector(func(r caseResult) { got = append(got, r) })
	for _, l := range lines {
		c.feed(l)
	}
	return got
}

func frame(s string) string { return frameworkMarker + s }

func TestCollector_PassAndFail(t *testing.T) {
	got := feedAll(
		frame("=== RUN   Backend"),
		frame("=== RUN   Backend/lists"),
		frame("--- PASS: Backend/lists (0.03s)"),
		frame("=== NAME  Backend"),
		frame("=== RUN   Backend/items"),
		"    contract.go:120: position 2 = \"x\", want id 7",
		"    contract.go:130: second problem",
		frame("--- FAIL: Backend/items (0.12s)"),
		frame("=== NAME  Backend"),
		frame("--- FAIL: Backend (0.15s)"),
		frame("=== NAME  "),
		frame("FAIL"),
	)
	want := []caseResult{
		{Name: "lists", Status: "PASS", Elapsed: 30 * time.Millisecond},
		{Name: "items", Status: "FAIL", Elapsed: 120 * time.Millisecond, Output: []string{
			`contract.go:120: position 2 = "x", want id 7`, "contract.go:130: second problem"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestCollector_NestedSubtestOutputBelongsToItsCase(t *testing.T) {
	got := feedAll(
		frame("=== RUN   Backend/feed"),
		frame("=== RUN   Backend/feed/inner"),
		"    deep failure message",
		frame("--- FAIL: Backend/feed/inner (0.01s)"),
		frame("=== NAME  Backend/feed"),
		frame("--- FAIL: Backend/feed (0.02s)"),
	)
	if len(got) != 1 || got[0].Name != "feed" || len(got[0].Output) != 1 || got[0].Output[0] != "deep failure message" {
		t.Errorf("got %+v", got)
	}
}

func TestCollector_TestOutputCannotImpersonateFrameworkLines(t *testing.T) {
	got := feedAll(
		frame("=== RUN   Backend/lists"),
		"--- PASS: Backend/forged (0.00s)",
		frame("--- FAIL: Backend/lists (0.01s)"),
	)
	if len(got) != 1 || got[0].Name != "lists" || got[0].Status != "FAIL" || len(got[0].Output) != 1 {
		t.Errorf("got %+v", got)
	}
}

func TestCollector_SkipAndIgnoredLines(t *testing.T) {
	got := feedAll(
		frame("=== RUN   Backend/search"),
		frame("=== PAUSE Backend/search"),
		"",
		frame("--- SKIP: Backend/search (0.00s)"),
		frame("--- PASS: Backend (0.00s)"),
		"stray line without a current test",
	)
	if len(got) != 1 || got[0].Status != "SKIP" {
		t.Errorf("got %+v", got)
	}
}

func TestParseResult_Rejects(t *testing.T) {
	for _, body := range []string{"--- PASS Backend/x (0.01s)", "--- PASS: Backend/x", "--- PASS: Backend/x (soon)", "=== RUN x"} {
		if _, _, _, ok := parseResult(body); ok {
			t.Errorf("parseResult(%q) accepted malformed input", body)
		}
	}
	if status, name, d, ok := parseResult("--- FAIL: Backend/a_b (1.50s)"); !ok || status != "FAIL" || name != "Backend/a_b" || d != 1500*time.Millisecond {
		t.Errorf("valid line misparsed: %v %v %v %v", status, name, d, ok)
	}
}

func TestTally(t *testing.T) {
	got := tallyOf([]caseResult{{Status: "PASS"}, {Status: "PASS"}, {Status: "FAIL"}, {Status: "SKIP"}})
	if s := got.String(); !strings.HasPrefix(s, "2 passed, 1 failed") || !strings.HasSuffix(s, "1 skipped") {
		t.Errorf("summary = %q", s)
	}
}
