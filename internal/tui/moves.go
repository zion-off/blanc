package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/zion-off/blanc/internal/domain"
)

// moveQueue saves the moves made in one card one at a time. A move shows
// at once, with a rank the view works out the way the store does, so the
// rows stay in (rank, id) order. The store learns the item's new place when
// the write before it has returned, so moves never race each other into a
// conflict, and several moves of one item while a write is out become a
// single write.
type moveQueue struct {
	inflight int64
	waiting  []int64
	moving   map[int64]*moving
	// stored holds the store's rank of every row the view ranked itself:
	// the moving items and the siblings their places respaced.
	stored map[int64]string
	parked *parkedRead
}

// moving is an item whose move is on its way or waits to be sent.
type moving struct{ mark *job }

// parkedRead is the answer to a read of the card, kept until the card's
// own moves have saved.
type parkedRead struct {
	seq   int
	items []domain.Item
}

func (q *moveQueue) saving() bool { return q.inflight != 0 }

func (q *moveQueue) unsaved(id int64) bool { return slices.Contains(q.waiting, id) }

// add queues the move of an item the card holds. It reports whether the
// item was not moving until now.
func (q *moveQueue) add(held domain.Item) (first bool) {
	if !q.unsaved(held.ID) {
		q.waiting = append(q.waiting, held.ID)
	}
	if q.moving[held.ID] != nil {
		return false
	}
	if q.moving == nil {
		q.moving = map[int64]*moving{}
	}
	q.moving[held.ID] = &moving{}
	q.hold(held)
	return true
}

// hold keeps the store's rank of rows the view is about to rank itself. A
// row it holds already keeps the rank it was held with.
func (q *moveQueue) hold(rows ...domain.Item) {
	if q.stored == nil {
		q.stored = map[int64]string{}
	}
	for _, it := range rows {
		if _, ok := q.stored[it.ID]; !ok {
			q.stored[it.ID] = it.Rank
		}
	}
}

// next takes the item whose move is sent next.
func (q *moveQueue) next() int64 {
	id := q.waiting[0]
	q.waiting = q.waiting[1:]
	return id
}

// keepPlace returns the record of an item to store in rows. While a move
// waits to be sent, every row the view ranked itself keeps the rank the
// view gave it, since the waiting move is sent relative to those rows; the
// store's rank is what a failed save goes back to.
func (q *moveQueue) keepPlace(it domain.Item, rows []domain.Item) domain.Item {
	_, held := q.stored[it.ID]
	i := rowIndex(rows, it.ID)
	if !held || i < 0 || !it.UpdatedAt.After(rows[i].UpdatedAt) {
		return it
	}
	q.stored[it.ID] = it.Rank
	if len(q.waiting) > 0 {
		it.Rank = rows[i].Rank
	}
	return it
}

// settle ends the move of an item that saved or left the card, unless it
// was moved again meanwhile. Once no move is left, the store has every
// rank the view gave.
func (q *moveQueue) settle(id int64) {
	if q.unsaved(id) {
		return
	}
	if m := q.moving[id]; m != nil {
		m.mark.finish(nil)
		delete(q.moving, id)
	}
	if len(q.moving) == 0 {
		q.stored = nil
	}
}

// drop ends every move and returns the store's rank of every row the view
// ranked itself.
func (q *moveQueue) drop() map[int64]string {
	for _, m := range q.moving {
		m.mark.finish(nil)
	}
	stored := q.stored
	q.inflight, q.waiting, q.moving, q.stored = 0, nil, nil, nil
	return stored
}

// park keeps the answer to a read that arrives while moves save; a newer
// answer replaces an older one.
func (q *moveQueue) park(seq int, items []domain.Item) {
	if q.parked == nil || seq > q.parked.seq {
		q.parked = &parkedRead{seq: seq, items: items}
	}
}

func (q *moveQueue) unpark() (*parkedRead, bool) {
	read := q.parked
	q.parked = nil
	return read, read != nil
}

// reorder moves an item within its card at once and queues the save.
func (c *controller) reorder(cd *card, id int64, at domain.Placement) tea.Cmd {
	held, ok := cd.holds(id)
	if !ok {
		return nil
	}
	var mark tea.Cmd
	if cd.moves.add(held) {
		mark = c.markMove(cd, id)
	}
	cd.move(id, at)
	cd.selectID(id)
	cd.anchor.stop()
	if cd.moves.saving() {
		return mark
	}
	return tea.Batch(mark, c.sendMove(cd))
}

// markMove marks the row of a moved item until its last move has saved.
func (c *controller) markMove(cd *card, id int64) tea.Cmd {
	j := newJob(pendingMark{board: c.ws.marks, key: rowMark(id)})
	cd.moves.moving[id].mark = j
	return j.owner.started(j)
}

// sendMove saves the place of the next waiting item, as it stands now.
func (c *controller) sendMove(cd *card) tea.Cmd {
	q := &cd.moves
	id := q.next()
	held, ok := cd.holds(id)
	if !ok {
		q.settle(id)
		return c.nextMove(cd)
	}
	q.inflight = id
	return c.ops.by(unmarked{}).moveItem(held, placementOf(cd.all, id, q.unsaved))
}

func (c *controller) nextMove(cd *card) tea.Cmd {
	if len(cd.moves.waiting) > 0 {
		return c.sendMove(cd)
	}
	if read, ok := cd.moves.unpark(); ok {
		c.ws.receiveRows(cd, read.seq, read.items)
	}
	return nil
}

// moveSaved takes the result of a move. An item moved again meanwhile
// keeps the place the view gave it until its last move saves. A failed move
// drops the queue and puts every row back where the store has it.
func (c *controller) moveSaved(msg moveSavedMsg) tea.Cmd {
	handled := msg.job.finish(msg.err)
	cd, ok := c.ws.cards[msg.listID]
	if !ok {
		return nil
	}
	if msg.err != nil {
		cd.restore(cd.moves.drop())
		return tea.Batch(c.nextMove(cd), c.reloadAfterFailure(msg.opResultMsg), c.failureNotice(msg.opResultMsg, handled))
	}
	p := c.ws.putWritten(msg.out.written)
	saved := cd.moves.inflight
	cd.moves.inflight = 0
	cd.moves.settle(saved)
	return tea.Batch(c.sched.request(p), c.nextMove(cd), c.resultNotice(msg.opResultMsg))
}
