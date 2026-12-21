package tui

import (
	tea "charm.land/bubbletea/v2"
)

const (
	pendingGlyph = "…"
	pendingGap   = 2
)

type markKey struct {
	list, item int64
	meta       string
}

func rowMark(item int64) markKey { return markKey{item: item} }

func metaMark(item int64, key string) markKey { return markKey{item: item, meta: key} }

func listMark(list int64) markKey { return markKey{list: list} }

type mark struct {
	saves map[*job]bool
	shown bool
}

type markBoard struct {
	marks map[markKey]*mark
}

func newMarkBoard() *markBoard { return &markBoard{marks: map[markKey]*mark{}} }

func (b *markBoard) add(k markKey, j *job) {
	m := b.marks[k]
	if m == nil {
		m = &mark{saves: map[*job]bool{}}
		b.marks[k] = m
	}
	m.saves[j] = true
}

func (b *markBoard) grace(k markKey, j *job) {
	if m := b.marks[k]; m != nil && m.saves[j] {
		m.shown = true
	}
}

func (b *markBoard) settle(jobs ...*job) {
	for k, m := range b.marks {
		for _, j := range jobs {
			delete(m.saves, j)
		}
		if len(m.saves) == 0 {
			delete(b.marks, k)
		}
	}
}

func (b *markBoard) shown(k markKey) bool {
	m := b.marks[k]
	return m != nil && m.shown
}

type pendingMark struct {
	board *markBoard
	key   markKey
}

func (p pendingMark) started(j *job) tea.Cmd {
	p.board.add(p.key, j)
	return j.graceTick()
}

func (p pendingMark) graced(j *job) { p.board.grace(p.key, j) }

// finished clears the mark when the write returns: by then the board shows
// what the write stored.
func (p pendingMark) finished(j *job, _ error) (errorShown bool) {
	p.board.settle(j)
	return false
}
