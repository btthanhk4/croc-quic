#!/usr/bin/env python3
"""Statistics for the Croc-QUIC benchmark (spec Phần B, "Thống kê").

Reads benchmark/results/raw/<EXP>/<batch>/runs.jsonl and writes
benchmark/results/processed/<EXP>/summary.json and summary.md.

Rules (all from the spec):
  * warm-up runs, and E7's CPU-profiled runs, never enter a statistic;
  * a failed run stays in the raw data and is counted per cell, but its
    timings are not averaged (they describe nothing that finished);
  * a run disturbed by the host is listed but neither counted nor averaged,
    whether it succeeded or not: its clock was paused, stepped or slewed
    ("clock"), the writeback hold was gone when it ended ("writeback"), the
    host deleted its timing marks so that nothing was measured ("timing":
    systemd-logind's RemoveIPC, bench.disturbed), or it overlapped a time
    when the laptop ran on battery or was in Modern Standby (Windows power
    events in benchmark/results/host/*.json). bench.py repeats the first
    three kinds at the end of the batch;
  * per cell: n, median, mean, sd, min, max and a 95% bootstrap confidence
    interval of the median (10,000 resamples, percentile method); P95 only
    when a cell has at least 30 runs;
  * A vs B: the difference of medians (B - A) with a 95% bootstrap CI
    (each group resampled independently, 10,000 times). "khác biệt" when the
    CI excludes 0 and |difference| >= 5% of A's median, otherwise
    "không phân biệt được". Mann-Whitney U (normal approximation, tie and
    continuity corrections) is reported for reference only.

Pure standard library, so it runs wherever the harness runs. Bootstrap
seeds derive from a fixed base and the cell's name (CRC-32), so the output
is identical on every run.

Usage: analyze.py [EXP ...] [--batch latest|all|<stamp>]
"""
import argparse
import datetime
import glob
import json
import math
import os
import random
import statistics
import sys
import zlib

HERE = os.path.dirname(os.path.abspath(__file__))
BENCH = os.path.dirname(HERE)
RAW = os.path.join(BENCH, "results", "raw")
OUT = os.path.join(BENCH, "results", "processed")
CONFIGS = os.path.join(BENCH, "configs")
HOST = os.path.join(BENCH, "results", "host")
# Margin around a host power event within which a run counts as disturbed.
POWER_MARGIN_S = 5.0

RESAMPLES = 10_000
SEED_BASE = 20261214
MIN_RELATIVE = 5.0  # percent
GIB = 1 << 30

# metric -> (unit, better, bootstrap?)  better: "lower" or "higher"
METRICS = {
    "t_total_ms": ("ms", "lower", True),
    "t_setup_ms": ("ms", "lower", True),
    "t_paired_ms": ("ms", "lower", True),
    "t_transport_ms": ("ms", "lower", True),
    "t_transport_handshake_ms": ("ms", "lower", True),
    "t_pake_ms": ("ms", "lower", True),
    "t_first_byte_ms": ("ms", "lower", True),
    "t_data_ms": ("ms", "lower", True),
    "t_sender_exit_ms": ("ms", "lower", True),
    "t_receiver_exit_ms": ("ms", "lower", True),
    "t_command_ms": ("ms", "lower", True),
    "t_command_exit_ms": ("ms", "lower", True),
    "sender_wall_s": ("s", "lower", True),
    "chunk_wait_p50_ms": ("ms", "lower", True),
    "chunk_wait_p95_ms": ("ms", "lower", True),
    "chunk_wait_max_ms": ("ms", "lower", False),
    "wire_overhead_pct": ("%", "lower", True),
    "netem_drop_pct": ("%", "lower", False),
    "goodput_data_mbit": ("Mbit/s", "higher", True),
    "goodput_total_mbit": ("Mbit/s", "higher", True),
    "cpu_s_per_gib_total": ("CPU-s/GiB", "lower", True),
    "cpu_s_per_gib_sender": ("CPU-s/GiB", "lower", True),
    "cpu_s_per_gib_receiver": ("CPU-s/GiB", "lower", True),
    "cpu_s_per_gib_relay": ("CPU-s/GiB", "lower", True),
    "peak_rss_mib_sender": ("MiB", "lower", True),
    "peak_rss_mib_receiver": ("MiB", "lower", True),
    "peak_rss_mib_relay": ("MiB", "lower", False),
    # The whole host's CPU during the run (bench.py host_cpu): where the nodes
    # share the CPUs, busy near 100% means the run was bound by CPU; iowait is
    # idle time with disk I/O outstanding; steal is time the hypervisor held a
    # vCPU back.
    "host_busy_pct": ("%", "lower", False),
    "host_iowait_pct": ("%", "lower", False),
    "host_steal_pct": ("%", "lower", False),
}
# A cell whose median host_busy_pct reaches this is reported as CPU-bound.
# Meaningful only where the nodes share every CPU: with two CPUs pinned to
# each node, one node can saturate its own CPUs at a low whole-host figure.
CPU_BOUND_PCT = 90.0
# Metrics compared between systems/points (the rest are only summarised).
COMPARED = ["t_total_ms", "t_setup_ms", "t_transport_ms", "t_pake_ms", "t_first_byte_ms", "t_data_ms",
            "t_sender_exit_ms", "t_receiver_exit_ms", "t_command_ms", "t_command_exit_ms",
            "goodput_data_mbit", "goodput_total_mbit", "cpu_s_per_gib_total", "cpu_s_per_gib_relay",
            "peak_rss_mib_receiver", "chunk_wait_p95_ms", "wire_overhead_pct"]

