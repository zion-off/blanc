package tui

import (
	"fmt"
	"testing"
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

func autoScrollCard(statuses ...string) *card {
	c := newCard(domain.ListSummary{List: domain.List{ID: 1}}, newTheme(themeDark, nil, ""))
	items := make([]domain.Item, len(statuses))
	for i, s := range statuses {
		items[i] = domain.Item{ID: int64(i + 1), ListID: 1, Title: fmt.Sprint("item ", i+1), Status: s}
	}
	c.set(items)
	return c
}

func TestAutoScroll(t *testing.T) {
	book := newStatusBook(append(domain.BuiltinStatuses(), domain.Status{Key: "shipped", Category: domain.CategoryClosed}))
	const done, todo = domain.StatusDone, domain.StatusTodo
	finish := func(c *card, ids ...int64) {
		for _, id := range ids {
			it, _ := c.holds(id)
			it.Status, it.UpdatedAt = done, it.UpdatedAt.Add(time.Second)
			c.setRows(putRow(c.all, it))
		}
	}
	var apply func(*card)
	tests := []struct {
		name     string
		settings AutoScrollSettings
		statuses []string
		then     func(*card)
		want     int64
	}{
		{name: "off", settings: AutoScrollSettings{When: domain.AutoScrollOff}, statuses: []string{done, todo}, want: 1},
		{name: "opens past closed statuses", settings: AutoScrollSettings{When: domain.AutoScrollOpen}, statuses: []string{done, "shipped", domain.StatusCancelled, todo, done}, want: 4},
		{name: "chosen statuses replace closed", settings: AutoScrollSettings{When: domain.AutoScrollOpen, Statuses: []string{"shipped"}}, statuses: []string{"shipped", done, todo}, want: 2},
		{name: "no statuses skips nothing", settings: AutoScrollSettings{When: domain.AutoScrollOpen, Statuses: []string{}}, statuses: []string{done, todo}, want: 1},
		{name: "all finished shows the end", settings: AutoScrollSettings{When: domain.AutoScrollOpen}, statuses: []string{done, done, done}, want: 3},
		{name: "open stays put", settings: AutoScrollSettings{When: domain.AutoScrollOpen}, statuses: []string{done, todo, todo}, then: func(c *card) { finish(c, 2) }, want: 2},
		{name: "follow advances", settings: AutoScrollSettings{When: domain.AutoScrollFollow}, statuses: []string{done, todo, todo}, then: func(c *card) { finish(c, 2) }, want: 3},
		{name: "follow stops after a selection", settings: AutoScrollSettings{When: domain.AutoScrollFollow}, statuses: []string{todo, todo, todo}, then: func(c *card) { c.selectID(3); finish(c, 1) }, want: 3},
		{name: "follow stops after a scroll", settings: AutoScrollSettings{When: domain.AutoScrollFollow}, statuses: []string{todo, todo, todo, todo, todo, todo}, then: func(c *card) { c.scroll(1, c.rows); finish(c, 1) }, want: 1},
		{name: "follow resumes on the first unfinished item", settings: AutoScrollSettings{When: domain.AutoScrollFollow}, statuses: []string{todo, todo}, then: func(c *card) { c.selectID(2); c.selectID(1); finish(c, 1) }, want: 2},
		{name: "follow stays on after a save reselects a finished item", settings: AutoScrollSettings{When: domain.AutoScrollFollow}, statuses: []string{todo, todo}, then: func(c *card) { finish(c, 1); apply(c); c.reselect(1) }, want: 2},
		{name: "follow resumes on a first unfinished item that changed meanwhile", settings: AutoScrollSettings{When: domain.AutoScrollFollow}, statuses: []string{todo, todo, todo, todo}, then: func(c *card) { c.selectID(3); finish(c, 1); apply(c); c.selectID(2); finish(c, 2) }, want: 3},
		{name: "a scroll that moves nothing keeps following", settings: AutoScrollSettings{When: domain.AutoScrollFollow}, statuses: []string{todo, todo}, then: func(c *card) { c.scroll(1, c.rows); finish(c, 1) }, want: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scroller := newAutoScroller(tt.settings, discardLog())
			c := autoScrollCard(tt.statuses...)
			apply = func(c *card) { scroller.apply(c, book, false) }
			scroller.apply(c, book, c.setBody(20, 40))
			if tt.then != nil {
				tt.then(c)
				apply(c)
			}
			if c.cursorID != tt.want {
				t.Errorf("selected item = %d, want %d", c.cursorID, tt.want)
			}
		})
	}
}

func TestAutoScroll_ScrollsTheFirstUnfinishedItemToTheTopAndHoldsWhileBusy(t *testing.T) {
	statuses := make([]string, 20)
	for i := range statuses {
		statuses[i] = domain.StatusTodo
		if i < 8 {
			statuses[i] = domain.StatusDone
		}
	}
	c := autoScrollCard(statuses...)
	book := newStatusBook(domain.BuiltinStatuses())
	scroller := newAutoScroller(AutoScrollSettings{When: domain.AutoScrollOpen}, discardLog())
	resized := c.setBody(20, 40)
	scroller.held = true
	scroller.apply(c, book, resized)
	if c.vp.offset != 0 {
		t.Fatalf("offset while held = %d, want 0", c.vp.offset)
	}
	scroller.held = false
	scroller.apply(c, book, false)
	if want := c.metrics().stack(c.rows).top(8) - scrollMargin; c.vp.offset != want {
		t.Errorf("offset = %d, want %d", c.vp.offset, want)
	}
}

func TestAutoScroll_MovingTheFirstUnfinishedItemDownKeepsItSelected(t *testing.T) {
	h := newHarness(t, threeLists(), nil)
	h.m.ws.scroller = newAutoScroller(AutoScrollSettings{When: domain.AutoScrollFollow}, discardLog())
	h.m.refresh()
	cd := h.m.ws.focused()
	h.keys("J")
	if it, _ := cd.selected(); it.ID != 1 || cd.rows[1].ID != 1 {
		t.Fatalf("selected = %d, second row = %d, want the moved item 1 for both", it.ID, cd.rows[1].ID)
	}
}
