package main

import (
	"strconv"
	"strings"
	"time"
)

const (
	frameworkMarker = "\x16"
	suiteName       = "Backend"
)

const (
	statusPass = "PASS"
	statusFail = "FAIL"
	statusSkip = "SKIP"
)

type caseResult struct {
	Name    string
	Status  string
	Elapsed time.Duration
	Output  []string
}

type collector struct {
	current string
	output  map[string][]string
	emit    func(caseResult)
}

func newCollector(emit func(caseResult)) *collector {
	return &collector{output: map[string][]string{}, emit: emit}
}

func (c *collector) feed(line string) {
	body, framework := strings.CutPrefix(line, frameworkMarker)
	if !framework {
		c.addOutput(line)
		return
	}
	fields := strings.Fields(body)
	switch {
	case len(fields) >= 2 && fields[0] == "===" && switchesTest(fields[1]):
		c.current = ""
		if len(fields) > 2 {
			c.current = fields[2]
		}
	case strings.HasPrefix(body, "--- "):
		c.result(body)
	}
}

func switchesTest(verb string) bool { return verb == "RUN" || verb == "NAME" || verb == "CONT" }

func (c *collector) addOutput(line string) {
	key := caseOf(c.current)
	if key == "" || strings.TrimSpace(line) == "" {
		return
	}
	c.output[key] = append(c.output[key], strings.TrimSpace(line))
}

func (c *collector) result(body string) {
	status, name, elapsed, ok := parseResult(body)
	if !ok || strings.Count(name, "/") != 1 || !strings.HasPrefix(name, suiteName+"/") {
		return
	}
	key := caseOf(name)
	c.emit(caseResult{Name: key, Status: status, Elapsed: elapsed, Output: c.output[key]})
	delete(c.output, key)
}

func caseOf(test string) string {
	parts := strings.SplitN(test, "/", 3)
	if len(parts) < 2 || parts[0] != suiteName {
		return ""
	}
	return parts[1]
}

func parseResult(body string) (status, name string, elapsed time.Duration, ok bool) {
	rest, found := strings.CutPrefix(body, "--- ")
	if !found {
		return "", "", 0, false
	}
	status, rest, found = strings.Cut(rest, ": ")
	if !found {
		return "", "", 0, false
	}
	open := strings.LastIndex(rest, " (")
	if open < 0 || !strings.HasSuffix(rest, "s)") {
		return "", "", 0, false
	}
	seconds, err := strconv.ParseFloat(strings.TrimSuffix(rest[open+2:], "s)"), 64)
	if err != nil {
		return "", "", 0, false
	}
	return status, rest[:open], time.Duration(seconds * float64(time.Second)), true
}
