#!/usr/bin/env python3
"""RFC checks on the packet captures of the acceptance run (AC-2), without
decryption: what the unprotected parts of QUIC packets show.

    python3 benchmark/acceptance/quic_pcap_check.py [PCAP ...]

Default input: benchmark/results/acceptance/AC-2/*.pcap. Output:
benchmark/results/acceptance/RFC-pcap/result.json and a summary on stdout.

For every UDP datagram to or from the relay port (9009) it reads the first
QUIC packet's header (RFC 9000 §17): long or short header, version, and for
version 1 the long-header type. From that it checks:
  * only QUIC version 1 on the wire, no Version Negotiation (RFC 9000 §15);
  * no 0-RTT packets (0-RTT is off; RFC 9001 §4.6);
  * every client datagram that starts with an Initial packet is at least
    1200 bytes (RFC 9000 §14.1);
  * anti-amplification (RFC 9000 §8.1): until the first Handshake packet
    from the client (which validates its address), the relay sends at most
    three times the bytes it has received from that address;
  * no TCP at all.
Datagram sizes come from the UDP header, so the 96-byte snap length of the
captures does not matter. Only the first packet of a coalesced datagram is
classified (later ones are beyond the snap length).
"""
import glob
import json
import os
import struct
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
RESULTS = os.path.join(os.path.dirname(HERE), "results", "acceptance")
RELAY_PORT = 9009
LONG_TYPES = {0: "initial", 1: "0rtt", 2: "handshake", 3: "retry"}


def packets(path):
    """Yield (captured bytes, original length) of a classic libpcap file."""
    with open(path, "rb") as f:
        head = f.read(24)
        magic = struct.unpack("<I", head[:4])[0]
        endian = {0xA1B2C3D4: "<", 0xA1B23C4D: "<", 0xD4C3B2A1: ">", 0x4D3CB2A1: ">"}.get(magic)
        if endian is None:
            raise ValueError(f"{path}: not a libpcap file")
        linktype = struct.unpack(endian + "I", head[20:24])[0]
        if linktype != 1:
            raise ValueError(f"{path}: link type {linktype}, expected Ethernet")
        while True:
            rec = f.read(16)
            if len(rec) < 16:
                return
            _, _, incl, orig = struct.unpack(endian + "IIII", rec)
            yield f.read(incl), orig


def parse(frame):
    """(proto, src, dst, udp_len, payload) for IPv4 frames, else None."""
    if len(frame) < 14 or struct.unpack("!H", frame[12:14])[0] != 0x0800:
        return None
    ip = frame[14:]
    ihl = (ip[0] & 0x0F) * 4
    proto = ip[9]
    src, dst = ".".join(map(str, ip[12:16])), ".".join(map(str, ip[16:20]))
    if proto == 6:
        sport, dport = struct.unpack("!HH", ip[ihl:ihl + 4])
        return "tcp", (src, sport), (dst, dport), None, b""
    if proto != 17:
        return "ip%d" % proto, (src, 0), (dst, 0), None, b""
    sport, dport, length = struct.unpack("!HHH", ip[ihl:ihl + 6])
    return "udp", (src, sport), (dst, dport), length - 8, ip[ihl + 8:]


def varint(buf, i):
    """RFC 9000 §16 variable-length integer at buf[i:]: (value, next index)."""
    if i >= len(buf):
        raise IndexError
    n = 1 << (buf[i] >> 6)
    if i + n > len(buf):
        raise IndexError
    value = buf[i] & 0x3F
    for b in buf[i + 1:i + n]:
        value = (value << 8) | b
    return value, i + n


def initial_length(payload):
    """Bytes taken by the Initial packet that starts the datagram (header up
    to the Length field plus Length), or None if the snap length cut it."""
    try:
        i = 5
        i += 1 + payload[i]  # DCID
        i += 1 + payload[i]  # SCID
        token_len, i = varint(payload, i)
        i += token_len
        length, i = varint(payload, i)
        return i + length
    except IndexError:
        return None


def classify(payload, udp_len):
    """(kind, version, coalesced): coalesced is True when an Initial packet
    does not fill its datagram, i.e. another packet follows it."""
    if not payload:
        return "empty", None, False
    b0 = payload[0]
    if not b0 & 0x80:
        return ("1rtt" if b0 & 0x40 else "not-quic"), None, False
    if len(payload) < 5:
        return "truncated", None, False
    version = struct.unpack("!I", payload[1:5])[0]
    if version == 0:
        return "version-negotiation", 0, False
    if version != 1:
        return "other-version", version, False
    kind = LONG_TYPES[(b0 & 0x30) >> 4]
    coalesced = False
    if kind == "initial":
        first = initial_length(payload)
        coalesced = first is not None and udp_len > first
    return kind, version, coalesced