# Which comparisons each experiment reports. "systems": (A, B) pairs at the
# same operating point. "points": within one system, every point against a
# reference point (by label). "point_pairs": within each system, (A, B)
# point labels (E5: H4 compares 1 and 4 streams at 1% loss).
COMPARISONS = {
    "E5": {"systems": [("baseline", "quic"), ("baseline", "quic-conns"), ("quic-conns", "quic")],
           "point_pairs": [("N1-loss1", "N4-loss1"), ("N1-loss0", "N4-loss0")]},
    "E6": {"systems": [], "points": {"reference": "chunk32KiB"}},
    "E7": {"systems": [("baseline", "quic")], "points": {"reference": "gso-off"}},
    # Speed changes of 17/12: quic-reno is croc-quic before them.
    "OPT1": {"systems": [("quic-reno", "quic"), ("baseline", "quic"), ("baseline", "quic-reno")]},
    "OPT2": {"systems": [("quic-reno", "quic"), ("baseline", "quic"), ("baseline", "quic-reno")]},
    # Third round: quic-first is croc-quic as in E1 to E8, quic-prev the state after the second round.
    "OPT4": {"systems": [("quic-first", "quic"), ("quic-prev", "quic"), ("baseline", "quic"), ("baseline", "quic-first")]},
    "OPT5": {"systems": [("quic-prev", "quic"), ("quic-first", "quic"), ("baseline", "quic"), ("quic-first", "quic-prev"),
                         ("baseline", "quic-prev"), ("baseline", "quic-first")]},
    "OPT6": {"systems": [("quic-first", "quic"), ("baseline", "quic"), ("baseline", "quic-first")]},
    "OPT7": {"systems": [("quic-first", "quic"), ("baseline", "quic"), ("baseline", "quic-first")]},
    "OPT8": {"systems": [("quic-first", "quic"), ("baseline", "quic"), ("baseline", "quic-first")]},
    "OPT9": {"systems": [("quic-first", "quic"), ("baseline", "quic"), ("baseline", "quic-first")]},
}
DEFAULT_COMPARISONS = {"systems": [("baseline", "quic")]}


# --------------------------------------------------------------------------
# Statistics


def percentile(sorted_values, q):
    """Linear interpolation between closest ranks (numpy's default)."""
    if not sorted_values:
        return None
    if len(sorted_values) == 1:
        return sorted_values[0]
    pos = (len(sorted_values) - 1) * q
    lo = math.floor(pos)
    hi = math.ceil(pos)
    if lo == hi:
        return sorted_values[lo]
    return sorted_values[lo] + (sorted_values[hi] - sorted_values[lo]) * (pos - lo)


def seeded(name):
    return random.Random(SEED_BASE + zlib.crc32(name.encode("utf-8")))


def bootstrap_median_ci(values, name, resamples=RESAMPLES):
    if len(values) < 2:
        return None
    rng = seeded(name)
    n = len(values)
    meds = sorted(statistics.median(rng.choices(values, k=n)) for _ in range(resamples))
    return [percentile(meds, 0.025), percentile(meds, 0.975)]


def bootstrap_diff_ci(a, b, name, resamples=RESAMPLES):
    """CI of median(b) - median(a), each group resampled independently."""
    if len(a) < 2 or len(b) < 2:
        return None
    rng = seeded(name)
    diffs = sorted(statistics.median(rng.choices(b, k=len(b))) - statistics.median(rng.choices(a, k=len(a)))
                   for _ in range(resamples))
    return [percentile(diffs, 0.025), percentile(diffs, 0.975)]


def mann_whitney(a, b):
    """Two-sided Mann-Whitney U, normal approximation with tie and
    continuity corrections. Returns (U of b, z, p)."""
    n1, n2 = len(a), len(b)
    if n1 == 0 or n2 == 0:
        return None
    combined = sorted([(v, 0) for v in a] + [(v, 1) for v in b])
    ranks = [0.0] * len(combined)
    tie_term = 0.0
    i = 0
    while i < len(combined):
        j = i
        while j + 1 < len(combined) and combined[j + 1][0] == combined[i][0]:
            j += 1
        avg = (i + j) / 2.0 + 1.0
        for k in range(i, j + 1):
            ranks[k] = avg
        t = j - i + 1
        tie_term += t ** 3 - t
        i = j + 1
    r2 = sum(r for r, (_, g) in zip(ranks, combined) if g == 1)
    u2 = r2 - n2 * (n2 + 1) / 2.0
    mu = n1 * n2 / 2.0
    n = n1 + n2
    var = n1 * n2 / 12.0 * ((n + 1) - tie_term / (n * (n - 1))) if n > 1 else 0.0
    if var <= 0:
        return {"U": u2, "z": 0.0, "p": 1.0}
    z = (abs(u2 - mu) - 0.5) / math.sqrt(var)
    z = max(z, 0.0)
    p = math.erfc(z / math.sqrt(2.0))
    return {"U": u2, "z": round(z if u2 >= mu else -z, 4), "p": p}


