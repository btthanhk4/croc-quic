# Helpers for the live network tests on the croc-quic lab host (three network
# namespaces made by benchmark/harness/lab.py: cq-snd 10.10.1.1, cq-rly
# 10.10.1.2 / 10.10.2.2, cq-rcv 10.10.2.1; 5 ms delay on every egress).
# Source it from ac2.sh and ac5.sh.
for ns in cq-snd cq-rly cq-rcv; do
  [ -e "/run/netns/$ns" ] || { echo "no $ns namespace: run 'sudo python3 benchmark/harness/lab.py up' first" >&2; exit 1; }
done
asuser() { local ns=$1; shift; sudo -n ip netns exec "$ns" setpriv --reuid="$(id -u)" --regid="$(id -g)" --init-groups "$@"; }
# netem on one egress. A bottleneck buffer of about 300 ms at the given rate
# (at least 10 packets of 1200 bytes); the lab's own limit of 25000 packets
# would add tens of seconds of queue at a few hundred kbit/s.
shape_rcv() { # rate_kbit loss_pct
  local limit=$(( $1 * 1000 * 3 / 10 / 9600 )); [ "$limit" -lt 10 ] && limit=10
  sudo -n ip netns exec cq-rly tc qdisc replace dev vb-rly root netem limit "$limit" delay 5ms rate "${1}kbit" loss "${2}%"
}
unshape_rcv() { sudo -n ip netns exec cq-rly tc qdisc replace dev vb-rly root netem limit 25000 delay 5ms rate 100Mbit; }
# Cut or restore the streamer's link in both directions.
cut_snd() { sudo -n ip netns exec cq-snd tc qdisc replace dev va-snd root netem limit 25000 delay 5ms loss 100%;
            sudo -n ip netns exec cq-rly tc qdisc replace dev va-rly root netem limit 25000 delay 5ms loss 100%; }
restore_snd() { sudo -n ip netns exec cq-snd tc qdisc replace dev va-snd root netem limit 25000 delay 5ms;
                sudo -n ip netns exec cq-rly tc qdisc replace dev va-rly root netem limit 25000 delay 5ms; }
qdiscs() { for x in "cq-snd va-snd" "cq-rly va-rly" "cq-rly vb-rly" "cq-rcv vb-rcv"; do set -- $x; echo "$1 $2: $(sudo -n ip netns exec $1 tc -s qdisc show dev $2 | tr '\n' ' ')"; done; }
# RELAY_ENV adds variables to the relay, e.g. CROC_CONGESTION_FLOWS=1. UDP GSO
# is off at the relay, because netem drops a whole GSO batch as one packet
# (benchmark/harness/lab.py, set_offload).
start_relay() { # dir port
  openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 2 -subj "/CN=lab" \
    -keyout "$1/key.pem" -out "$1/cert.pem" 2>/dev/null
  openssl rand -hex 16 > "$1/pass"
  asuser cq-rly env QUIC_GO_DISABLE_GSO=true ${RELAY_ENV:-} "$1/lb" relay -listen "0.0.0.0:$2" -pass "$1/pass" -cert "$1/cert.pem" -key "$1/key.pem" > "$1/relay.out" 2>&1 &
  sleep 1
  PIN=$(grep -o "SHA-256 [0-9a-f]*" "$1/relay.out" | cut -d' ' -f2)
}
