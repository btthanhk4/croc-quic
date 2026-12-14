// Package benchtiming records milestones of a transfer for the benchmark
// harness. It is inert unless the CROC_BENCH_TIMING environment variable
// names a file; then every first occurrence of a milestone appends one JSON
// line {"mark":..., "t_ns":..., "clock":..., "pid":...} to that file, and
// Flush writes each in-memory series as one line {"series":..., "t_ns":[...],
// "clock":..., "pid":...}. On Linux t_ns is CLOCK_MONOTONIC_RAW, a clock that
// all processes share and that is never stepped (clock_linux.go); elsewhere
// it is the wall clock. It writes no secret material: milestone names are
// fixed strings.
//
// The same package (byte for byte) is added to the croc v11.7.2 baseline by
// benchmark/baseline-patch so that both systems are measured identically.
package benchtiming

import (
	"encoding/json"
	"os"
	"sync"
)

const envVar = "CROC_BENCH_TIMING"

var (
	mu     sync.Mutex
	file   *os.File
	open   bool
	seen   = make(map[string]struct{})
	series = make(map[string][]int64)

	enabled = sync.OnceValue(func() bool { return os.Getenv(envVar) != "" })
)

type record struct {
	Mark  string `json:"mark"`
	TNs   int64  `json:"t_ns"`
	Clock string `json:"clock"`
	PID   int    `json:"pid"`
}

type seriesRecord struct {
	Series string  `json:"series"`
	TNs    []int64 `json:"t_ns"`
	Clock  string  `json:"clock"`
	PID    int     `json:"pid"`
}

// Enabled reports whether milestones are being recorded.
func Enabled() bool { return enabled() }

// Mark records the first occurrence of a milestone in this process.
func Mark(name string) { record1(name, true) }

// MarkEach records every occurrence of a milestone (for example the end of
// each file); the analysis uses the last one.
func MarkEach(name string) { record1(name, false) }

// Record appends the current time to the in-memory series name, for events
// too frequent to write one by one (one per completed chunk). A call costs a
// lock and an append; the series reaches the file at Flush.
func Record(name string) {
	if name == "" || !enabled() {
		return
	}
	t := now()
	mu.Lock()
	series[name] = append(series[name], t)
	mu.Unlock()
}

// Flush writes every series recorded so far, one line each, and empties them.
func Flush() {
	if !enabled() {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	f := openLocked()
	for name, times := range series {
		if f != nil {
			line, err := json.Marshal(seriesRecord{Series: name, TNs: times, Clock: clockName(), PID: os.Getpid()})
			if err == nil {
				_, _ = f.Write(append(line, '\n'))
			}
		}
		delete(series, name)
	}
}

func record1(name string, once bool) {
	t := now()
	if name == "" || !enabled() {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	if _, ok := seen[name]; ok && once {
		return
	}
	seen[name] = struct{}{}
	f := openLocked()
	if f == nil {
		return
	}
	line, err := json.Marshal(record{Mark: name, TNs: t, Clock: clockName(), PID: os.Getpid()})
	if err != nil {
		return
	}
	_, _ = f.Write(append(line, '\n'))
}

// openLocked opens the timing file on first use; mu must be held.
func openLocked() *os.File {
	if !open {
		open = true
		f, err := os.OpenFile(os.Getenv(envVar), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
		if err == nil {
			file = f
		}
	}
	return file
}
