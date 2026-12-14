#!/bin/bash
# End-to-end test of a deployed croc-quic relay, run from a Windows client
# (Git Bash). It needs SSH access to the relay host (sudo for the relay
# password) and the Windows build that deploy_relay.sh leaves there.
#   A: sender and receiver on the client machine, both through the relay.
#   B: sender on the client machine (Windows), receiver on the relay host
#      (Linux), connecting to the relay's public address like any client.
# Both send 20 MiB of random bytes and compare SHA-256 at the two ends.
#
#   SRV=ubuntu@<relay host> KEY=<ssh key> RELAY=<relay host>:9009 \
#   FP=<relay certificate SHA-256> WORK=<scratch dir> OUT=<log dir> \
#   bash relay_e2e_test.sh 2>&1 | sed -E 's/([0-9]{1,3}\.){3}[0-9]{1,3}/<ipv4>/g'
#
# The logs in OUT are written with every IPv4 address replaced by <ipv4> and
# the relay password by <relay-pass>: the sender prints the receive command,
# password included.
set -u
: "${SRV:?ssh target of the relay host}" "${KEY:?ssh key}" "${RELAY:?relay host:port}"
: "${FP:?relay certificate SHA-256}" "${WORK:?scratch directory}" "${OUT:?log directory}"
ssh_() { ssh -i "$KEY" -o BatchMode=yes "$SRV" "$@"; }
now() { python -c "import time;print(f'{time.time():.3f}')"; }
secs() { python -c "import sys;print(round(float(sys.argv[2])-float(sys.argv[1]),2))" "$1" "$2"; }

rm -rf "$WORK"; mkdir -p "$WORK/send" "$WORK/recvA" "$OUT"
scp -q -i "$KEY" -o BatchMode=yes "$SRV:croc-build/croc-quic.exe" "$WORK/croc-quic.exe"
echo "client exe sha256: $(sha256sum "$WORK/croc-quic.exe" | cut -d' ' -f1)"
"$WORK/croc-quic.exe" --version
PASS=$(ssh_ 'sudo -n cat /etc/croc-quic/pass')
[ -n "$PASS" ] || { echo "no relay password"; exit 1; }
python -c "import os,sys; open(sys.argv[1],'wb').write(os.urandom(20*1024*1024))" "$WORK/send/test-20MiB.bin"
SRC_SHA=$(sha256sum "$WORK/send/test-20MiB.bin" | cut -d' ' -f1)
echo "source sha256: $SRC_SHA"
export CROC_RELAY=$RELAY CROC_RELAY_CERT_SHA256=$FP CROC_PASS=$PASS

echo "== A: client -> relay -> client  $(date -u +%T)Z"
export CROC_SECRET="e2e-a-$(date +%s)-$RANDOM"
t0=$(now)
( cd "$WORK/send" && "$WORK/croc-quic.exe" send test-20MiB.bin > "$WORK/A-sender.log" 2>&1
  echo "sender rc=$?" >> "$WORK/A-sender.log" ) &
SPID=$!
sleep 3
( cd "$WORK" && timeout 300 "$WORK/croc-quic.exe" --yes --overwrite --out recvA > "$WORK/A-receiver.log" 2>&1
  echo "receiver rc=$?" >> "$WORK/A-receiver.log" )
wait $SPID
t1=$(now)
tail -1 "$WORK/A-sender.log"; tail -1 "$WORK/A-receiver.log"
echo "A wall seconds, from sender start (receiver starts 3 s later): $(secs "$t0" "$t1")"
DST_SHA=$(sha256sum "$WORK/recvA/test-20MiB.bin" 2>/dev/null | cut -d' ' -f1)
echo "A received sha256: ${DST_SHA:-missing}  match=$([ "$DST_SHA" = "$SRC_SHA" ] && echo yes || echo NO)"

echo "== B: client (Windows) -> relay -> relay host (Linux)  $(date -u +%T)Z"
export CROC_SECRET="e2e-b-$(date +%s)-$RANDOM"
ssh_ 'rm -rf /tmp/e2e-recvB; mkdir -p /tmp/e2e-recvB'
t0=$(now)
( cd "$WORK/send" && "$WORK/croc-quic.exe" send test-20MiB.bin > "$WORK/B-sender.log" 2>&1
  echo "sender rc=$?" >> "$WORK/B-sender.log" ) &
SPID=$!
sleep 3
ssh_ "export CROC_PASS=\"\$(sudo -n cat /etc/croc-quic/pass)\" CROC_SECRET=$CROC_SECRET CROC_RELAY=$RELAY CROC_RELAY_CERT_SHA256=$FP
  cd /tmp && timeout 300 /usr/bin/croc --yes --overwrite --out /tmp/e2e-recvB > /tmp/e2e-B-receiver.log 2>&1
  echo \"receiver rc=\$?\" >> /tmp/e2e-B-receiver.log
  sha256sum /tmp/e2e-recvB/test-20MiB.bin | cut -d' ' -f1 > /tmp/e2e-B.sha"
wait $SPID
t1=$(now)
scp -q -i "$KEY" -o BatchMode=yes "$SRV:/tmp/e2e-B-receiver.log" "$WORK/B-receiver.log"
DST_SHA=$(ssh_ 'cat /tmp/e2e-B.sha')
tail -1 "$WORK/B-sender.log"; tail -1 "$WORK/B-receiver.log"
echo "B wall seconds, from sender start (receiver starts 3 s later): $(secs "$t0" "$t1")"
echo "B received sha256: ${DST_SHA:-missing}  match=$([ "$DST_SHA" = "$SRC_SHA" ] && echo yes || echo NO)"

echo "== relay journal (last 10 min)"
ssh_ 'sudo -n journalctl -u croc-quic --since "-10 min" --no-pager -o short-iso | grep -v "^.*croc\[[0-9]*\]: [|+]" | tail -8'
ssh_ 'rm -rf /tmp/e2e-recvB /tmp/e2e-B.sha /tmp/e2e-B-receiver.log'
for f in A-sender A-receiver B-sender B-receiver; do
  PASS="$PASS" python -c "
import os, re, sys
src, dst = sys.argv[1], sys.argv[2]
t = open(src, 'rb').read().decode('utf-8', 'replace')
t = t.replace(os.environ['PASS'], '<relay-pass>')
t = re.sub(r'\b(?:[0-9]{1,3}\.){3}[0-9]{1,3}\b', '<ipv4>', t)
open(dst, 'w', encoding='utf-8', newline='').write(t)
" "$WORK/$f.log" "$OUT/$f.log"
done
echo "== done $(date -u +%T)Z"
