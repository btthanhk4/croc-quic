#!/bin/bash
# Build the two binaries the harness runs (bench.py, BIN):
#   croc-baseline  croc v11.7.2 with benchmark/baseline-patch applied,
#                  from $BASELINE_SRC (default: ../croc-v11.7.2 beside this repo)
#   croc-quic      this repository
# into $BENCH_BIN (default /home/$BENCH_USER/bench/bin, where bench.py looks).
# Run as the normal user, not root (Go cache and module cache).
#
# Do not rebuild while a campaign runs: bench.py --resume continues a batch
# only with the binaries (SHA-256) that started it.
set -euo pipefail
REPO=$(cd "$(dirname "$0")/../.." && pwd)
BASELINE_SRC=${BASELINE_SRC:-$(dirname "$REPO")/croc-v11.7.2}
OUT=${BENCH_BIN:-/home/${BENCH_USER:-$(id -un)}/bench/bin}

if [ ! -f "$BASELINE_SRC/src/benchtiming/benchtiming.go" ]; then
  echo "$BASELINE_SRC has no src/benchtiming: apply benchmark/baseline-patch first" >&2
  echo "(see benchmark/baseline-patch/README.md)" >&2
  exit 1
fi
mkdir -p "$OUT"
build() {
  (cd "$1" && CGO_ENABLED=0 go build -buildvcs=false -trimpath -o "$2" .)
}
build "$BASELINE_SRC" "$OUT/croc-baseline"
build "$REPO" "$OUT/croc-quic"
sha256sum "$OUT/croc-baseline" "$OUT/croc-quic"
"$OUT/croc-baseline" --version
"$OUT/croc-quic" --version
