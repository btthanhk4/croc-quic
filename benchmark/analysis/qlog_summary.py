#!/usr/bin/env python3
"""Summarise the qlog traces of one croc-quic transfer (phase P8).

Reads every *.sqlog under DIR (quic-go v0.66.0, JSON-SEQ), pairs the client
and server traces of each connection by their group id (the original
destination connection id) and tells the two legs apart by which side sends
the stream data: leg 1 is sender -> relay (the client sends), leg 2 is
relay -> receiver (the server sends).

For the data sender of each connection it computes, in bins of --bin-ms:
  * stream bytes sent (STREAM frame lengths, retransmissions included) and
    packets sent and declared lost;
  * the congestion window and bytes in flight (from recovery:metrics_updated)
    and the smoothed RTT;
  * the flow-control frames each side sent (MAX_DATA, MAX_STREAM_DATA,
    DATA_BLOCKED, STREAM_DATA_BLOCKED).
Each bin of the transfer is then classified as
  * "fc-blocked": the data sender sent DATA_BLOCKED or STREAM_DATA_BLOCKED,
    i.e. it had data but no flow-control credit;
  * "cwnd-limited": otherwise, bytes in flight reached 90% of the
    congestion window at some point of the bin;
  * "other": neither; the sender had less to send than it was allowed to
    (application-limited, or paced).
quic-go also logs its own congestion state ("slow_start",
"congestion_avoidance", "recovery", "application_limited"); the time spent
in each is reported as well.

Usage: qlog_summary.py DIR [--bin-ms 100] [--out FILE.json]
Pure standard library.
"""
import argparse
import collections
import datetime
import glob
import json
import os
import sys

RS = b"\x1e"
DATA_STREAM_MIN = 256 * 1024  # bytes sent on a stream for it to count as a file data stream


def load(path):
    with open(path, "rb") as f:
        chunks = f.read().split(RS)
    records = []
    for chunk in chunks:
        chunk = chunk.strip()
        if chunk:
            try:
                records.append(json.loads(chunk))
            except ValueError:
                pass  # a trace cut short by the process exit
    header = records[0]
    trace = header.get("trace") or {}
    common = trace.get("common_fields") or {}
    ref = (common.get("reference_time") or {}).get("wall_clock_time")
    start = datetime.datetime.fromisoformat(ref.replace("Z", "+00:00")).timestamp() if ref else 0.0
    return {
        "file": os.path.basename(path),
        "vantage": (trace.get("vantage_point") or {}).get("type"),
        "group": common.get("group_id"),
        "start_s": start,
        "events": records[1:],
    }


def frames(event):
    return (event.get("data") or {}).get("frames") or []


def analyse_trace(t):
    """Per-event facts of one trace, times in ms since the trace start."""
    sent, recv, metrics, states, lost, fc_sent = [], [], [], [], [], []
    per_stream = collections.Counter()
    stream_frames = []  # (time, stream id, length) of STREAM frames sent
    for e in t["events"]:
        name, time = e.get("name"), e.get("time", 0.0)
        data = e.get("data") or {}
        if name == "transport:packet_sent":
            sb = 0
            for fr in frames(e):
                if fr.get("frame_type") == "stream":
                    n = fr.get("length", 0)
                    sb += n
                    per_stream[fr.get("stream_id")] += n
                    stream_frames.append((time, fr.get("stream_id"), n))
            sent.append((time, (data.get("raw") or {}).get("length", 0), sb))
            for fr in frames(e):
                if fr.get("frame_type") in ("max_data", "max_stream_data", "data_blocked", "stream_data_blocked"):
                    fc_sent.append((time, fr))
        elif name == "transport:packet_received":
            sb = sum(fr.get("length", 0) for fr in frames(e) if fr.get("frame_type") == "stream")
            recv.append((time, (data.get("raw") or {}).get("length", 0), sb))
        elif name == "recovery:metrics_updated":
            metrics.append((time, data))
        elif name == "recovery:congestion_state_updated":
            states.append((time, data.get("new")))
        elif name == "recovery:packet_lost":
            lost.append((time, data.get("trigger")))
    return {"sent": sent, "recv": recv, "metrics": metrics, "states": states, "lost": lost, "fc_sent": fc_sent,
            "per_stream": per_stream, "stream_frames": stream_frames}