def describe(values, name, boot=True):
    if not values:
        return {"n": 0}
    s = sorted(values)
    sd = statistics.stdev(s) if len(s) > 1 else None
    mean = statistics.fmean(s)
    out = {
        "n": len(s),
        "median": statistics.median(s),
        "mean": mean,
        "sd": sd,
        "cv": sd / mean if sd is not None and mean else None,
        "min": s[0],
        "max": s[-1],
    }
    if boot:
        out["median_ci95"] = bootstrap_median_ci(s, name)
    if len(s) >= 30:
        out["p95"] = percentile(s, 0.95)
    return out


# --------------------------------------------------------------------------
# Data


def load_config(exp):
    path = os.path.join(CONFIGS, f"{exp}.json")
    with open(path, encoding="utf-8") as f:
        return json.load(f)


def batches(exp):
    return sorted(d for d in glob.glob(os.path.join(RAW, exp, "*")) if os.path.exists(os.path.join(d, "runs.jsonl")))


def load_runs(batch_dirs):
    runs = []
    for d in batch_dirs:
        with open(os.path.join(d, "runs.jsonl"), encoding="utf-8") as f:
            for n, line in enumerate(f, start=1):
                line = line.strip()
                if not line:
                    continue
                try:
                    r = json.loads(line)
                except json.JSONDecodeError:
                    # A line cut short by an interruption; bench.py --resume
                    # runs that plan entry again.
                    print(f"{os.path.basename(d)}: line {n} is not JSON, skipped", file=sys.stderr)
                    continue
                r["_batch"] = os.path.basename(d)
                runs.append(r)
    return runs


def parse_utc(text):
    return datetime.datetime.fromisoformat(text.replace("Z", "+00:00")).timestamp()


def power_windows():
    """Intervals (start, end, why) in UTC seconds when the lab's host was not
    in its measuring state: on battery (Kernel-Power 105 with AcOnline false
    until the next with AcOnline true) or in Modern Standby (506 entering,
    507 exiting). Read from benchmark/results/host/power-events-*.json,
    written by benchmark/harness/host-power-events.ps1."""
    events = {}
    for path in sorted(glob.glob(os.path.join(HOST, "power-events-*.json"))):
        with open(path, encoding="utf-8") as f:
            for e in json.load(f)["events"]:
                events[(e["utc"], e["id"], e.get("ac_online"))] = e
    windows, battery_since, standby_since = [], None, None
    for e in sorted(events.values(), key=lambda e: e["utc"]):
        t = parse_utc(e["utc"])
        if e["id"] == 105 and e.get("ac_online") is False and battery_since is None:
            battery_since = t
        elif e["id"] == 105 and e.get("ac_online") is True and battery_since is not None:
            windows.append((battery_since, t, "battery"))
            battery_since = None
        elif e["id"] == 506 and standby_since is None:
            standby_since = t
        elif e["id"] == 507 and standby_since is not None:
            windows.append((standby_since, t, "standby"))
            standby_since = None
    for since, why in ((battery_since, "battery"), (standby_since, "standby")):
        if since is not None:  # still on battery or in standby when exported
            windows.append((since, float("inf"), why))
    return windows


def power_overlap(run, windows):
    """The power windows that overlap the run (with POWER_MARGIN_S around
    each), as "why@start" strings."""
    if not windows or not run.get("started") or run.get("wall_s") is None:
        return []
    start = parse_utc(run["started"])
    end = start + float(run["wall_s"])
    return [f"{why}@{datetime.datetime.fromtimestamp(a, datetime.timezone.utc).strftime('%H:%M:%SZ')}"
            for a, b, why in windows if start < b + POWER_MARGIN_S and end > a - POWER_MARGIN_S]


def derived(run):
    """Per-run metric values, including CPU per GiB and peak RSS in MiB."""
    m = dict(run.get("metrics") or {})
    gib = run.get("bytes", 0) / GIB
    cpu = run.get("cpu_s") or {}
    if gib > 0:
        parts = [cpu.get(k) for k in ("sender", "receiver", "relay")]
        for k in ("sender", "receiver", "relay"):
            if cpu.get(k) is not None:
                m[f"cpu_s_per_gib_{k}"] = cpu[k] / gib
        if all(v is not None for v in parts):
            m["cpu_s_per_gib_total"] = sum(parts) / gib
    for k, v in (run.get("peak_rss_kib") or {}).items():
        if v is not None:
            m[f"peak_rss_mib_{k}"] = v / 1024.0
    if run.get("sender_wall_s") is not None:
        m["sender_wall_s"] = run["sender_wall_s"]
    cw = run.get("chunk_wait") or {}
    for k in ("p50", "p95", "max"):
        if cw.get(f"{k}_ms") is not None:
            m[f"chunk_wait_{k}_ms"] = cw[f"{k}_ms"]
    net = run.get("net_relay") or {}
    if net and run.get("bytes"):
        # Everything on both legs, both directions, against the payload that
        # crosses two legs: headers, ACKs, croc framing, retransmissions.
        wire = sum(v.get("rx_bytes", 0) + v.get("tx_bytes", 0) for v in net.values())
        m["wire_overhead_pct"] = (wire / (2.0 * run["bytes"]) - 1.0) * 100.0
    nl = run.get("netem_leg2") or {}
    if nl.get("packets") is not None and (nl["packets"] + nl.get("dropped", 0)) > 0:
        m["netem_drop_pct"] = 100.0 * nl.get("dropped", 0) / (nl["packets"] + nl.get("dropped", 0))
    hc = run.get("host_cpu") or {}
    if hc.get("busy_pct") is not None:
        m["host_busy_pct"] = hc["busy_pct"]
        m["host_iowait_pct"] = hc.get("iowait_pct")
        m["host_steal_pct"] = hc.get("steal_pct")
    return m


