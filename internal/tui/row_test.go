package tui

import "testing"

func TestPlanRow_ShortContentKeepsNaturalWidths(t *testing.T) {
	g := planRow(44, 46, 12, 4, 11, false)
	if g.titleW != 12 || g.assignW != 4 || g.assignX != 14 {
		t.Fatalf("got %+v", g)
	}
	if g.statusX != 33 || g.statusW != 11 {
		t.Fatalf("status column misplaced: %+v", g)
	}
}

func TestPlanRow_TitleShrinksBeforeAssignee(t *testing.T) {
	g := planRow(44, 46, 60, 6, 11, false)
	if g.assignW != 6 {
		t.Fatalf("assignee shrank before the title: %+v", g)
	}
	if g.titleW >= 60 || g.titleW < rowMinTitle {
		t.Fatalf("title width %d should shrink but stay at or above %d", g.titleW, rowMinTitle)
	}
	if g.assignX+g.assignW > g.pencilX {
		t.Fatalf("assignee overlaps the pencil column: %+v", g)
	}
}

func TestPlanRow_AssigneeShrinksOnceTitleIsAtMinimum(t *testing.T) {
	g := planRow(34, 36, 40, 20, 11, false)
	if g.titleW != rowMinTitle {
		t.Fatalf("title width = %d, want %d", g.titleW, rowMinTitle)
	}
	if g.assignW >= 20 || g.assignW < 2 {
		t.Fatalf("assignee width = %d, want shrunk between 2 and 19", g.assignW)
	}
}

func TestPlanRow_AssigneeDroppedBeforeTitleBelowMinimum(t *testing.T) {
	g := planRow(24, 36, 40, 12, 11, false)
	if g.assignW != 0 {
		t.Fatalf("assignee should be dropped, got %+v", g)
	}
	if g.titleW < rowShrunkTitle {
		t.Fatalf("title width %d below floor %d", g.titleW, rowShrunkTitle)
	}
}

func TestPlanRow_StatusDroppedOnVeryNarrowCards(t *testing.T) {
	g := planRow(26, statusDropBelow-1, 20, 0, 11, false)
	if g.statusW != 0 {
		t.Fatalf("status column kept on a %d-column card: %+v", statusDropBelow-1, g)
	}
	g = planRow(30, statusDropBelow, 20, 0, 11, false)
	if g.statusW != 11 {
		t.Fatalf("status column dropped at %d columns: %+v", statusDropBelow, g)
	}
}

func TestPlanRow_UpdatedColumnSitsLeftOfStatus(t *testing.T) {
	g := planRow(70, 72, 20, 0, 11, true)
	if g.updatedX+rowUpdatedWidth != g.statusX {
		t.Fatalf("updated column not adjacent to status: %+v", g)
	}
	if g.pencilX+rowPencilWidth != g.updatedX {
		t.Fatalf("pencil column not adjacent to updated: %+v", g)
	}
}
