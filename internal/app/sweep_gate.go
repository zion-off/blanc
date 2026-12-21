package app

import (
	"sync"
	"time"
)

// SweepInterval is the least time between two retention sweeps of one store
// from one machine.
const SweepInterval = time.Hour

// SweepLog keeps the time of the last successful retention sweep of one
// store from this machine.
type SweepLog interface {
	// LastSweep returns the time of the last recorded sweep, or the zero
	// time when none is recorded.
	LastSweep() (time.Time, error)
	RecordSweep(at time.Time) error
}

// sweepGate lets a sweep through at most once per interval.
type sweepGate struct {
	log      SweepLog
	interval time.Duration
}

// due reports whether a sweep may run at now. A log that cannot be read,
// or that records a time after now, does not hold a sweep back: the next
// recorded sweep replaces it.
func (g sweepGate) due(now time.Time) bool {
	last, err := g.log.LastSweep()
	if err != nil || last.After(now) {
		return true
	}
	return now.Sub(last) >= g.interval
}

// wait returns how long after now the next sweep is due: an interval after
// the last recorded one, whichever process recorded it. When that time has
// passed, because the last sweep failed or none is recorded, it is a whole
// interval, so a failing sweep is tried once per interval.
func (g sweepGate) wait(now time.Time) time.Duration {
	last, err := g.log.LastSweep()
	if err != nil || last.After(now) {
		return g.interval
	}
	if left := last.Add(g.interval).Sub(now); left > 0 {
		return left
	}
	return g.interval
}

func (g sweepGate) record(at time.Time) error {
	return g.log.RecordSweep(at)
}

// memorySweepLog is the SweepLog of a process that has nowhere to keep
// one: it gates the sweeps of that process alone.
type memorySweepLog struct {
	mu   sync.Mutex
	last time.Time
}

func (l *memorySweepLog) LastSweep() (time.Time, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.last, nil
}

func (l *memorySweepLog) RecordSweep(at time.Time) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.last = at
	return nil
}
