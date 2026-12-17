#!/bin/bash
# Local end-to-end run of croc live with headless Edge: relay, streamer
# (Studio, virtual camera, simulcast), viewer 1 from the start, viewer 2
# joining 30 s later. Every process started here is killed at the end.
# Runs on Windows in Git Bash with Microsoft Edge; everything is local unless
# REMOTE_RELAY is set.
# usage: CROC_EXE=croc.exe run_ui.sh <outdir> [duration_s]
#        STUDIO_PARAMS overrides the Studio test parameters (see live.js).
#        REMOTE_RELAY=host:port REMOTE_FP=<cert SHA-256> REMOTE_PASS=<file>
#        use a deployed relay instead of starting one; streamer and viewers
#        stay on this machine, so all timestamps share one clock.
set -u
S=${LIVE_UI_WORK:-$(cd "$(dirname "$0")" && pwd)/work}   # browser profiles
OUT=${1:?outdir}
DUR=${2:-95}
mkdir -p "$OUT"
EXE=${CROC_EXE:?set CROC_EXE to a Windows build of croc-quic}
EDGE="/c/Program Files (x86)/Microsoft/Edge/Application/msedge.exe"
PASS=livetest-local
PORT=19009
PIDS=()
DT_PORT=$((9300 + RANDOM % 600))

winpid() { cat /proc/$1/winpid 2>/dev/null; }
cleanup() {
  for p in "${PIDS[@]}"; do
    w=$(winpid "$p")
    [ -n "$w" ] && taskkill //T //F //PID "$w" >/dev/null 2>&1
    kill "$p" 2>/dev/null
  done
}
trap cleanup EXIT

edge() { # edge <name> <url> [extra flags]
  local ud
  # A profile per run and browser: a killed browser releases its profile
  # only after a while.
  mkdir -p "$S/profiles"
  ud=$(cygpath -w "$S/profiles/$(basename "$OUT")-$1")
  "$EDGE" --headless=new --user-data-dir="$ud" --no-first-run --no-default-browser-check ${3:-} \
    --disable-extensions --disable-component-extensions-with-background-pages \
    --disable-background-networking --disable-sync --disable-component-update \
    --use-fake-ui-for-media-stream --use-fake-device-for-media-stream \
    --autoplay-policy=no-user-gesture-required --window-size=1600,1000 \
    "$2" >"$OUT/edge-$1.log" 2>&1 &
  PIDS+=($!)
}

wait_line() { # wait_line <file> <regex> <timeout_s>
  local i=0
  while [ $i -lt $(($3 * 10)) ]; do
    grep -m1 -E "$2" "$1" 2>/dev/null && return 0
    sleep 0.1; i=$((i + 1))
  done
  return 1
}

T0=$(date +%s)
echo "start $(date -u +%FT%TZ)" >"$OUT/timeline.txt"
if [ -n "${REMOTE_RELAY:-}" ]; then
  COMMON=(--relay "$REMOTE_RELAY" --relay-cert-sha256 "${REMOTE_FP:?}" --pass "${REMOTE_PASS:?}")
  echo "remote relay" >>"$OUT/timeline.txt"
else
  "$EXE" --pass "$PASS" relay --host 127.0.0.1 --port $PORT >"$OUT/relay.log" 2>&1 &
  PIDS+=($!)
  FP=$(wait_line "$OUT/relay.log" 'certificate SHA-256' 20 | awk '{print $NF}')
  [ -n "$FP" ] || { echo "relay did not start"; exit 1; }
  COMMON=(--relay 127.0.0.1:$PORT --relay-cert-sha256 "$FP" --pass "$PASS")
fi

"$EXE" "${COMMON[@]}" live --no-browser --simulcast --metrics-file "$(cygpath -w "$OUT/host.jsonl")" >"$OUT/host.log" 2>&1 &
PIDS+=($!)
HURL=$(wait_line "$OUT/host.log" 'Live page:' 20 | awk '{print $NF}')
[ -n "$HURL" ] || { echo "streamer page missing"; exit 1; }
edge studio "$HURL${STUDIO_PARAMS:-&autostart=canvas&simulcast=1&switch=webcam@55,canvas@70&mute=80&snapshot=20,45,65&end=$((DUR - 8))}"
CODE=$(wait_line "$OUT/host.log" 'Invite code:' 40 | awk '{print $NF}')
[ -n "$CODE" ] || { echo "no invite code"; exit 1; }
echo "live $(( $(date +%s) - T0 ))s" >>"$OUT/timeline.txt"

# The late joiner's browser starts now, so that its start-up does not load
# the machine at the moment we measure; its page opens through DevTools.
edge viewer2 about:blank --remote-debugging-port=$DT_PORT

viewer() { # viewer <name> <extra page params> [devtools]
  "$EXE" "${COMMON[@]}" live --no-browser --code "$CODE" --metrics-file "$(cygpath -w "$OUT/$1.jsonl")" >"$OUT/$1.log" 2>&1 &
  PIDS+=($!)
  local url
  url=$(wait_line "$OUT/$1.log" 'Live page:' 20 | awk '{print $NF}')
  if [ -n "${3:-}" ]; then
    local enc
    enc=$(printf '%s' "$url$2" | sed 's/&/%26/g')
    curl -s -X PUT "http://127.0.0.1:$DT_PORT/json/new?$enc" >"$OUT/devtools-$1.json"
  else
    edge "$1" "$url$2"
  fi
  echo "$1 page $(( $(date +%s) - T0 ))s" >>"$OUT/timeline.txt"
}

viewer viewer1 "&unmute=1&snapshot=25,62"
sleep 30
viewer viewer2 "&snapshot=10" devtools

# Wait for the end of the live (the Studio ends it), then a little more.
while [ $(( $(date +%s) - T0 )) -lt $DUR ]; do sleep 1; done
echo "stop $(( $(date +%s) - T0 ))s" >>"$OUT/timeline.txt"
sleep 2
