#!/bin/bash
# AC-1: format, vet, staticcheck, build, tests and race tests, with every log
# kept. Usage: benchmark/ci/run-ci.sh [output-dir]
# Default output: benchmark/results/ci/<UTC timestamp>/ (summary.txt first).
set -u
REPO=$(cd "$(dirname "$0")/../.." && pwd)
STAMP=$(date -u +%Y%m%d-%H%M%S)
OUT=${1:-$REPO/benchmark/results/ci/$STAMP}
mkdir -p "$OUT"
export PATH=$PATH:/usr/local/go/bin:$HOME/go/bin
cd "$REPO" || exit 1
{
  echo "date_utc=$STAMP"
  go version
  go env GOOS GOARCH GOTOOLCHAIN CGO_ENABLED GOFLAGS
  grep -E "^go |^toolchain|quic-go " go.mod
  echo "git_head=$(git rev-parse HEAD 2>/dev/null)"
  echo "git_uncommitted_paths=$(git status --porcelain 2>/dev/null | wc -l)"
  command -v staticcheck >/dev/null && staticcheck -version
  nproc; uname -r
} > "$OUT/env.txt" 2>&1
: > "$OUT/summary.txt"
step() {
  local name=$1; shift
  local t0=$(date +%s)
  "$@" > "$OUT/$name.log" 2>&1
  local rc=$?
  echo "$name rc=$rc seconds=$(( $(date +%s) - t0 ))" | tee -a "$OUT/summary.txt"
}
gofmt_check() { local out; out=$(gofmt -l . | grep -v '^\.git/'); echo "$out"; test -z "$out"; }
step gofmt gofmt_check
step vet go vet ./...
if command -v staticcheck >/dev/null; then
  step staticcheck staticcheck ./...
else
  echo "staticcheck rc=skipped (not installed: go install honnef.co/go/tools/cmd/staticcheck@latest)" | tee -a "$OUT/summary.txt"
fi
step build env CGO_ENABLED=0 go build -trimpath -buildvcs=false -o /dev/null .
step test go test -count=1 -timeout 900s ./...
# Two packages at a time: TestLiveTenViewers plays ten viewers in real time and
# misses frames when the race detector and other packages take every CPU.
step race go test -race -p 2 -count=1 -timeout 1500s ./...
echo "data_races=$(grep -c 'WARNING: DATA RACE' "$OUT/race.log")" | tee -a "$OUT/summary.txt"
grep -E "^(--- FAIL|FAIL)" "$OUT/test.log" "$OUT/race.log" | head -40 >> "$OUT/summary.txt"
echo "logs: $OUT"
