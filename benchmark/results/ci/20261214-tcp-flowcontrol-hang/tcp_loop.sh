#!/bin/bash
# Reproduce the intermittent tcp.test hang with -count=1 runs (the package's
# TestTCP and TestTCPctx use the fixed port 8381, so -count>1 cannot work).
# Each run has a 120 s timeout; the loop stops at the first failing run and
# keeps its full -v log. quictransport and cli run beside it for load.
export PATH=$PATH:/usr/local/go/bin
cd /mnt/c/Users/Admin/ltm-final/croc-quic || exit 1
S=/mnt/c/Users/Admin/AppData/Local/Temp/claude/s/201175683810/scratchpad
rm -f $S/tcp_loop2-*.log
for i in $(seq 1 15); do
  ( go test -count=1 -timeout 300s ./src/quictransport/ ./src/cli/ > /dev/null 2>&1 ) &
  side=$!
  start=$(date +%s)
  GOTRACEBACK=all go test -count=1 -v -timeout 120s ./src/tcp/ > $S/tcp_loop2-$i.log 2>&1
  rc=$?
  echo "run $i rc=$rc $(( $(date +%s) - start )) s $(date -u +%T)"
  wait $side
  if [ $rc -ne 0 ]; then echo "stopping at run $i"; break; fi
  rm -f $S/tcp_loop2-$i.log
done
