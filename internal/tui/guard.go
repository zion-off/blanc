package tui

// loadGuard keeps a read from overwriting newer data. Only the answer to the
// newest read is taken, and the edits made while that read was on its way
// are replayed on top of its answer.
type loadGuard[T any] struct {
	asked   int
	waiting bool
	journal []func(T) T
}

// ask starts a read and returns its number. Edits made before it are
// already in the store, so its answer includes them; the one exception, a
// move that has not saved yet, is covered by the card, which keeps an answer
// that arrives while its moves save until they have.
func (g *loadGuard[T]) ask() int {
	g.asked++
	g.waiting, g.journal = true, nil
	return g.asked
}

// note records an edit made while a read is on its way.
func (g *loadGuard[T]) note(edit func(T) T) {
	if g.waiting {
		g.journal = append(g.journal, edit)
	}
}

// receive takes the answer to read seq. It reports false for the answer to
// an older read, which is dropped.
func (g *loadGuard[T]) receive(seq int, fresh T) (T, bool) {
	if !g.waiting || seq != g.asked {
		return fresh, false
	}
	for _, edit := range g.journal {
		fresh = edit(fresh)
	}
	g.waiting, g.journal = false, nil
	return fresh, true
}

// fail ends read seq without an answer; the data stays as edited.
func (g *loadGuard[T]) fail(seq int) {
	if seq == g.asked {
		g.waiting, g.journal = false, nil
	}
}

func (g *loadGuard[T]) pending() bool { return g.waiting }
