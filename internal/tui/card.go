package tui

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/domain"
)

type card struct {
	list      domain.ListSummary
	rows      []domain.Item
	loaded    bool
	cursorID  int64
	vp        viewport
	bodyRows  int
	query     string
	filter    textinput.Model
	filtering bool
	filterSeq int
}

func newCard(list domain.ListSummary, th *theme) *card {
	input := textinput.New()
	input.Prompt = ""
	styleInput(&input, th)
	input.CharLimit = 80
	return &card{list: list, filter: input}
}

func (c *card) setBody(rows int) {
	rows = max(0, rows)
	resized := rows != c.bodyRows
	c.bodyRows = rows
	c.vp.clamp(c.bodyRows, len(c.rows))
	if resized {
		c.vp.reveal(c.index(), c.bodyRows, len(c.rows))
	}
}

func (c *card) index() int {
	for i, it := range c.rows {
		if it.ID == c.cursorID {
			return i
		}
	}
	return 0
}

func (c *card) indexOf(id int64) int {
	for i, it := range c.rows {
		if it.ID == id {
			return i
		}
	}
	return -1
}

func (c *card) setItems(items []domain.Item) {
	previous := c.index()
	c.rows, c.loaded = items, true
	if len(items) == 0 {
		c.cursorID = 0
		c.vp.offset = 0
		return
	}
	if c.indexOf(c.cursorID) < 0 {
		c.cursorID = items[clamp(previous, 0, len(items)-1)].ID
	}
	c.vp.clamp(c.bodyRows, len(items))
	c.vp.reveal(c.index(), c.bodyRows, len(items))
}

func (c *card) selected() (domain.Item, bool) {
	if len(c.rows) == 0 {
		return domain.Item{}, false
	}
	return c.rows[c.index()], true
}

func (c *card) find(id int64) (domain.Item, bool) {
	if i := c.indexOf(id); i >= 0 {
		return c.rows[i], true
	}
	return domain.Item{}, false
}

func (c *card) selectID(id int64) bool {
	i := c.indexOf(id)
	if i < 0 {
		return false
	}
	c.cursorID = id
	c.vp.reveal(i, c.bodyRows, len(c.rows))
	return true
}

func (c *card) navigate(a action) {
	if len(c.rows) == 0 {
		return
	}
	next := moveCursor(a, c.index(), len(c.rows), c.bodyRows)
	c.cursorID = c.rows[next].ID
	c.vp.reveal(next, c.bodyRows, len(c.rows))
}

func (c *card) scroll(delta int) { c.vp.scroll(delta, c.bodyRows, len(c.rows)) }

func (c *card) hiddenBelow() int {
	return max(0, len(c.rows)-(c.vp.offset+c.bodyRows))
}

func (c *card) neighbourAfterRemoval(id int64) int64 {
	idx := c.indexOf(id)
	switch {
	case idx < 0:
		return 0
	case idx+1 < len(c.rows):
		return c.rows[idx+1].ID
	case idx > 0:
		return c.rows[idx-1].ID
	}
	return 0
}

func (c *card) moveTarget(down bool, count int) (domain.Placement, bool) {
	if len(c.rows) == 0 {
		return domain.Placement{}, false
	}
	idx := c.index()
	if down {
		target := min(idx+max(1, count), len(c.rows)-1)
		if target == idx {
			return domain.Placement{}, false
		}
		return domain.PlaceAfter(c.rows[target].ID), true
	}
	target := max(idx-max(1, count), 0)
	if target == idx {
		return domain.Placement{}, false
	}
	return domain.PlaceBefore(c.rows[target].ID), true
}

func (c *card) startFilter() tea.Cmd {
	c.filtering = true
	c.filter.SetValue(c.query)
	c.filter.CursorEnd()
	return c.filter.Focus()
}

func (c *card) draft() string { return strings.TrimSpace(c.filter.Value()) }

func (c *card) editFilter(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	c.filter, cmd = c.filter.Update(msg)
	c.filterSeq++
	return cmd
}

func (c *card) stopFilterEdit() {
	c.filtering = false
	c.filter.Blur()
}

func (c *card) commitFilter() bool {
	changed := c.query != c.draft()
	c.query = c.draft()
	return changed
}

func (c *card) clearFilter() bool {
	changed := c.query != "" || c.filter.Value() != ""
	c.stopFilterEdit()
	c.filter.SetValue("")
	c.query = ""
	c.filterSeq++
	return changed
}

func (c *card) filterActive() bool { return c.query != "" || c.filtering }

func (c *card) doneCount() (done, total int) {
	return c.list.Closed, c.list.Total()
}
