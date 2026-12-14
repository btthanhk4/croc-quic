//go:build !linux

package benchtiming

import "time"

// clockName returns the name of the clock that now() reads. The benchmark
// lab is Linux only; elsewhere the wall clock is the only clock that every
// process shares.
func clockName() string { return "realtime" }

// now returns the current wall-clock time in nanoseconds.
func now() int64 { return time.Now().UnixNano() }
