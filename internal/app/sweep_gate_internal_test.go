package app

import (
	"errors"
	"testing"
	"time"
)

type readFailingLog struct{}

func (readFailingLog) LastSweep() (time.Time, error) { return time.Time{}, errors.New("corrupt") }
func (readFailingLog) RecordSweep(time.Time) error   { return nil }

func TestSweepGate_WaitsUntilAnIntervalAfterTheLastRecordedSweep(t *testing.T) {
	now := time.Date(2026, 5, 6, 7, 8, 9, 0, time.UTC)
	logAt := func(last time.Time) SweepLog { return &memorySweepLog{last: last} }
	for name, tc := range map[string]struct {
		log  SweepLog
		want time.Duration
	}{
		"just swept":                       {logAt(now), time.Hour},
		"another process swept 59 min ago": {logAt(now.Add(-59 * time.Minute)), time.Minute},
		"swept a microsecond late":         {logAt(now.Add(time.Microsecond - time.Hour)), time.Microsecond},
		"last sweep failed long ago":       {logAt(now.Add(-3 * time.Hour)), time.Hour},
		"never swept":                      {logAt(time.Time{}), time.Hour},
		"unreadable log":                   {readFailingLog{}, time.Hour},
		"log in the future":                {logAt(now.Add(time.Hour)), time.Hour},
	} {
		gate := sweepGate{log: tc.log, interval: time.Hour}
		if got := gate.wait(now); got != tc.want {
			t.Errorf("%s: wait = %v, want %v", name, got, tc.want)
		}
	}
}
