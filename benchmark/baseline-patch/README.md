# Baseline patch: croc v11.7.2 with timing marks and an opt-in CPU profile

`croc-v11.7.2-benchtiming.patch` adds the measurement hooks that croc-quic has
to the unmodified croc v11.7.2 (tag `v11.7.2`, commit `b58e88b7`), so that both
systems are timed and profiled by the same code. It changes no behaviour:
every timing hook is a call to `benchtiming.Mark`/`MarkEach`, which returns
immediately unless the environment variable `CROC_BENCH_TIMING` names a file,
and the CPU profile starts only when `CROC_CPUPROFILE` names a file (E7's
untimed profiling runs).

What the patch adds:

| File | Change |
|---|---|
| `src/benchtiming/benchtiming.go`, `clock_linux.go`, `clock_other.go` | new, byte-for-byte the files in croc-quic. On Linux the marks are CLOCK_MONOTONIC_RAW nanoseconds (`clock_linux.go`): one clock for all processes of the lab that no time-sync agent steps or slews; under WSL2 the wall clock was stepped back about 0.5 s every 32 s (see `benchmark/harness/lab.py`, section Clock). Every line of the timing file names its clock |
| `profile.go` | new, byte-for-byte the file in croc-quic: `startCPUProfile`, inert unless `CROC_CPUPROFILE` is set |
| `main.go` | starts the profile before the command runs and stops it before exit (two lines) |
| `src/croc/startup_timing.go` | the existing startup milestones (`relay-control-ready`, `peer-pake-complete`, `transport-ready`, `file-metadata-ready`, `recipient-ready`, `first-decrypted-data-byte`) are also written to the timing file |
| `src/comm/comm.go` | `dial-start` before the first relay dial; `transport-dial-start` / `transport-connected` around the first TCP connect (croc-quic marks the same names around its QUIC handshake); `first-data-frame-received` (T4) when the header of the first data frame reaches the receiver. For T4 the frame reader is split in two: `readWithDeadlineInto` now calls `readFrameInto`, the same body with an optional callback that sees the frame length once the header has arrived; only `ReceiveInto` (the receiver's data connections) passes one |
| `src/croc/croc.go` | `peer-first-message` when the first message from the peer arrives (T2, paired); `first-data-send` just before the sender hands its first data frame to the connection (T4); `last-byte-written` when the receiver has written the last byte of a file; `chunk-done` recorded in memory for every chunk the receiver completes (H4's chunk wait time), written out by `benchtiming.Flush()` right after `transfer-verified`; `transfer-verified` when every file is complete and its hash checked |

Only the first occurrence of a mark is recorded, except `last-byte-written`,
which is recorded for every file (the analysis uses the last one).

Apply and build:

```bash
git clone https://github.com/schollz/croc.git croc-v11.7.2
cd croc-v11.7.2
git checkout v11.7.2
git apply ../croc-quic/benchmark/baseline-patch/croc-v11.7.2-benchtiming.patch
CGO_ENABLED=0 go build -buildvcs=false -trimpath -o croc-baseline .
```

Check that the patch is instrumentation only: `git diff --stat` must show only
the eight files above, and every added line outside `src/benchtiming` and
`profile.go` must be an import, a `benchtiming.Mark*`/`Record`/`Flush`
call (or the `if err == nil` around one), one of the two profile lines in
`main.go`, or the `readFrameInto` split in `src/comm/comm.go` described above.
