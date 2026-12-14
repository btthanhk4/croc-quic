package main

import (
	"os"
	"runtime/pprof"
)

// cpuProfileEnv names a file for a CPU profile of the whole process. It is
// for the benchmark's E7 profiling runs only (benchmark/harness/bench.py
// sets it in separate runs that are not timed) and is inert when unset.
const cpuProfileEnv = "CROC_CPUPROFILE"

// startCPUProfile starts a CPU profile into path, if path is set and can be
// created. The returned function stops the profile and closes the file; it
// is safe to call when no profile was started.
func startCPUProfile(path string) func() {
	if path == "" {
		return func() {}
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return func() {}
	}
	if err := pprof.StartCPUProfile(f); err != nil {
		_ = f.Close()
		return func() {}
	}
	return func() {
		pprof.StopCPUProfile()
		_ = f.Close()
	}
}
