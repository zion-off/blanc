package tui

import (
	"strings"
	"testing"
)

func TestCardInset_AScrolledCardKeepsItsItemsOffTheHeaderAndFooter(t *testing.T) {
	be := newFakeBackend()
	var titles []string
	for i := range 30 {
		titles = append(titles, "task "+itoa(i+1))
	}
	be.seedList("Long", titles...)
	h := newHarnessWith(t, be, harnessOpts{width: 80, height: 24})
	cd := h.m.ws.cards[1]
	first := h.regionOf(hitRow, forItem(1)).y
	for offset := range 5 {
		cd.vp.offset = offset
		rows := strings.Split(h.screen(), "\n")
		if top := rows[first]; !strings.Contains(top, lowerThreeQuarterBlock) {
			t.Errorf("offset %d: first row has no inset: %q", offset, top)
		}
		if bottom := rows[first+cd.bodyRows-1]; !strings.Contains(bottom, lowerQuarterBlock) {
			t.Errorf("offset %d: last row has no inset: %q", offset, bottom)
		}
	}
}
