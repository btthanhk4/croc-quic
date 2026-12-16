#!/bin/bash
# LS-AC5: session life cycle on the lab network.
#   cut5   the streamer's link is cut for 5 s
#   cut12  cut for 12 s: longer than the QUIC idle timeout, so the streamer
#          must resume the room with resume_room
#   kick   the streamer kicks a viewer; the kicked viewer, from another
#          address, tries the old code; a newcomer uses the new code;
#          then end_live
# Results: benchmark/results/livestream/ac5-<UTC>/.
set -u
export PATH=/usr/local/go/bin:$PATH GOTOOLCHAIN=local
REPO=$(cd "$(dirname "$0")/../.." && pwd)
. "$REPO/benchmark/livebench/netlab.sh"
WORK=$(mktemp -d); chmod 755 "$WORK"
trap 'restore_snd; sudo -n pkill -f "$WORK/lb"; rm -rf "$WORK"' EXIT
OUT=$REPO/benchmark/results/livestream/ac5-$(date -u +%Y%m%dT%H%M%SZ)
mkdir -p "$OUT"
(cd "$REPO" && go build -buildvcs=false -trimpath -o "$WORK/lb" ./benchmark/livebench) || exit 1
echo "commit $(git -C "$REPO" rev-parse HEAD)" > "$OUT/host.txt"
mark() { echo "{\"t\":\"$(date -u +%Y-%m-%dT%H:%M:%S.%3NZ)\",\"event\":\"$1\"}" >> "$OUT/$2-marks.jsonl"; }
for cut in 5 12; do
  name=cut$cut
  port=$((19600 + RANDOM % 300))
  start_relay "$WORK" "$port"; rm -f "$WORK/code"
  asuser cq-snd "$WORK/lb" host -relay 10.10.1.2:$port -pass "$WORK/pass" -pin "$PIN" -simulcast \
    -code-file "$WORK/code" -duration 70s -out "$OUT/$name-host.jsonl" &
  hpid=$!
  asuser cq-rcv "$WORK/lb" view -relay 10.10.2.2:$port -pass "$WORK/pass" -pin "$PIN" -viewers 2 \
    -code-file "$WORK/code" -duration 60s -out "$OUT/$name-view.jsonl" &
  vpid=$!
  sleep 20; mark cut "$name"; cut_snd; sleep "$cut"; restore_snd; mark restore "$name"
  wait "$hpid" "$vpid"
  sudo -n pkill -f "$WORK/lb relay"; sleep 2
done
name=kick
port=$((19900 + RANDOM % 90))
start_relay "$WORK" "$port"; rm -f "$WORK/code" "$WORK/code.new"
asuser cq-snd "$WORK/lb" host -relay 10.10.1.2:$port -pass "$WORK/pass" -pin "$PIN" \
  -code-file "$WORK/code" -kick-after 15s -duration 40s -out "$OUT/kick-host.jsonl" &
hpid=$!
# The first viewer to join (lowest ID) is the one kicked: it joins from cq-snd.
asuser cq-snd "$WORK/lb" view -relay 10.10.1.2:$port -pass "$WORK/pass" -pin "$PIN" -viewers 1 \
  -code-file "$WORK/code" -duration 38s -out "$OUT/kick-kicked.jsonl" &
kpid=$!
sleep 3
asuser cq-rcv "$WORK/lb" view -relay 10.10.2.2:$port -pass "$WORK/pass" -pin "$PIN" -viewers 1 \
  -code-file "$WORK/code" -duration 45s -out "$OUT/kick-stayer.jsonl" &
spid=$!
sleep 17
# The kicked viewer comes back from the other address with the old code.
cp "$WORK/code" "$WORK/old"
asuser cq-rcv timeout 30 "$WORK/lb" view -relay 10.10.2.2:$port -pass "$WORK/pass" -pin "$PIN" -viewers 1 \
  -code-file "$WORK/old" -duration 3s -out "$OUT/kick-rejoin-old.jsonl" > "$OUT/kick-rejoin-old.txt" 2>&1
echo "exit=$?" >> "$OUT/kick-rejoin-old.txt"
asuser cq-rcv timeout 30 "$WORK/lb" view -relay 10.10.2.2:$port -pass "$WORK/pass" -pin "$PIN" -viewers 1 \
  -code-file "$WORK/code.new" -duration 5s -out "$OUT/kick-newcode.jsonl" > "$OUT/kick-newcode.txt" 2>&1
echo "exit=$?" >> "$OUT/kick-newcode.txt"
wait "$hpid" "$kpid" "$spid"
sudo -n pkill -f "$WORK/lb relay"
python3 "$REPO/benchmark/livebench/analyze_net.py" ac5 "$OUT" | tee "$OUT/summary.md"
