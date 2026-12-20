package tui

import (
	"time"

	"github.com/zion-off/blanc/internal/domain"
)

const (
	statusColMin = 8
	statusColMax = 13
)

type statusBook struct {
	list  []domain.Status
	byKey map[string]domain.Status
	width int
}

func newStatusBook(statuses []domain.Status) *statusBook {
	b := &statusBook{list: statuses, byKey: make(map[string]domain.Status, len(statuses))}
	longest := 0
	for _, s := range statuses {
		b.byKey[s.Key] = s
		longest = max(longest, textWidth(s.Name))
	}
	b.width = clamp(longest, statusColMin, statusColMax)
	return b
}

func (b *statusBook) get(key string) domain.Status {
	if s, ok := b.byKey[key]; ok {
		return s
	}
	return domain.Status{Key: key, Name: key, Category: domain.CategoryOpen}
}

func (b *statusBook) category(key string) domain.Category { return b.get(key).Category }

func isCancelled(s domain.Status) bool { return s.Key == domain.StatusCancelled }

func updatedAgo(now, then time.Time) string {
	d := now.Sub(then)
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return itoa(int(d.Minutes())) + "m"
	case d < 24*time.Hour:
		return itoa(int(d.Hours())) + "h"
	case d < 30*24*time.Hour:
		return itoa(int(d.Hours()/24)) + "d"
	case d < 365*24*time.Hour:
		return itoa(int(d.Hours()/24/30)) + "mo"
	}
	return itoa(int(d.Hours()/24/365)) + "y"
}

func updatedLabel(now, then time.Time) string {
	if ago := updatedAgo(now, then); ago != "now" {
		return ago + " ago"
	}
	return "just now"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}
