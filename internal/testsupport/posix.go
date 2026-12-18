package testsupport

import (
	"runtime"
	"testing"
)

func RequirePOSIX(t testing.TB) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs a POSIX shell and process model")
	}
}