def check(path):
    out = {"file": os.path.relpath(path, RESULTS), "datagrams": 0, "tcp_packets": 0, "other_ip": 0,
           "types": {}, "versions": [], "client_initial_sizes": [], "flows": {}}
    versions = set()
    flows = {}
    for frame, _ in packets(path):
        p = parse(frame)
        if p is None:
            continue
        proto, src, dst, udp_len, payload = p
        if proto == "tcp":
            out["tcp_packets"] += 1
            continue
        if proto != "udp":
            out["other_ip"] += 1
            continue
        if RELAY_PORT not in (src[1], dst[1]):
            continue
        to_relay = dst[1] == RELAY_PORT
        client = src if to_relay else dst
        kind, version, coalesced = classify(payload, udp_len)
        out["datagrams"] += 1
        key = ("to_relay " if to_relay else "from_relay ") + kind + (" +coalesced" if coalesced else "")
        out["types"][key] = out["types"].get(key, 0) + 1
        if version is not None:
            versions.add(version)
        flow = flows.setdefault("%s:%d" % client, {"rx": 0, "tx": 0, "validated": False,
                                                    "max_ratio_before_validation": 0.0,
                                                    "bytes_before_validation": None})
        if to_relay:
            if kind == "initial":
                out["client_initial_sizes"].append(udp_len)
            if not flow["validated"]:
                flow["rx"] += udp_len
            # The relay may treat the address as validated once a Handshake
            # packet from it arrives (RFC 9000 §8.1). A client Handshake
            # packet either starts a datagram or follows an Initial in it.
            if kind in ("handshake", "1rtt") or (kind == "initial" and coalesced):
                if not flow["validated"]:
                    flow["bytes_before_validation"] = {"received": flow["rx"], "sent": flow["tx"]}
                flow["validated"] = True
        elif not flow["validated"]:
            flow["tx"] += udp_len
            if flow["rx"]:
                flow["max_ratio_before_validation"] = max(flow["max_ratio_before_validation"],
                                                          flow["tx"] / flow["rx"])
    out["versions"] = sorted(versions)
    out["flows"] = flows
    sizes = out.pop("client_initial_sizes")
    out["client_initial_datagrams"] = len(sizes)
    out["client_initial_min_bytes"] = min(sizes) if sizes else None
    out["checks"] = {
        "no_tcp": out["tcp_packets"] == 0,
        "only_quic_v1": out["versions"] == [1] and not any("version-negotiation" in k or "other-version" in k
                                                            for k in out["types"]),
        "no_0rtt": not any(k.endswith(" 0rtt") for k in out["types"]),
        "client_initial_at_least_1200": bool(sizes) and min(sizes) >= 1200,
        "amplification_at_most_3x": all(f["max_ratio_before_validation"] <= 3.0 for f in flows.values()),
        "all_flows_validated": all(f["validated"] for f in flows.values()),
    }
    out["pass"] = all(out["checks"].values())
    return out


def main():
    paths = sys.argv[1:] or sorted(glob.glob(os.path.join(RESULTS, "AC-2", "*.pcap")))
    results = [check(p) for p in paths]
    os.makedirs(os.path.join(RESULTS, "RFC-pcap"), exist_ok=True)
    summary = {"pass": all(r["pass"] for r in results), "captures": results}
    with open(os.path.join(RESULTS, "RFC-pcap", "result.json"), "w") as f:
        json.dump(summary, f, indent=2, sort_keys=True)
        f.write("\n")
    for r in results:
        print(f"{r['file']}: pass={r['pass']} datagrams={r['datagrams']} versions={r['versions']} "
              f"client Initial min={r['client_initial_min_bytes']} B (n={r['client_initial_datagrams']}) "
              f"flows={ {k: round(v['max_ratio_before_validation'], 3) for k, v in r['flows'].items()} }")
        print("   ", r["types"])
        failed = [k for k, v in r["checks"].items() if not v]
        if failed:
            print("    FAILED:", failed)
    print("all pass:", summary["pass"])


if __name__ == "__main__":
    main()
