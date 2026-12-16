#!/usr/bin/env python3
"""Summarise an LS-AC0 run directory into a Markdown table.

For each run, the relay's CPU and memory come from the sampler lines inside the
measured window of livebench (started_utc + measured_s). CPU is in percent of
one CPU. Rows are medians over the repetitions, with min-max in brackets.
"""
import glob
import json
import os
import statistics
import sys
from collections import defaultdict
from datetime import datetime

run = sys.argv[1]
rows = defaultdict(list)
for path in sorted(glob.glob(os.path.join(run, "n*-gso*-r*.json"))):
    tag = os.path.basename(path)[:-5]
    with open(path) as f:
        r = json.load(f)
    start = datetime.strptime(r["started_utc"], "%Y-%m-%dT%H:%M:%SZ").timestamp()
    end = start + r["measured_s"]
    samples = [json.loads(line) for line in open(os.path.join(run, tag + "-relay.jsonl"))]
    inside = [s for s in samples if start <= s["t"] <= end]
    if len(inside) < 2:
        continue
    cpu = (inside[-1]["cpu_s"] - inside[0]["cpu_s"]) / (inside[-1]["t"] - inside[0]["t"]) * 100
    n, gso = tag.split("-")[0][1:], tag.split("-")[1][3:]
    rows[(int(n), gso)].append({
        "cpu": cpu, "rss": max(s["rss_kb"] for s in inside) / 1024,
        "pps": r["viewer_rx_packets_per_s"], "mbps": r["viewer_rx_mbit_per_s"],
        "ratio_min": r["received_ratio"]["min"], "ratio_p50": r["received_ratio"]["p50"],
        "lat50": r["latency_ms"]["p50"], "lat95": r["latency_ms"]["p95"],
        "first95": r["first_frame_ms"]["p95"], "skipped": r["frames_skipped"],
    })


def cell(values, fmt):
    med = statistics.median(values)
    if len(values) == 1:
        return fmt.format(med)
    return (fmt + " [" + fmt + "–" + fmt + "]").format(med, min(values), max(values))


print("| Viewer | GSO | Lượt | CPU relay (% 1 CPU) | RSS relay (MiB) | Gói/s tới viewer | Mbit/s tới viewer | Tỉ lệ khung nhận (min viewer) | Trễ p50 / p95 (ms) | Khung đầu p95 (ms) |")
print("|---|---|---|---|---|---|---|---|---|---|")
for (n, gso), rs in sorted(rows.items()):
    get = lambda k: [x[k] for x in rs]
    print(f"| {n} | {gso} | {len(rs)} | {cell(get('cpu'), '{:.0f}')} | {cell(get('rss'), '{:.0f}')} | "
          f"{cell(get('pps'), '{:.0f}')} | {cell(get('mbps'), '{:.0f}')} | {cell(get('ratio_min'), '{:.3f}')} | "
          f"{cell(get('lat50'), '{:.1f}')} / {cell(get('lat95'), '{:.1f}')} | {cell(get('first95'), '{:.0f}')} |")