def state_durations(states, t0, t1):
    out = collections.Counter()
    current, since = None, t0
    for time, new in states:
        if time < t0:
            current = new
            continue
        if time > t1:
            break
        if current is not None:
            out[current] += time - since
        current, since = new, time
    if current is not None:
        out[current] += t1 - since
    return {k: round(v, 1) for k, v in out.items()}


def summarise_connection(data_side, peer_side, bin_ms):
    """data_side, peer_side: (trace, facts). Times are aligned on the data
    sender's clock through the traces' wall-clock references."""
    t, f = data_side
    pt, pf = peer_side
    offset = (pt["start_s"] - t["start_s"]) * 1000.0  # peer time + offset = data-sender time
    # File data streams carry megabytes; the control stream a few messages.
    data_streams = {sid for sid, n in f["per_stream"].items() if n >= DATA_STREAM_MIN}
    data_times = [time for time, sid, _ in f["stream_frames"] if sid in data_streams]
    t0, t1 = data_times[0], data_times[-1]
    nbins = int((t1 - t0) // bin_ms) + 1
    bins = [{"t_ms": round(i * bin_ms, 1), "stream_bytes": 0, "packets": 0, "lost": 0, "cwnd": None,
             "bif_max": 0, "bif_over_cwnd_max": 0.0, "srtt_ms": None, "blocked_sent": 0,
             "peer_max_data": 0, "peer_max_stream_data": 0, "state": None} for i in range(nbins)]

    def idx(time):
        i = int((time - t0) // bin_ms)
        return i if 0 <= i < nbins else None
    for time, _, _ in f["sent"]:
        i = idx(time)
        if i is not None:
            bins[i]["packets"] += 1
    for time, sid, n in f["stream_frames"]:
        i = idx(time)
        if i is not None and sid in data_streams:
            bins[i]["stream_bytes"] += n
    for time, _ in f["lost"]:
        i = idx(time)
        if i is not None:
            bins[i]["lost"] += 1
    cwnd = None
    for time, m in f["metrics"]:
        cwnd = m.get("congestion_window", cwnd)
        i = idx(time)
        if i is None:
            continue
        b = bins[i]
        if cwnd:
            b["cwnd"] = cwnd
        bif = m.get("bytes_in_flight")
        if bif is not None:
            b["bif_max"] = max(b["bif_max"], bif)
            if cwnd:
                b["bif_over_cwnd_max"] = max(b["bif_over_cwnd_max"], round(bif / cwnd, 3))
        if m.get("smoothed_rtt") is not None:
            b["srtt_ms"] = m["smoothed_rtt"]
    for time, fr in f["fc_sent"]:
        if fr.get("frame_type") in ("data_blocked", "stream_data_blocked"):
            i = idx(time)
            if i is not None:
                bins[i]["blocked_sent"] += 1
    for time, fr in pf["fc_sent"]:
        i = idx(time + offset)
        if i is not None:
            key = "peer_max_data" if fr.get("frame_type") == "max_data" else (
                "peer_max_stream_data" if fr.get("frame_type") == "max_stream_data" else None)
            if key:
                bins[i][key] += 1
    state, si = None, 0
    states = f["states"]
    for b in bins:
        end = t0 + b["t_ms"] + bin_ms
        while si < len(states) and states[si][0] <= end:
            state = states[si][1]
            si += 1
        b["state"] = state
    # carry the last known cwnd and srtt into bins without an update
    last_cwnd = last_srtt = None
    for b in bins:
        last_cwnd = b["cwnd"] if b["cwnd"] is not None else last_cwnd
        last_srtt = b["srtt_ms"] if b["srtt_ms"] is not None else last_srtt
        b["cwnd"], b["srtt_ms"] = last_cwnd, last_srtt
        if b["blocked_sent"]:
            b["class"] = "fc-blocked"
        elif b["bif_over_cwnd_max"] >= 0.9:
            b["class"] = "cwnd-limited"
        else:
            b["class"] = "other"
        b["mbit_s"] = round(b["stream_bytes"] * 8 / (bin_ms / 1000.0) / 1e6, 2)
    classes = collections.Counter(b["class"] for b in bins)
    stream_bytes = sum(f["per_stream"][sid] for sid in data_streams)
    peak_fc = {"max_data": 0, "max_stream_data": 0}
    for _, fr in pf["fc_sent"]:
        if fr.get("frame_type") == "max_data":
            peak_fc["max_data"] = max(peak_fc["max_data"], fr.get("maximum", 0))
    srtts = [m["smoothed_rtt"] for _, m in f["metrics"] if m.get("smoothed_rtt") is not None]
    cwnds = [m["congestion_window"] for _, m in f["metrics"] if m.get("congestion_window")]
    return {
        "data_sender": t["vantage"], "data_sender_file": t["file"], "peer_file": pt["file"],
        "data_streams": {str(sid): f["per_stream"][sid] for sid in sorted(data_streams)},
        "duration_ms": round(t1 - t0, 1),
        "stream_bytes_sent": stream_bytes,
        "mean_mbit_s": round(stream_bytes * 8 / ((t1 - t0) / 1000.0) / 1e6, 2) if t1 > t0 else None,
        "packets_sent": len(f["sent"]), "packets_lost": len(f["lost"]),
        "lost_triggers": dict(collections.Counter(tr for _, tr in f["lost"])),
        "blocked_frames_sent": sum(b["blocked_sent"] for b in bins),
        "peer_max_data_frames": sum(b["peer_max_data"] for b in bins),
        "peer_max_data_peak": peak_fc["max_data"],
        "cwnd_max": max(cwnds) if cwnds else None, "cwnd_last": cwnds[-1] if cwnds else None,
        "srtt_min_ms": min(srtts) if srtts else None, "srtt_max_ms": max(srtts) if srtts else None,
        "bins": nbins, "bin_ms": bin_ms,
        "bin_classes": dict(classes),
        "bin_class_share": {k: round(v / nbins, 3) for k, v in classes.items()},
        "state_ms": state_durations(states, t0, t1),
        "series": bins,
    }


def main(argv=None):
    ap = argparse.ArgumentParser()
    ap.add_argument("dir")
    ap.add_argument("--bin-ms", type=float, default=100.0)
    ap.add_argument("--out")
    args = ap.parse_args(argv)
    traces = [load(p) for p in sorted(glob.glob(os.path.join(args.dir, "**", "*.sqlog"), recursive=True))]
    by_group = collections.defaultdict(dict)
    for t in traces:
        by_group[t["group"]][t["vantage"]] = (t, analyse_trace(t))
    out = {"dir": args.dir, "connections": []}
    for group, sides in sorted(by_group.items()):
        if "client" not in sides or "server" not in sides:
            out["connections"].append({"group": group, "incomplete": sorted(sides)})
            continue
        sent = {v: sum(sb for _, _, sb in f["sent"]) for v, (_, f) in sides.items()}
        data_v = max(sent, key=sent.get)
        if sent[data_v] < 1 << 20:
            continue  # a connection that carried no file data
        peer_v = "server" if data_v == "client" else "client"
        s = summarise_connection(sides[data_v], sides[peer_v], args.bin_ms)
        s["group"] = group
        s["leg"] = "leg1 sender->relay" if data_v == "client" else "leg2 relay->receiver"
        out["connections"].append(s)
    for c in out["connections"]:
        if "incomplete" in c:
            print(f"{c['group']}: incomplete trace pair {c['incomplete']}")
            continue
        print(f"{c['leg']}: {c['stream_bytes_sent'] / 2**20:.1f} MiB in {c['duration_ms'] / 1000:.2f} s = "
              f"{c['mean_mbit_s']} Mbit/s; lost {c['packets_lost']}/{c['packets_sent']} {c['lost_triggers']}; "
              f"blocked frames {c['blocked_frames_sent']}; cwnd max {c['cwnd_max']} last {c['cwnd_last']}; "
              f"srtt {c['srtt_min_ms']}-{c['srtt_max_ms']} ms; peer MAX_DATA peak {c['peer_max_data_peak']}")
        print(f"   bins {c['bin_class_share']}  states(ms) {c['state_ms']}")
    if args.out:
        with open(args.out, "w") as f:
            json.dump(out, f, indent=1)
    return out


if __name__ == "__main__":
    sys.exit(0 if main() else 1)
