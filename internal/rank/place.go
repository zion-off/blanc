package rank

import (
	"cmp"
	"errors"
	"fmt"
	"strings"
)

// Ranked is an item of a list: its id and its rank. A list orders its items
// by (rank, id).
type Ranked struct {
	ID   int64  `json:"id"`
	Rank string `json:"rank"`
}

// Compare orders a and b as a list orders its items: by rank, then by id.
func Compare(a, b Ranked) int {
	return cmp.Or(strings.Compare(a.Rank, b.Rank), cmp.Compare(a.ID, b.ID))
}

// Position names where a placement puts items.
type Position string

const (
	Top    Position = "top"
	Bottom Position = "bottom"
	Before Position = "before"
	After  Position = "after"
)

// Placement says where new or moved items go in a list. Before and After
// need the id of an anchor item in the list; Top and Bottom take none.
type Placement struct {
	Position Position `json:"position"`
	AnchorID int64    `json:"anchor_id,omitempty"`
}

// Plan is the outcome of Place: the ranks of the placed items, in order,
// and the new ranks of the items already in the list that had to change to
// make room for them.
type Plan struct {
	Ranks    []string `json:"ranks"`
	Rewrites []Ranked `json:"rewrites"`
}

var (
	ErrPlacement = errors.New("invalid placement")
	ErrAnchor    = errors.New("anchor is not in the list")
)

// Place works out the ranks of n items put into a list at a placement.
// siblings are the items of the list in (rank, id) order, without the items
// being placed. The n ranks are contiguous: no sibling sorts between them.
//
// Two siblings on either side of the place can share a rank, so no key fits
// between them. Place then gives the whole run of siblings with that rank
// distinct ranks in their current order, between the ranks of the siblings
// around the run, and returns the ones that changed as rewrites, in list
// order. Applied together with the new items, the rewrites keep every other
// item where it was.
//
// Place validates only the ranks on either side of the place, or on either
// side of a tied run across it; the tied ranks themselves are replaced, so
// a corrupt rank elsewhere in the list, or inside such a tie, does not get
// in the way. A rank of "" counts as an open end.
func Place(siblings []Ranked, at Placement, n int) (Plan, error) {
	if n < 1 {
		return Plan{}, fmt.Errorf("%w: %d items", ErrPlacement, n)
	}
	if err := checkOrder(siblings); err != nil {
		return Plan{}, err
	}
	gap, err := gapFor(siblings, at)
	if err != nil {
		return Plan{}, err
	}
	lower, upper, rewrites, err := boundsAt(siblings, gap)
	if err != nil {
		return Plan{}, err
	}
	ranks, err := Spread(lower, upper, n)
	if err != nil {
		return Plan{}, err
	}
	return Plan{Ranks: ranks, Rewrites: rewrites}, nil
}

func checkOrder(siblings []Ranked) error {
	for i := 1; i < len(siblings); i++ {
		prev, next := siblings[i-1], siblings[i]
		if Compare(prev, next) >= 0 {
			return fmt.Errorf("%w: item %d sorts after item %d", ErrOrder, prev.ID, next.ID)
		}
	}
	return nil
}

// Check reports a placement that fits no list: an unknown position or an
// anchor on Top or Bottom (ErrPlacement), or Before or After without an
// anchor (ErrAnchor, since no item has id 0). Whether the anchor is in the
// list is up to Place.
func (p Placement) Check() error {
	switch p.Position {
	case Top, Bottom:
		if p.AnchorID != 0 {
			return fmt.Errorf("%w: %s takes no anchor", ErrPlacement, p.Position)
		}
		return nil
	case Before, After:
		if p.AnchorID == 0 {
			return fmt.Errorf("%w: %s needs an anchor", ErrAnchor, p.Position)
		}
		return nil
	}
	return fmt.Errorf("%w: unknown position %q", ErrPlacement, p.Position)
}

// gapFor returns the index the placed items go in at: they sort after
// siblings[gap-1] and before siblings[gap].
func gapFor(siblings []Ranked, at Placement) (int, error) {
	if err := at.Check(); err != nil {
		return 0, err
	}
	switch at.Position {
	case Top:
		return 0, nil
	case Bottom:
		return len(siblings), nil
	}
	for i, s := range siblings {
		if s.ID == at.AnchorID {
			if at.Position == After {
				return i + 1, nil
			}
			return i, nil
		}
	}
	return 0, fmt.Errorf("%w: item %d", ErrAnchor, at.AnchorID)
}

// boundsAt returns the ranks the placed items go between, "" for an open
// end, after respacing a tie across the gap.
func boundsAt(siblings []Ranked, gap int) (lower, upper string, rewrites []Ranked, err error) {
	if gap > 0 {
		lower = siblings[gap-1].Rank
	}
	if gap < len(siblings) {
		upper = siblings[gap].Rank
	}
	if gap == 0 || gap == len(siblings) || lower != upper {
		return lower, upper, []Ranked{}, nil
	}
	start, end := tiedRun(siblings, gap)
	keys, err := Spread(rankAt(siblings, start-1), rankAt(siblings, end), end-start)
	if err != nil {
		return "", "", nil, err
	}
	rewrites = []Ranked{}
	for i, key := range keys {
		if key != siblings[start+i].Rank {
			rewrites = append(rewrites, Ranked{ID: siblings[start+i].ID, Rank: key})
		}
	}
	return keys[gap-1-start], keys[gap-start], rewrites, nil
}

// tiedRun returns the bounds [start, end) of the siblings that share the
// rank on both sides of gap.
func tiedRun(siblings []Ranked, gap int) (start, end int) {
	tie := siblings[gap].Rank
	start, end = gap-1, gap+1
	for start > 0 && siblings[start-1].Rank == tie {
		start--
	}
	for end < len(siblings) && siblings[end].Rank == tie {
		end++
	}
	return start, end
}

func rankAt(siblings []Ranked, i int) string {
	if i < 0 || i >= len(siblings) {
		return ""
	}
	return siblings[i].Rank
}
