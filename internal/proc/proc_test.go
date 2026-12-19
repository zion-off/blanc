package proc_test

import (
	"testing"

	"github.com/zion-off/blanc/internal/proc"
)

func TestBuffer_KeepsOnlyTheFirstBytesAndAcceptsEveryWrite(t *testing.T) {
	b := proc.NewBuffer(5)
	for _, chunk := range []string{"abc", "defg", "hij"} {
		n, err := b.Write([]byte(chunk))
		if err != nil || n != len(chunk) {
			t.Fatalf("Write(%q) = %d, %v; a full buffer must still report the whole write", chunk, n, err)
		}
	}
	if got := b.String(); got != "abcde" {
		t.Errorf("buffer = %q, want the first five bytes", got)
	}
	if !b.Truncated() {
		t.Error("a buffer that dropped bytes does not say so")
	}
}

func TestBuffer_FilledExactlyIsNotTruncated(t *testing.T) {
	b := proc.NewBuffer(5)
	b.Write([]byte("abc"))
	b.Write([]byte("de"))
	b.Write(nil)
	if b.Truncated() || b.String() != "abcde" {
		t.Errorf("buffer = %q, truncated %v", b.String(), b.Truncated())
	}
}
