#!/usr/bin/env python3
"""OPT3: how croc shares a bottleneck with other TCP traffic.

    sudo BENCH_USER=ubuntu BENCH_QUIC_BIN=... python3 coexist.py

In the lab of bench.py (RTT 20 ms, 100 Mbit/s on leg 2, no random loss) the
queue of leg 2 is finite, so loss comes from congestion only. Four bulk TCP
flows (the kernel's default congestion control) run from the relay node to the
receiver node; after 3 s croc sends a file through the relay over the same
leg. Reported per run: croc's goodput, the bulk flows' goodput while croc's
data phase lasted, and croc's share of the sum. A per-flow fair share for
croc's 4 flows against the 4 bulk flows is one half.

Systems as in bench.py: baseline (croc v11), quic-first (croc-quic before the
speed changes), quic-prev (after the second round of them) and quic.
"""
import argparse
import datetime
import json
import os
import random
import signal
import socket
import statistics
import subprocess
import sys
import threading
import time

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
BULK_ADDR = ("10.10.2.2", 5301)
BULK_FLOWS = 4
RTT_MS, RATE_MBIT = 20, 100
WARMUP_S = 3.0


def raw_now():
    return time.clock_gettime_ns(time.CLOCK_MONOTONIC_RAW)


def bulk_send():
    """Relay node: feed every connection as fast as TCP takes it."""
    block = b"\0" * 65536
    server = socket.create_server(BULK_ADDR)

    def feed(conn):
        try:
            while True:
                conn.sendall(block)
        except OSError:
            pass
    while True:
        conn, _ = server.accept()
        threading.Thread(target=feed, args=(conn,), daemon=True).start()


def bulk_recv(path):
    """Receiver node: log [raw clock ns, bytes so far] every 100 ms."""
    total = [0] * BULK_FLOWS

    def drain(i):
        with socket.create_connection(BULK_ADDR) as conn:
            while data := conn.recv(1 << 18):
                total[i] += len(data)
    for i in range(BULK_FLOWS):
        threading.Thread(target=drain, args=(i,), daemon=True).start()
    with open(path, "w") as f:
        while True:
            f.write(json.dumps([raw_now(), sum(total)]) + "\n")
            f.flush()
            time.sleep(0.1)


def goodput(samples, t0, t1):
    inside = [s for s in samples if t0 <= s[0] <= t1]
    if len(inside) < 5:
        return None
    (a, x), (b, y) = inside[0], inside[-1]
    return (y - x) * 8e3 / (b - a)


