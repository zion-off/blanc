package tui

import (
	"sort"
	"strings"

	"github.com/zion-off/blanc/internal/domain"
)

const (
	itemMarginX       = cardPadX - 1
	itemPadX          = 2
	itemContentX      = itemMarginX + itemPadX
	itemFooterRise    = 2
	itemFrameRows     = 3
	itemMaxTitleLines = 3
	scrollMargin      = 2
)

func itemTextWidth(panelW int) int { return max(1, panelW-2*itemContentX) }

// titleCache holds the wrapped lines of the titles of a card. Wrapping is
// the costly part of laying a card out, and every frame lays it out.
type titleCache struct {
	limit int
	lines map[titleKey][]string
}

type titleKey struct {
	title string
	textW int
}

func (c *titleCache) wrap(title string, textW, limit, keep int) []string {
	if c.lines == nil || c.limit != limit || len(c.lines) > 2*keep+itemMaxTitleLines {
		c.limit, c.lines = limit, map[titleKey][]string{}
	}
	key := titleKey{title, textW}
	lines, ok := c.lines[key]
	if !ok {
		lines = wrapTitle(title, textW, limit)
		c.lines[key] = lines
	}
	return lines
}

func wrapTitle(title string, textW, limit int) []string {
	lines := wrapText(title, textW)
	if len(lines) == 0 {
		return []string{""}
	}
	if len(lines) > limit {
		lines[limit-1] = strings.TrimRight(fit(strings.Join(lines[limit-1:], " "), textW), " ")
		lines = lines[:limit]
	}
	return lines
}

type itemMetrics struct {
	textW, bodyRows int
	captionRows     int
	items           int
	titles          *titleCache
}

func (m itemMetrics) frameRows() int { return itemFrameRows + m.captionRows }

func (m itemMetrics) titleLines(title string) []string {
	limit := clamp(m.bodyRows-m.frameRows(), 1, itemMaxTitleLines)
	return m.titles.wrap(title, m.textW, limit, m.items)
}

func (m itemMetrics) height(it domain.Item) int { return m.frameRows() + len(m.titleLines(it.Title)) }

func (m itemMetrics) pageSize() int { return max(1, m.bodyRows/(m.frameRows()+1)) }

// itemStack places items of differing heights one under the other. It holds
// the first line of each item and, last, the line after the last one.
type itemStack []int

func (m itemMetrics) stack(items []domain.Item) itemStack {
	s := make(itemStack, 1, len(items)+1)
	for _, it := range items {
		s = append(s, s[len(s)-1]+m.height(it))
	}
	return s
}

func (s itemStack) count() int { return len(s) - 1 }

func (s itemStack) top(i int) int { return s[i] }

func (s itemStack) bottom(i int) int { return s[i+1] }

func (s itemStack) footer(i int) int { return s.bottom(i) - itemFooterRise }

func (s itemStack) lines() int { return s[len(s)-1] }

func (s itemStack) at(line int) int {
	return clamp(sort.SearchInts(s, line+1)-1, 0, max(0, s.count()-1))
}

func (s itemStack) below(line int) int {
	return s.count() - sort.SearchInts(s[1:], line+1)
}