def point_label(point, defaults):
    if point.get("label"):
        return point["label"]
    skip = {"label", "runs", "warmups", "profile_runs"}
    diff = [f"{k}={point[k]}" for k in sorted(point) if k not in skip and defaults.get(k) != point[k]]
    if not diff:
        return "default"
    if len(diff) == 1 and diff[0].startswith("workload="):
        return diff[0].split("=", 1)[1]
    return ",".join(diff)


def failure_reason(run):
    if run.get("timed_out"):
        return "timeout"
    if run.get("sender_rc") not in (0, None) or run.get("receiver_rc") not in (0, None):
        return f"exit sender={run.get('sender_rc')} receiver={run.get('receiver_rc')}"
    if not run.get("files_ok"):
        return f"check: {run.get('check')}"
    return "unknown"


# --------------------------------------------------------------------------
# Analysis


def analyse(exp, batch_mode="latest"):
    cfg = load_config(exp)
    dirs = batches(exp)
    if not dirs:
        return None
    if batch_mode == "latest":
        dirs = dirs[-1:]
    elif batch_mode != "all":
        dirs = [d for d in dirs if os.path.basename(d) == batch_mode]
        if not dirs:
            raise SystemExit(f"{exp}: no batch {batch_mode}")
    runs = load_runs(dirs)
    defaults = cfg.get("defaults", {})
    windows = power_windows()

    cells = {}
    for r in runs:
        label = point_label(r["point"], defaults)
        key = (label, r["system"])
        cell = cells.setdefault(key, {"label": label, "system": r["system"], "point": r["point"],
                                      "bytes": r.get("bytes"), "files": r.get("files"),
                                      "warmups": 0, "profiled": 0, "measured": 0, "success": 0, "repeats": 0,
                                      "clock_flagged": [], "writeback_flagged": [], "timing_flagged": [],
                                      "power_flagged": [],
                                      "failures": [], "values": {}})
        if r.get("warmup"):
            cell["warmups"] += 1
            continue
        if r.get("profile"):
            cell["profiled"] += 1
            continue
        # Host disturbances first: such a run says nothing about the system
        # under test, so it counts neither as a success nor as a failure.
        clock = r.get("clock")
        if clock is not None and not clock.get("ok", True):
            # The emulated link ran on a disturbed clock (a time-sync agent
            # stepped or slewed CLOCK_MONOTONIC, or the VM was paused, see
            # lab.py): kept in the raw data and listed, but not a
            # measurement of the nominal point.
            cell["clock_flagged"].append({"order": r.get("order"), "batch": r["_batch"],
                                          "monotonic_over_raw": clock.get("monotonic_over_raw"),
                                          "realtime_step_ms": clock.get("realtime_step_ms"),
                                          "host_offset_ms": clock.get("host_offset_ms"),
                                          "success": r.get("success")})
            continue
        writeback = r.get("writeback")
        if writeback is not None and not writeback.get("ok", True):
            # The dirty-page limits were no longer held when the run ended
            # (lab.py, Page-cache writeback): the receiver may have waited
            # for the disk. Kept in the raw data and listed, as above.
            cell["writeback_flagged"].append({"order": r.get("order"), "batch": r["_batch"],
                                              "dirty_bytes": writeback.get("vm.dirty_bytes"),
                                              "dirty_ratio": writeback.get("vm.dirty_ratio"),
                                              "success": r.get("success")})
            continue
        if r.get("success") and not (r.get("marks_sender") and r.get("marks_receiver")):
            # The data moved, but the host deleted one side's timing marks
            # (bench.disturbed, "timing"): there is nothing to measure.
            cell["timing_flagged"].append({"order": r.get("order"), "batch": r["_batch"],
                                           "started": r.get("started"),
                                           "sender_marks": bool(r.get("marks_sender")),
                                           "receiver_marks": bool(r.get("marks_receiver"))})
            continue
        power = power_overlap(r, windows)
        if power:
            cell["power_flagged"].append({"order": r.get("order"), "batch": r["_batch"], "events": power,
                                          "success": r.get("success")})
            continue
        cell["measured"] += 1
        if r.get("replaces") is not None:
            cell["repeats"] += 1
        if not r.get("success"):
            cell["failures"].append({"order": r.get("order"), "batch": r["_batch"], "reason": failure_reason(r)})
            continue
        cell["success"] += 1
        for k, v in derived(r).items():
            if k in METRICS and isinstance(v, (int, float)):
                cell["values"].setdefault(k, []).append(float(v))

    summary_cells = []
    for (label, system), cell in cells.items():
        stats = {}
        for metric, values in sorted(cell["values"].items()):
            stats[metric] = describe(values, f"{exp}|{label}|{system}|{metric}", boot=METRICS[metric][2])
        summary_cells.append({k: cell[k] for k in ("label", "system", "point", "bytes", "files", "warmups",
                                                   "profiled", "measured", "success", "repeats", "clock_flagged",
                                                   "writeback_flagged", "timing_flagged", "power_flagged",
                                                   "failures")}
                             | {"stats": stats})

    order_labels = []
    for p in cfg["points"]:
        lab = point_label(dict(defaults, **p), defaults)
        if lab not in order_labels:
            order_labels.append(lab)
    summary_cells.sort(key=lambda c: (order_labels.index(c["label"]) if c["label"] in order_labels else 999,
                                      c["system"]))

    comps = []
    spec = COMPARISONS.get(exp, DEFAULT_COMPARISONS)
    for a_sys, b_sys in spec.get("systems", []):
        for label in order_labels:
            a, b = cells.get((label, a_sys)), cells.get((label, b_sys))
            if a and b:
                comps.append(compare(exp, f"{label}: {a_sys} → {b_sys}", label, a, b, kind="systems"))
    for a_label, b_label in spec.get("point_pairs", []):
        for system in sorted({s for (_, s) in cells}):
            a, b = cells.get((a_label, system)), cells.get((b_label, system))
            if a and b:
                comps.append(compare(exp, f"{system}: {a_label} → {b_label}", b_label, a, b, kind="points"))
    ref = spec.get("points", {}).get("reference")
    if ref:
        systems = sorted({s for (_, s) in cells})
        for system in systems:
            a = cells.get((ref, system))
            if not a:
                continue
            for label in order_labels:
                if label == ref or (label, system) not in cells:
                    continue
                comps.append(compare(exp, f"{system}: {ref} → {label}", label, a, cells[(label, system)],
                                     kind="points"))

    verification = {}
    layouts = set()
    for d in dirs:
        try:
            with open(os.path.join(d, "batch.json"), encoding="utf-8") as f:
                meta = json.load(f)
        except (OSError, json.JSONDecodeError):
            layouts.add("unknown")
            continue
        node_cpus = (meta.get("environment") or {}).get("node_cpus")
        layouts.add("shared" if isinstance(node_cpus, str) and node_cpus.startswith("shared")
                    else "pinned" if isinstance(node_cpus, dict) else "unknown")
        for key, v in (meta.get("verification") or {}).items():
            udp = v.get("iperf3_udp") or {}
            measured, dropped = robust_rtt(v.get("ping_samples") or [])
            if measured is None:
                measured = v.get("rtt_measured_ms")
            nominal = v.get("rtt_ms")
            error = (measured - nominal) / nominal * 100 if measured is not None and nominal else None
            verification[f"{os.path.basename(d)}|{key}"] = {
                "rtt_ms": nominal, "rtt_measured_ms": measured, "rtt_harness_ms": v.get("rtt_measured_ms"),
                "ping_samples_dropped": dropped,
                "rtt_error_pct": error, "rtt_within_5pct": abs(error) <= 5.0 if error is not None else None,
                "per_hop_delay_ms": (v.get("calibration") or {}).get("quarter_ms"),
                "tcp_mbit": (v.get("iperf3_tcp") or {}).get("received_mbit"),
                "udp_offered_mbit": udp.get("offered_mbit"), "udp_lost_pct": udp.get("lost_percent"),
                "netem_drop_pct": (udp.get("netem") or {}).get("drop_pct"),
            }

    return {
        "exp": exp,
        "title": cfg.get("title"),
        "generated": datetime.datetime.now(datetime.timezone.utc).isoformat(timespec="seconds"),
        "batches": [os.path.basename(d) for d in dirs],
        # "shared" when every batch ran with the nodes sharing every CPU (lab.NODE_CPUS
        # is None); only then does host_busy_pct say whether a run was CPU-bound.
        "node_cpus": layouts.pop() if len(layouts) == 1 else "mixed",
        "method": {"resamples": RESAMPLES, "seed_base": SEED_BASE, "ci": "percentile bootstrap, 95%",
                   "different_if": f"CI of median difference excludes 0 and |Δ| >= {MIN_RELATIVE}% of A's median",
                   "mann_whitney": "two-sided, normal approximation, tie + continuity corrected (reference only)"},
        "notes": cfg.get("notes", []),
        "cells": summary_cells,
        "comparisons": comps,
        "verification": verification,
    }


