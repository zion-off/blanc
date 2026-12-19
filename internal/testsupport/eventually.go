package testsupport

import (
	"testing"
	"time"
)

const (
	eventuallyWithin = 5 * time.Second
	eventuallyEvery  = 10 * time.Millisecond
)

func Eventually(t testing.TB, what string, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(eventuallyWithin)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatalf("%s never happened", what)
		}
		time.Sleep(eventuallyEvery)
	}
}
