#!/bin/bash
# LS-AC2: one viewer behind a slow link, three healthy viewers, simulcast on.
#   a) 600 kbit/s with 2% loss on relay -> weak viewer
#   b) 200 kbit/s with 5% loss
# AC2_CASES="b" runs one case only. Results: benchmark/results/livestream/ac2-<UTC>/.
set -u
export PATH=/usr/local/go/bin:$PATH GOTOOLCHAIN=local
REPO=$(cd "$(dirname "$0")/../.." && pwd)
. "$REPO/benchmark/livebench/netlab.sh"
WORK=$(mktemp -d); chmod 755 "$WORK"
trap 'unshape_rcv; sudo -n pkill -f "$WORK/lb" ; rm -rf "$WORK"' EXIT
OUT=$REPO/benchmark/results/livestream/ac2-$(date -u +%Y%m%dT%H%M%SZ)
mkdir -p "$OUT"
(cd "$REPO" && go build -buildvcs=false -trimpath -o "$WORK/lb" ./benchmark/livebench) || exit 1
echo "commit $(git -C "$REPO" rev-parse HEAD)" > "$OUT/host.txt"
for case in "a 600 2" "b 200 5"; do
  set -- $case
  name=$1 rate=$2 loss=$3
  case " ${AC2_CASES:-a b} " in *" $name "*) ;; *) continue ;; esac
  port=$((19100 + RANDOM % 500))
  start_relay "$WORK" "$port"
  rm -f "$WORK/code"
  shape_rcv "$rate" "$loss"
  echo "$(date -u +%T) case $name: ${rate} kbit/s, ${loss}% loss ${RELAY_ENV:-}" | tee -a "$OUT/host.txt"
  qdiscs > "$OUT/$name-qdisc-before.txt"
  asuser cq-snd "$WORK/lb" host -relay 10.10.1.2:$port -pass "$WORK/pass" -pin "$PIN" -simulcast \
    -code-file "$WORK/code" -duration 110s -out "$OUT/$name-host.jsonl" &
  hpid=$!
  asuser cq-snd "$WORK/lb" view -relay 10.10.1.2:$port -pass "$WORK/pass" -pin "$PIN" -layer 0 -viewers 3 \
    -code-file "$WORK/code" -duration 100s -out "$OUT/$name-healthy.jsonl" &
  v1=$!
  asuser cq-rcv "$WORK/lb" view -relay 10.10.2.2:$port -pass "$WORK/pass" -pin "$PIN" -layer 0 -viewers 1 \
    -code-file "$WORK/code" -duration 100s -out "$OUT/$name-weak.jsonl" &
  v2=$!
  # Not a bare wait: the relay is a background job of this script too.
  wait "$hpid" "$v1" "$v2"
  qdiscs > "$OUT/$name-qdisc-after.txt"
  sudo -n pkill -f "$WORK/lb relay"; sleep 2
  unshape_rcv
done
python3 "$REPO/benchmark/livebench/analyze_net.py" ac2 "$OUT" | tee "$OUT/summary.md"
