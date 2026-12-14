//go:build linux

package benchtiming

import (
	"testing"

	"golang.org/x/sys/unix"
)

func rawNow(t *testing.T) int64 {
	t.Helper()
	var ts unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_MONOTONIC_RAW, &ts); err != nil {
		t.Fatal(err)
	}
	return ts.Nano()
}

// On Linux the marks must come from CLOCK_MONOTONIC_RAW, the one clock that
// every lab process shares and that no time-sync agent steps or slews.
func TestLinuxMarksUseMonotonicRaw(t *testing.T) {
	if clockName() != "monotonic_raw" {
		t.Fatalf("clock = %q, want monotonic_raw", clockName())
	}
	before := rawNow(t)
	got := now()
	after := rawNow(t)
	if got < before || got > after {
		t.Fatalf("now() = %d, not between the raw clock readings %d and %d", got, before, after)
	}
}
