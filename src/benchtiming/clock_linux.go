//go:build linux

package benchtiming

import (
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

// The lab runs sender, relay and receiver as separate processes on one Linux
// kernel, so the analysis subtracts marks of different processes. The marks
// therefore use CLOCK_MONOTONIC_RAW: one system-wide clock, like
// CLOCK_REALTIME, but never stepped or slewed. Under WSL2 the wall clock was
// stepped back by about 0.5 s every 32 s by two time-sync agents, which
// would corrupt any interval it falls into (see benchmark/harness/lab.py).
var useRaw = sync.OnceValue(func() bool {
	var ts unix.Timespec
	return unix.ClockGettime(unix.CLOCK_MONOTONIC_RAW, &ts) == nil
})

// clockName returns the name of the clock that now() reads; every line of
// the timing file carries it.
func clockName() string {
	if useRaw() {
		return "monotonic_raw"
	}
	return "realtime"
}

// now returns the current time of the timing clock in nanoseconds. The
// clock is chosen once per process, so the values of one file are always
// comparable.
func now() int64 {
	if useRaw() {
		var ts unix.Timespec
		if unix.ClockGettime(unix.CLOCK_MONOTONIC_RAW, &ts) == nil {
			return ts.Nano()
		}
	}
	return time.Now().UnixNano()
}
