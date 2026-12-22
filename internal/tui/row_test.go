package tui

import "testing"

func TestPlanRow_StatusSitsAtTheRightEdge(t *testing.T) {
	g := planRow(40, 6, 11, false)
	if g.statusW != 11 || g.statusX != 29 || g.assignW != 6 {
		t.Fatalf("got %+v", g)
	}
}

func TestPlanRow_AssigneeShrinksBeforeStatus(t *testing.T) {
	g := planRow(20, 12, 11, false)
	if g.statusW != 11 || g.assignW != 7 {
		t.Fatalf("got %+v", g)
	}
}

func TestPlanRow_UpdatedSitsLeftOfTheStatus(t *testing.T) {
	g := planRow(60, 6, 11, true)
	if g.updatedX+g.updatedW+rowGap != g.statusX {
		t.Fatalf("got %+v", g)
	}
}

func TestPlanRow_UpdatedDroppedWithoutRoom(t *testing.T) {
	g := planRow(22, 4, 11, true)
	if g.updatedW != 0 {
		t.Fatalf("got %+v", g)
	}
}
