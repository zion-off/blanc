package tui

// cardID names a card on screen. The card of a list takes its list's id;
// a column of the board stands for no list and has a negative id. Writes
// take list ids, so the two are different types.
type cardID int64

const noCard cardID = 0

func cardOf(list int64) cardID { return cardID(list) }

// list is the list whose card this is, or 0 for a card of no list.
func (id cardID) list() int64 {
	if id < 0 {
		return 0
	}
	return int64(id)
}