def main():
    import bench
    import lab
    parser = argparse.ArgumentParser()
    parser.add_argument("--runs", type=int, default=8)
    parser.add_argument("--queues", default="125,375", help="leg-2 queue limits in packets (85 packets = 1 BDP)")
    parser.add_argument("--systems", default="baseline,quic-first,quic-prev,quic")
    parser.add_argument("--workload", default="50MiB")
    args = parser.parse_args()
    seed = 20261220
    point = {"workload": args.workload, "rtt_ms": RTT_MS, "loss_pct": 0, "rate_mbit": RATE_MBIT,
             "parallel": 4, "chunk_size": 32768, "offload": False, "gso": False}
    cfg = {"id": "OPT3", "seed": seed, "defaults": point}
    bench.expected_seconds = lambda *_: 60.0  # a starved run may take long
    plan = [{"system": s, "queue": int(q), "rep": i, "warmup": False}
            for s in args.systems.split(",") for q in args.queues.split(",") for i in range(args.runs)]
    random.Random(seed).shuffle(plan)
    stamp = datetime.datetime.now().strftime("%Y%m%d-%H%M%S")
    out_dir = os.path.join(bench.RAW, "OPT3", stamp)
    os.makedirs(out_dir)
    bench.ensure_dataset(args.workload, seed)
    lab.up(offload=False)
    lab.shape(RTT_MS, 0, RATE_MBIT)
    meta = {"args": vars(args), "bulk_flows": BULK_FLOWS, "rtt_ms": RTT_MS, "rate_mbit": RATE_MBIT,
            "seed": seed, "binaries": bench.binary_info(), "environment": lab.environment(),
            "tcp_cc": open("/proc/sys/net/ipv4/tcp_congestion_control").read().strip()}
    with open(os.path.join(out_dir, "batch.json"), "w") as f:
        json.dump(meta, f, indent=1)
    relays = bench.Relays(out_dir)
    rng = random.Random(f"{seed}:codes")
    ns, ifname = lab.EGRESS["rly->rcv"]
    sender = subprocess.Popen(lab.nsexec("cq-rly", [sys.executable, __file__, "bulk-send"]))
    try:
        with open(os.path.join(out_dir, "runs.jsonl"), "w") as out:
            for order, run in enumerate(plan):
                qdisc = lab.netem_args(RTT_MS / 4.0, 0.0, RATE_MBIT)
                qdisc[qdisc.index("limit") + 1] = str(run["queue"])
                lab.run(lab.nsexec(ns, ["tc", "qdisc", "replace", "dev", ifname, "root"] + qdisc))
                log = os.path.join("/dev/shm", "cq-bulk.jsonl")
                receiver = subprocess.Popen(lab.nsexec("cq-rcv", [sys.executable, __file__, "bulk-recv", log]))
                try:
                    time.sleep(WARMUP_S)
                    res = bench.run_one(cfg, dict(run, point=dict(point), order=order), relays, out_dir, rng)
                finally:
                    receiver.send_signal(signal.SIGKILL)
                    receiver.wait()
                samples = []
                for line in open(log):
                    try:
                        samples.append(json.loads(line))
                    except json.JSONDecodeError:
                        pass  # cut short by the kill
                marks = res["marks_receiver"]
                t0 = (marks.get("first-data-frame-received") or [None])[0]
                t1 = (marks.get("last-byte-written") or [None])[-1]
                croc = res["metrics"].get("goodput_data_mbit")
                bulk = goodput(samples, t0, t1) if t0 and t1 else None
                alone = goodput(samples, samples[0][0] + 1_000_000_000, samples[0][0] + int(WARMUP_S * 1e9))
                row = {"order": order, "system": run["system"], "queue": run["queue"], "rep": run["rep"],
                       "success": res["success"], "error": res.get("error"), "croc_mbit": croc,
                       "bulk_mbit": round(bulk, 2) if bulk else None, "bulk_alone_mbit": round(alone, 2) if alone else None,
                       "croc_share": round(croc / (croc + bulk), 4) if croc and bulk else None,
                       "netem_leg2": res["netem_leg2"], "clocks": res["clock"].get("marks")}
                out.write(json.dumps(row) + "\n")
                out.flush()
                print(f"[{order + 1}/{len(plan)}] {row}", flush=True)
                time.sleep(1.0)
    finally:
        sender.kill()
        relays.stop()
        lab.down()
    summarise(out_dir)


def summarise(out_dir):
    rows = [json.loads(line) for line in open(os.path.join(out_dir, "runs.jsonl"))]
    lines = ["| Hàng đợi (gói) | Hệ thống | lượt | croc (Mbit/s) | 4 luồng TCP khác (Mbit/s) | phần của croc (trung vị) | nhỏ nhất–lớn nhất |",
             "|---|---|---|---|---|---|---|"]
    for queue in sorted({r["queue"] for r in rows}):
        for system in sorted({r["system"] for r in rows}, key=["baseline", "quic-reno", "quic-first", "quic-prev", "quic"].index):
            cell = [r for r in rows if r["queue"] == queue and r["system"] == system and r["success"] and r["croc_share"]]
            if not cell:
                continue
            share = [r["croc_share"] for r in cell]
            lines.append(f"| {queue} | {system} | {len(cell)} | {statistics.median(r['croc_mbit'] for r in cell):.1f} | "
                         f"{statistics.median(r['bulk_mbit'] for r in cell):.1f} | {100 * statistics.median(share):.0f}% | "
                         f"{100 * min(share):.0f}–{100 * max(share):.0f}% |")
    text = "\n".join(lines) + "\n"
    with open(os.path.join(out_dir, "summary.md"), "w", encoding="utf-8") as f:
        f.write(text)
    print(text)


if __name__ == "__main__":
    if sys.argv[1:2] == ["bulk-send"]:
        bulk_send()
    elif sys.argv[1:2] == ["bulk-recv"]:
        bulk_recv(sys.argv[2])
    elif sys.argv[1:2] == ["summary"]:
        summarise(sys.argv[2])
    else:
        main()