def robust_rtt(samples):
    """Sum of the per-leg minimum ping RTT over all samples, leaving out a
    leg whose minimum is 0: ping clamps a negative trip time (the wall clock
    stepped back during the sample) to 0. Returns (rtt_ms, dropped legs)."""
    legs, dropped = {"leg1": [], "leg2": []}, 0
    for sample in samples:
        for leg in legs:
            v = sample.get(leg) or {}
            if v.get("min_ms") is None:
                continue
            if v["min_ms"] <= 0:
                dropped += 1
                continue
            legs[leg].append(v["min_ms"])
    if not legs["leg1"] or not legs["leg2"]:
        return None, dropped
    return min(legs["leg1"]) + min(legs["leg2"]), dropped


def compare(exp, name, label, a, b, kind):
    out = {"name": name, "kind": kind, "label": label, "a": f"{a['label']}/{a['system']}",
           "b": f"{b['label']}/{b['system']}", "metrics": {}}
    for metric in COMPARED:
        va, vb = a["values"].get(metric, []), b["values"].get(metric, [])
        if len(va) < 2 or len(vb) < 2:
            continue
        ma, mb = statistics.median(va), statistics.median(vb)
        diff = mb - ma
        rel = diff / ma * 100 if ma else None
        ci = bootstrap_diff_ci(va, vb, f"{exp}|{name}|{metric}")
        excludes_zero = ci is not None and (ci[0] > 0 or ci[1] < 0)
        different = excludes_zero and rel is not None and abs(rel) >= MIN_RELATIVE
        better = METRICS[metric][1]
        # The spec's sign: positive when B is better (Δt = (tA - tB)/tA for
        # times, Δg = (gB - gA)/gA for goodput).
        gain = (-rel if better == "lower" else rel) if rel is not None else None
        if different:
            b_better = (diff < 0) if better == "lower" else (diff > 0)
            verdict = "khác biệt: B tốt hơn" if b_better else "khác biệt: B kém hơn"
        else:
            verdict = "không phân biệt được"
        out["metrics"][metric] = {"n_a": len(va), "n_b": len(vb), "median_a": ma, "median_b": mb,
                                  "diff": diff, "diff_pct": rel, "gain_pct": gain, "diff_ci95": ci,
                                  "ci_excludes_zero": excludes_zero, "different": different,
                                  "verdict": verdict, "mann_whitney": mann_whitney(va, vb)}
    return out


