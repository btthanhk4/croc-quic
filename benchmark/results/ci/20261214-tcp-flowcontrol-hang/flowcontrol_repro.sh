#!/bin/bash
# Reproduce the flow-control block of a message sent with no reader (see
# zz_flowcontrol_repro_test.go). The test file is copied into src/tcp for the
# runs and removed afterwards, whatever happens.
export PATH=$PATH:/usr/local/go/bin
REPO=/mnt/c/Users/Admin/ltm-final/croc-quic
S=$(cd "$(dirname "$0")" && pwd)
OUT=${1:-/tmp/flowcontrol_repro.log}
cd "$REPO" || exit 1
cp "$S/zz_flowcontrol_repro_test.go.txt" src/tcp/zz_flowcontrol_repro_test.go
trap 'rm -f "$REPO/src/tcp/zz_flowcontrol_repro_test.go"' EXIT
: > "$OUT"
go test -c -o /tmp/tcp-repro.test ./src/tcp/ || exit 1
rm -f "$REPO/src/tcp/zz_flowcontrol_repro_test.go"
run() { # size runs
  for i in $(seq 1 "$2"); do
    REPRO_SIZE=$1 REPRO_PORT=8397 timeout 60 /tmp/tcp-repro.test -test.run 'TestZZFlowControlSequentialSend$' -test.v -test.count=1 2>&1 \
      | grep -E "REPRO|^--- |^FAIL|panic" | sed "s/^/size=$1 run=$i: /" >> "$OUT"
  done
}
echo "go $(go version | cut -d' ' -f3), $(date -u +%FT%TZ)" >> "$OUT"
run 524288 3
run 1048576 12
run 2097152 3
echo "done $(date -u +%FT%TZ)" >> "$OUT"
rm -f /tmp/tcp-repro.test
