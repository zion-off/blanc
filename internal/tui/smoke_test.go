package tui

import (
	"os"
	"strconv"
	"strings"
	"testing"
)

func demoBackend() *fakeBackend {
	be := newFakeBackend()
	be.statuses = append(be.statuses, domainStatus("in-review", "In review", "active"), domainStatus("shipped", "Shipped", "closed"), domainStatus("someday", "Someday", "open"))
	be.seedList("Work", "Investigate why the nightly export job occasionally produces duplicate rows when two workers pick up the same shard after a restart", "Write the Q4 planning document", "Review pull request #482: pagination refactor", "Migrate the billing service to the new queue", "Fix flaky checkout test", "Update the on-call runbook", "Book offsite venue", "Sunset the legacy admin panel")
	be.lists[0].Assignee = "sam"
	for i, s := range []string{"in-progress", "in-progress", "in-review", "todo", "blocked", "done", "shipped", "cancelled"} {
		be.items[i].Status = s
	}
	be.items[0].Assignee = "alex"
	be.items[1].Assignee = "sam"
	be.items[1].Notes = "Cover headcount, budget and the three roadmap bets.\nDraft by Friday, review with Priya on Monday."
	be.seedList("Home", "Renew passport", "Buy groceries", "Fix the bathroom tap", "Call the dentist", "Plan the weekend trip", "Clean the garage")
	be.lists[1].Assignee = "sam"
	for i, s := range []string{"in-progress", "done", "blocked", "done", "someday", "someday"} {
		be.items[8+i].Status = s
	}
	be.seedList("Reading list", "Designing Data-Intensive Applications", "The Pragmatic Programmer", "A Philosophy of Software Design", "Crafting Interpreters")
	be.seedList("Side project: blanc", "Ship the first release", "Write the man page", "Add a Postgres backend", "Record a demo GIF")
	be.lists[3].Assignee = "sam"
	be.seedList("Empty list")
	var party []string
	for i := 1; i <= 15; i++ {
		party = append(party, "Party task "+strconv.Itoa(i))
	}
	be.seedList("Party planning", party...)
	be.lists[5].Assignee = "jo"
	return be
}

func dumpFrame(t *testing.T, h *harness, name string) {
	t.Helper()
	dir := os.Getenv("BLANC_DUMP")
	if dir == "" {
		return
	}
	if err := os.WriteFile(dir+"/"+name+".ansi", []byte(strings.ReplaceAll(h.m.frame, "\n", "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDumpFrames(t *testing.T) {
	if os.Getenv("BLANC_DUMP") == "" {
		t.Skip("set BLANC_DUMP=<dir> to write ANSI frames for visual review")
	}
	for _, theme := range []string{themeDark, themeLight} {
		for _, corners := range []string{cornersRounded, cornersSquare} {
			h := newHarnessWith(t, demoBackend(), harnessOpts{theme: theme, corners: corners, width: 120, height: 36})
			dumpFrame(t, h, theme+"-"+corners)
		}
	}
	h := newHarnessWith(t, demoBackend(), harnessOpts{width: 120, height: 36})
	h.keys("z")
	dumpFrame(t, h, "dark-max")
	h = newHarnessWith(t, demoBackend(), harnessOpts{width: 120, height: 36})
	h.keys("j", "s")
	dumpFrame(t, h, "dark-popover")
	h = newHarnessWith(t, demoBackend(), harnessOpts{width: 80, height: 24})
	dumpFrame(t, h, "dark-80x24")
}
