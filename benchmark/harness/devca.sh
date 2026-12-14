#!/bin/bash
# Development CA for the lab relay (never for production).
#
# Writes into OUTDIR:
#   ca.pem / ca.key         a throwaway CA, valid 30 days
#   relay.pem / relay.key   the relay certificate, signed by the CA, with the
#                           relay's two lab addresses as IP SANs
#
# Clients trust the relay with --ca-cert OUTDIR/ca.pem, the normal
# verification path (chain + name check), not the pinning shortcut.
set -euo pipefail
out=${1:?usage: devca.sh OUTDIR [owner]}
owner=${2:-}
mkdir -p "$out"
cd "$out"
openssl ecparam -name prime256v1 -genkey -noout -out ca.key
openssl req -x509 -new -key ca.key -sha256 -days 30 -subj "/CN=croc-quic lab CA" \
  -addext "basicConstraints=critical,CA:TRUE" -addext "keyUsage=critical,keyCertSign,cRLSign" \
  -out ca.pem
openssl ecparam -name prime256v1 -genkey -noout -out relay.key
openssl req -new -key relay.key -subj "/CN=croc-quic lab relay" -out relay.csr
cat > relay.ext <<'EXT'
basicConstraints=critical,CA:FALSE
keyUsage=critical,digitalSignature
extendedKeyUsage=serverAuth
subjectAltName=IP:10.10.1.2,IP:10.10.2.2
EXT
openssl x509 -req -in relay.csr -CA ca.pem -CAkey ca.key -CAcreateserial -days 30 -sha256 \
  -extfile relay.ext -out relay.pem 2>/dev/null
rm -f relay.csr ca.srl
chmod 600 ca.key relay.key
if [ -n "$owner" ]; then chown -R "$owner:$owner" "$out"; fi
openssl x509 -in relay.pem -noout -subject -ext subjectAltName
