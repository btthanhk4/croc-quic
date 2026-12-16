#!/bin/bash
# LS-AC0: load the relay with 50, 100 and 200 viewers at 2 Mbit/s, with UDP
# GSO on and off. Run on the Linux test host as an ordinary user:
#   bash benchmark/livebench/ac0.sh [repetitions]
# The relay runs on CPU 0, the streamer and all viewers on CPU 1, over the
# loopback interface. Results: benchmark/results/livestream/ac0-<UTC>/.
set -u
REPS=${1:-3}
export PATH=/usr/local/go/bin:$PATH GOTOOLCHAIN=local
REPO=$(cd "$(dirname "$0")/../.." && pwd)
WORK=$(mktemp -d)
trap 'kill $(jobs -p) 2>/dev/null; rm -rf "$WORK"' EXIT
OUT=$REPO/benchmark/results/livestream/ac0-$(date -u +%Y%m%dT%H%M%SZ)
mkdir -p "$OUT"
(cd "$REPO" && go build -buildvcs=false -trimpath -o "$WORK/lb" ./benchmark/livebench) || exit 1
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 2 -subj "/CN=ac0" \
  -addext "subjectAltName=IP:127.0.0.1" -keyout "$WORK/key.pem" -out "$WORK/cert.pem" 2>/dev/null
openssl rand -hex 16 > "$WORK/pass"
{
  echo "commit $(git -C "$REPO" rev-parse HEAD)"
  echo "start $(date -u +%FT%TZ)"
  go version
  uname -r
  nproc
  lscpu | grep -E "Model name|Thread|Core"
  sysctl net.core.rmem_max net.core.wmem_max
  sha256sum "$WORK/lb" | cut -c1-64
} > "$OUT/host.txt"
port=19010
for rep in $(seq 1 "$REPS"); do
  for n in 50 100 200; do
    for gso in on off; do
      tag="n${n}-gso${gso}-r${rep}"
      port=$((port + 1))
      if [ "$gso" = off ]; then export QUIC_GO_DISABLE_GSO=true; else unset QUIC_GO_DISABLE_GSO; fi
      taskset -c 0 "$WORK/lb" relay -listen 127.0.0.1:$port -pass "$WORK/pass" -cert "$WORK/cert.pem" -key "$WORK/key.pem" > "$WORK/relay.out" 2>&1 &
      rpid=$!
      unset QUIC_GO_DISABLE_GSO
      sleep 1
      pin=$(grep -o "SHA-256 [0-9a-f]*" "$WORK/relay.out" | cut -d' ' -f2)
      python3 "$REPO/benchmark/livebench/sampler.py" "$rpid" "$OUT/$tag-relay.jsonl" &
      spid=$!
      echo "$(date -u +%T) $tag"
      taskset -c 1 timeout 300 "$WORK/lb" load -relay 127.0.0.1:$port -pass "$WORK/pass" -pin "$pin" \
        -viewers "$n" -duration 60s -warmup 10s -layer 1 -join-rate 25 -label "$tag" \
        -out "$OUT/$tag.json" > /dev/null 2> "$OUT/$tag.err"
      echo "exit=$?" >> "$OUT/$tag.err"
      kill "$rpid"; wait "$rpid" 2>/dev/null; wait "$spid" 2>/dev/null
      sleep 3
    done
  done
done
echo "end $(date -u +%FT%TZ)" >> "$OUT/host.txt"
python3 "$REPO/benchmark/livebench/analyze_ac0.py" "$OUT" > "$OUT/summary.md"
cat "$OUT/summary.md"
