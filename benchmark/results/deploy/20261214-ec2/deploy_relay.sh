#!/bin/bash
# Build croc-quic from the pushed GitHub commit and deploy the relay with
# systemd, following docs/deployment.md section 3 (pinned certificate).
# Run as ubuntu: bash deploy_relay.sh  (uses sudo -n for the install part)
set -euo pipefail
export PATH=/usr/local/go/bin:$PATH GOTOOLCHAIN=local
WANT_SHA=53e5fc6e301be3283ff2f35f37069334094b5c7f9efe90fa42568620fce9001e
WANT_COMMIT=3bd29409a596f19558b4c795e2f81fd3ae882213
SRC=$HOME/croc-quic
OUT=$HOME/croc-build
echo "== $(date -u +%FT%TZ) clone/build"
if [ ! -d "$SRC/.git" ]; then
  git clone -q https://github.com/btthanhk4/croc-quic.git "$SRC"
fi
git -C "$SRC" fetch -q origin main
git -C "$SRC" checkout -q --detach "$WANT_COMMIT"
git -C "$SRC" log -1 --format='commit %H %s'
mkdir -p "$OUT"
go version
(cd "$SRC" && CGO_ENABLED=0 go build -buildvcs=false -trimpath -o "$OUT/croc-quic" .)
(cd "$SRC" && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -buildvcs=false -trimpath -o "$OUT/croc-quic.exe" .)
sha256sum "$OUT/croc-quic" "$OUT/croc-quic.exe"
GOT=$(sha256sum "$OUT/croc-quic" | cut -d' ' -f1)
if [ "$GOT" = "$WANT_SHA" ]; then echo "linux binary: SAME as measured croc-quic ($WANT_SHA)"; else echo "linux binary: DIFFERENT from measured croc-quic ($WANT_SHA)"; fi
"$OUT/croc-quic" --version

echo "== $(date -u +%FT%TZ) install"
TOKEN=$(curl -s -m 3 -X PUT http://169.254.169.254/latest/api/token -H "X-aws-ec2-metadata-token-ttl-seconds: 60")
PUBIP=$(curl -s -m 3 -H "X-aws-ec2-metadata-token: $TOKEN" http://169.254.169.254/latest/meta-data/public-ipv4)
sudo -n install -m 0755 "$OUT/croc-quic" /usr/bin/croc
sudo -n install -d -m 0700 /etc/croc-quic
if ! sudo -n test -f /etc/croc-quic/relay.pem; then
  sudo -n openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 825 \
    -subj "/CN=croc-quic relay" -addext "subjectAltName=IP:$PUBIP" \
    -keyout /etc/croc-quic/relay.key -out /etc/croc-quic/relay.pem 2>/dev/null
  sudo -n chmod 0600 /etc/croc-quic/relay.key /etc/croc-quic/relay.pem
fi
if ! sudo -n test -f /etc/croc-quic/pass; then
  openssl rand -base64 30 | tr -d '/+=\n' | head -c 24 | sudo -n tee /etc/croc-quic/pass >/dev/null
  printf '\n' | sudo -n tee -a /etc/croc-quic/pass >/dev/null
  sudo -n chmod 0600 /etc/croc-quic/pass
fi
printf 'CROC_PORT=9009\n' | sudo -n tee /etc/croc-quic/relay.env >/dev/null
printf 'net.core.rmem_max=7500000\nnet.core.wmem_max=7500000\n' | sudo -n tee /etc/sysctl.d/90-croc-quic.conf >/dev/null
sudo -n sysctl -q -p /etc/sysctl.d/90-croc-quic.conf
sysctl net.core.rmem_max net.core.wmem_max
sudo -n install -m 0644 "$SRC/croc.service" /etc/systemd/system/croc-quic.service
sudo -n install -d -m 0755 /usr/share/doc/croc-quic
sudo -n install -m 0644 "$SRC/docs/deployment.md" /usr/share/doc/croc-quic/deployment.md
systemctl --version | head -1
sudo -n systemd-analyze verify /etc/systemd/system/croc-quic.service && echo "unit verify: ok"
sudo -n systemctl daemon-reload
sudo -n systemctl enable --now croc-quic 2>&1 | tail -1
sleep 2
systemctl is-active croc-quic
sudo -n journalctl -u croc-quic -n 6 --no-pager -o cat
ss -ulpn | grep ':9009' || true
ss -tlpn | grep -c croc || true
sudo -n openssl x509 -in /etc/croc-quic/relay.pem -noout -fingerprint -sha256 -enddate
echo "== $(date -u +%FT%TZ) done"
