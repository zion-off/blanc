package domain

import "time"

// revised returns the UpdatedAt for a write over a record last stamped prev.
// Stores compare it, at microsecond precision, to detect stale writes, so it
// must move forward on every change even when the clock stands still or
// steps back.
func revised(prev, now time.Time) time.Time {
	if now.Before(prev) {
		now = prev
	}
	return now.Truncate(time.Microsecond).Add(time.Microsecond)
}