# --------------------------------------------------------------------------
# Markdown


def fmt(v, digits=1):
    if v is None:
        return "—"
    if isinstance(v, float):
        if abs(v) >= 1000:
            return f"{v:,.0f}".replace(",", " ")
        return f"{v:.{digits}f}"
    return str(v)


def pct(v, digits=2):
    return "—" if v is None else f"{fmt(float(v), digits)}%"


def fmt_ci(ci, digits=1):
    if not ci:
        return "—"
    return f"[{fmt(ci[0], digits)}; {fmt(ci[1], digits)}]"


def markdown(s):
    lines = [f"# {s['exp']} — {s['title']}", "",
             f"*Sinh tự động bởi `benchmark/analysis/analyze.py` lúc {s['generated']} từ batch "
             f"{', '.join(s['batches'])}. Không sửa tay: chạy lại `make analyze`.*", "",
             "Trung vị kèm khoảng tin cậy 95% bootstrap của trung vị (10 000 lần lấy mẫu lại). "
             "Lượt khởi động và lượt đo CPU profile không tính. Lượt lỗi được đếm nhưng không vào thống kê. "
             "Lượt bị máy chủ làm xáo trộn (đồng hồ, cấu hình ghi đĩa, nguồn điện) không tính vào cột thành công/đo "
             "và được liệt kê dưới bảng.", ""]
    if s["notes"]:
        lines += ["**Ghi chú cấu hình**", ""] + [f"- {n}" for n in s["notes"]] + [""]

    lines += ["## Từng ô (điểm × hệ thống)", "",
              "| Điểm | Hệ thống | thành công/đo | Tổng (ms) | CI95 | CV | Setup T0→T3 (ms) | CI95 | "
              "Goodput dữ liệu (Mbit/s) | CI95 | CPU tổng (CPU-s/GiB) | RSS nhận (MiB) | chờ chunk P95 (ms) |",
              "|---|---|---|---|---|---|---|---|---|---|---|---|---|"]
    for c in s["cells"]:
        st = c["stats"]

        def g(metric, field="median"):
            return (st.get(metric) or {}).get(field)
        cv = g("t_total_ms", "cv")
        lines.append(
            f"| {c['label']} | {c['system']} | {c['success']}/{c['measured']} | {fmt(g('t_total_ms'))} | "
            f"{fmt_ci(g('t_total_ms', 'median_ci95'))} | {pct(cv * 100 if cv is not None else None, 1)} | "
            f"{fmt(g('t_setup_ms'))} | {fmt_ci(g('t_setup_ms', 'median_ci95'))} | {fmt(g('goodput_data_mbit'))} | "
            f"{fmt_ci(g('goodput_data_mbit', 'median_ci95'))} | {fmt(g('cpu_s_per_gib_total'), 2)} | "
            f"{fmt(g('peak_rss_mib_receiver'))} | {fmt(g('chunk_wait_p95_ms'), 2)} |")
    lines.append("")
    if any((c["stats"].get("host_busy_pct") or {}).get("n") for c in s["cells"]):
        lines += ["**CPU của cả máy trong lượt đo** (`host_cpu`: phần trăm thời gian CPU của mọi CPU cộng lại; "
                  "iowait là lúc CPU rảnh mà còn I/O đĩa đang chờ; steal là lúc hypervisor giữ vCPU lại). Cột cuối chỉ kết luận khi mọi batch chạy với các nút "
                  "dùng chung mọi CPU; khi mỗi nút có CPU riêng thì ghi —.", "",
                  f"| Điểm | Hệ thống | bận, trung vị (%) | bận, lớn nhất (%) | iowait, trung vị (%) | "
                  f"steal, lớn nhất (%) | "
                  f"CPU là giới hạn (bận, trung vị ≥ {CPU_BOUND_PCT:.0f}%) |",
                  "|---|---|---|---|---|---|---|"]
        for c in s["cells"]:
            busy, steal = c["stats"].get("host_busy_pct") or {}, c["stats"].get("host_steal_pct") or {}
            iowait = c["stats"].get("host_iowait_pct") or {}
            if not busy.get("n"):
                continue
            bound = ("—" if s.get("node_cpus") != "shared"
                     else "có" if busy["median"] >= CPU_BOUND_PCT else "không")
            lines.append(f"| {c['label']} | {c['system']} | {fmt(busy['median'])} | {fmt(busy['max'])} | "
                         f"{fmt(iowait.get('median'))} | {fmt(steal.get('max'), 2)} | {bound} |")
        lines.append("")
    lossy = [(c, float(c["point"]["loss_pct"])) for c in s["cells"] if (c.get("point") or {}).get("loss_pct")
             and (c["stats"].get("netem_drop_pct") or {}).get("n")]
    if lossy:
        lines += ["**Mất gói thật sự trong lượt đo** (bộ đếm của netem trên relay → receiver: số lần rơi trên số gói). "
                  "So sánh hai hệ thống chỉ công bằng khi tỉ lệ này bằng tỉ lệ cấu hình ở cả hai; tỉ lệ thấp hơn hẳn nghĩa là "
                  "netem làm rơi cả lô gói như một gói (`benchmark/harness/lab.py`, `set_offload`).", "",
                  "| Điểm | Hệ thống | cấu hình (%) | đo được, trung vị (%) | nhỏ nhất–lớn nhất (%) | đạt (lệch ≤ 25%) |",
                  "|---|---|---|---|---|---|"]
        for c, loss in lossy:
            got = c["stats"]["netem_drop_pct"]
            lines.append(f"| {c['label']} | {c['system']} | {loss:g} | {fmt(got['median'], 3)} | "
                         f"{fmt(got['min'], 3)}–{fmt(got['max'], 3)} | "
                         f"{'có' if abs(got['median'] / loss - 1) <= 0.25 else '**không**'} |")
        lines.append("")
    flagged = [(c["label"], c["system"], f) for c in s["cells"] for f in c.get("clock_flagged", [])]
    if flagged:
        lines += ["**Lượt bị loại vì đồng hồ bị xáo trộn** (giữ trong dữ liệu thô, không tính vào thành công/đo "
                  "và thống kê; xem `benchmark/harness/lab.py`, phần Clock)", ""]
        lines += [f"- {lab} / {sys_}: lượt #{f['order']} ({f['batch']}): MONOTONIC/RAW = {f['monotonic_over_raw']}, "
                  f"bước nhảy giờ thực {f['realtime_step_ms']} ms, lệch so với host {f.get('host_offset_ms')} ms"
                  for lab, sys_, f in flagged]
        lines.append("")
    flagged = [(c["label"], c["system"], f) for c in s["cells"] for f in c.get("writeback_flagged", [])]
    if flagged:
        lines += ["**Lượt bị loại vì mất cấu hình giữ ghi đĩa** (giữ trong dữ liệu thô, không tính; xem "
                  "`benchmark/harness/lab.py`, phần Page-cache writeback)", ""]
        lines += [f"- {lab} / {sys_}: lượt #{f['order']} ({f['batch']}): vm.dirty_bytes = {f['dirty_bytes']}, "
                  f"vm.dirty_ratio = {f['dirty_ratio']}" for lab, sys_, f in flagged]
        lines.append("")
    flagged = [(c["label"], c["system"], f) for c in s["cells"] for f in c.get("timing_flagged", [])]
    if flagged:
        lines += ["**Lượt bị loại vì máy chủ xóa tệp mốc thời gian** (dữ liệu đã truyền xong nhưng tệp mốc của "
                  "một bên bị xóa: systemd-logind xóa tệp của user trong /dev/shm khi phiên đăng nhập cuối của user "
                  "đóng; giữ trong dữ liệu thô, không tính)", ""]
        lines += [f"- {lab} / {sys_}: lượt #{f['order']} ({f['batch']}, bắt đầu {f['started']}): mốc của sender "
                  f"{'còn' if f['sender_marks'] else 'mất'}, của receiver {'còn' if f['receiver_marks'] else 'mất'}"
                  for lab, sys_, f in flagged]
        lines.append("")
    flagged = [(c["label"], c["system"], f) for c in s["cells"] for f in c.get("power_flagged", [])]
    if flagged:
        lines += ["**Lượt bị loại vì máy chạy pin hoặc vào Modern Standby** (giữ trong dữ liệu thô, không tính; "
                  "sự kiện nguồn của Windows ở `benchmark/results/host/`)", ""]
        lines += [f"- {lab} / {sys_}: lượt #{f['order']} ({f['batch']}): {', '.join(f['events'])}"
                  for lab, sys_, f in flagged]
        lines.append("")
    repeats = sum(c.get("repeats", 0) for c in s["cells"])
    if repeats:
        lines += [f"Có {repeats} lượt đo lặp lại thay cho lượt bị loại ở trên (trường `replaces` trong "
                  "`runs.jsonl`); chúng được tính như lượt đo thường.", ""]
    fails = [(c["label"], c["system"], f) for c in s["cells"] for f in c["failures"]]
    if fails:
        lines += ["**Lượt lỗi** (giữ trong dữ liệu thô)", ""]
        lines += [f"- {lab} / {sys_}: lượt #{f['order']} ({f['batch']}): {f['reason']}" for lab, sys_, f in fails]
        lines.append("")

    if s["comparisons"]:
        lines += ["## So sánh A → B", "",
                  "Δ = trung vị B − trung vị A; \"lợi ích của B\" theo quy ước của đặc tả (dương là B tốt hơn: "
                  "Δt = (tA − tB)/tA với thời gian, Δg = (gB − gA)/gA với goodput). CI95 của Δ bằng bootstrap độc lập từng nhóm. "
                  f"\"Khác biệt\" khi CI loại trừ 0 và |Δ| ≥ {MIN_RELATIVE:.0f}% trung vị A. "
                  "p Mann–Whitney chỉ để tham khảo.", "",
                  "| So sánh | Chỉ số | A | B | Δ = B − A | Δ% | lợi ích của B | CI95 của Δ | Kết luận | p (MW) |",
                  "|---|---|---|---|---|---|---|---|---|---|"]
        for comp in s["comparisons"]:
            for metric in ("t_total_ms", "t_setup_ms", "goodput_data_mbit", "cpu_s_per_gib_total",
                           "chunk_wait_p95_ms"):
                m = comp["metrics"].get(metric)
                if not m:
                    continue
                digits = 2 if metric.startswith("cpu") else 1
                mw = m["mann_whitney"] or {}
                p_text = "—" if mw.get("p") is None else format(mw["p"], ".3g")
                lines.append(f"| {comp['name']} | {metric} | {fmt(m['median_a'], digits)} | "
                             f"{fmt(m['median_b'], digits)} | {fmt(m['diff'], digits)} | {pct(m['diff_pct'], 1)} | "
                             f"{pct(m['gain_pct'], 1)} | {fmt_ci(m['diff_ci95'], digits)} | {m['verdict']} | "
                             f"{p_text} |")
        lines.append("")

    if s["verification"]:
        lines += ["## Kiểm tra mô phỏng mạng trước khi đo", "",
                  "| Batch / điểm | RTT danh định | RTT đo (min ping) | sai số | delay/chặng | iperf3 TCP (Mbit/s) | "
                  "UDP mất (iperf3) | netem rơi |",
                  "|---|---|---|---|---|---|---|---|"]
        for key, v in s["verification"].items():
            batch, point = key.split("|", 1)
            try:
                p = json.loads(point)
                short = p.get("label") or ", ".join(f"{k}={p[k]}" for k in ("workload", "rtt_ms", "loss_pct", "rate_mbit"))
            except json.JSONDecodeError:
                short = point
            ok = "" if v["rtt_within_5pct"] in (True, None) else " ⚠"
            if v.get("ping_samples_dropped"):
                ok += f" (bỏ {v['ping_samples_dropped']} mẫu ping min = 0; harness ghi {fmt(v['rtt_harness_ms'], 3)})"
            lines.append(f"| {batch} / {short} | {fmt(v['rtt_ms'])} | {fmt(v['rtt_measured_ms'], 3)} | "
                         f"{pct(v['rtt_error_pct'])}{ok} | {fmt(v['per_hop_delay_ms'], 4)} | {fmt(v['tcp_mbit'])} | "
                         f"{pct(v['udp_lost_pct'])} | {pct(v['netem_drop_pct'])} |")
        lines.append("")
    return "\n".join(lines) + "\n"


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("exps", nargs="*", help="experiments (default: every one with raw data)")
    parser.add_argument("--batch", default="latest", help="latest (default), all, or a batch stamp")
    args = parser.parse_args()
    exps = args.exps or sorted(os.path.basename(d) for d in glob.glob(os.path.join(RAW, "*")) if os.path.isdir(d))
    for exp in exps:
        if not os.path.exists(os.path.join(CONFIGS, f"{exp}.json")):
            print(f"{exp}: no config, skipped", file=sys.stderr)
            continue
        s = analyse(exp, args.batch)
        if s is None:
            print(f"{exp}: no raw data, skipped", file=sys.stderr)
            continue
        out_dir = os.path.join(OUT, exp)
        os.makedirs(out_dir, exist_ok=True)
        with open(os.path.join(out_dir, "summary.json"), "w", encoding="utf-8", newline="\n") as f:
            json.dump(s, f, indent=1, ensure_ascii=False)
        with open(os.path.join(out_dir, "summary.md"), "w", encoding="utf-8", newline="\n") as f:
            f.write(markdown(s))
        n_runs = sum(c["measured"] for c in s["cells"])
        print(f"{exp}: {len(s['cells'])} cells, {n_runs} measured runs, {len(s['comparisons'])} comparisons "
              f"-> {os.path.relpath(out_dir, BENCH)}")


if __name__ == "__main__":
    main()
