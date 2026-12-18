//go:build unix

package testsupport

import (
	"errors"
	"syscall"
	"testing"
)

func AssertProcessGone(t testing.TB, pid int) {
	t.Helper()
	if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
		t.Errorf("process %d still exists (kill -0 = %v)", pid, err)
	}
}
