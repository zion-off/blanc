package tui

// cardID names a card on screen. The card of a list takes its list's id;
// the feed's card stands for no list. Writes take list ids, so the two are
// different types.
type cardID int64

const (
	noCard cardID = 0
	feedID cardID = -1
)

func cardOf(list int64) cardID { return cardID(list) }

// list is the list whose card this is, or 0 for a card of no list.
func (id cardID) list() int64 {
	if id == feedID {
		return 0
	}
	return int64(id)
}
