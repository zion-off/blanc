//go:build !unix

package testsupport

import "testing"

func AssertProcessGone(t testing.TB, pid int) {
	t.Helper()
	t.Skip("process liveness check needs POSIX signals")
}
