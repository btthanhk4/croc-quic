#!/usr/bin/env python3
"""Stall probe (P8 diagnosis); run as root next to a diag or bench.py
run; it ends by itself.

Every --interval-ms it records, with CLOCK_MONOTONIC_RAW timestamps (the
clock of the croc timing marks), only what changed:
  * its own scheduling gaps (an iteration that took > --gap-ms): if the probe,
    pinned to a CPU no lab node uses, also stops, the whole VM stopped;
  * system-wide PSI totals (io, cpu, memory) over 2 ms in the interval;
  * steal time of the VM's CPUs (/proc/stat), if the hypervisor reports it;
  * per croc process (relay, send, recv): UDP error counters of its network
    namespace (/proc/<pid>/net/snmp: RcvbufErrors, SndbufErrors, InErrors),
    the run-queue wait of its threads (schedstat) over 5 ms in the interval,
    and threads in D state with wchan and kernel stack.
Writes JSON lines to --out; a heartbeat line every second.

    sudo taskset -c 1 python3 benchmark/harness/stall_probe.py --out probe.jsonl --duration 860

Pin it to a CPU that no lab node uses (nodes have CPUs 2-7). Summaries:
benchmark/analysis/stall_report.py. The fsync diagnosis of 14/12 10:50Z
(results/diag/20261214T105042Z-stallprobe) used a first version that
sampled D-state threads and PSI the same way, without the UDP, run-queue
and steal counters."""
import argparse
import glob
import json
import os
import time

RAW = time.CLOCK_MONOTONIC_RAW
UDP_KEYS = ("InDatagrams", "InErrors", "RcvbufErrors", "SndbufErrors", "NoPorts")


def psi_total(path):
    out = {}
    try:
        with open(path) as f:
            for line in f:
                kind, rest = line.split(" ", 1)
                out[kind] = int(rest.rsplit("total=", 1)[1])
    except (OSError, ValueError, IndexError):
        pass
    return out


def read(path, limit=8000):
    try:
        with open(path) as f:
            return f.read(limit)
    except OSError:
        return ""


def udp_counters(pid):
    lines = [l.split() for l in read(f"/proc/{pid}/net/snmp").splitlines() if l.startswith("Udp:")]
    if len(lines) < 2:
        return {}
    row = dict(zip(lines[0][1:], lines[1][1:]))
    return {k: int(row[k]) for k in UDP_KEYS if k in row}


def runq_wait_ns(pid):
    total = 0
    for task in glob.glob(f"/proc/{pid}/task/[0-9]*"):
        parts = read(task + "/schedstat", 100).split()
        if len(parts) >= 2:
            total += int(parts[1])
    return total


def steal_ticks():
    total = 0
    for line in read("/proc/stat", 20000).splitlines():
        if line.startswith("cpu") and not line.startswith("cpu "):
            parts = line.split()
            if len(parts) > 8:
                total += int(parts[8])
    return total


def croc_pids():
    found = {}
    for d in glob.glob("/proc/[0-9]*"):
        cmd = read(d + "/cmdline", 400).split("\0")
        if not cmd or "croc" not in os.path.basename(cmd[0]):
            continue
        pid = int(d[6:])
        role = "relay" if "relay" in cmd else "send" if "send" in cmd else "recv"
        found[pid] = {"role": role}
    return found


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--out", required=True)
    ap.add_argument("--duration", type=float, default=900)
    ap.add_argument("--interval-ms", type=float, default=10)
    ap.add_argument("--gap-ms", type=float, default=40)
    a = ap.parse_args()
    end = time.monotonic() + a.duration
    pids, last_scan = {}, 0.0
    kinds = ("io", "cpu", "memory")
    prev = {k: psi_total(f"/proc/pressure/{k}") for k in kinds}
    prev_udp, prev_rq = {}, {}
    prev_steal = steal_ticks()
    last_t = time.clock_gettime_ns(RAW)
    last_beat = 0
    with open(a.out, "w") as out:
        while time.monotonic() < end:
            time.sleep(a.interval_ms / 1000)
            now = time.clock_gettime_ns(RAW)
            rec = {}
            gap_ms = (now - last_t) / 1e6
            last_t = now
            if gap_ms > a.gap_ms:
                rec["probe_gap_ms"] = round(gap_ms, 1)
            if now / 1e9 - last_scan > 0.2:
                pids, last_scan = croc_pids(), now / 1e9
            for kind in kinds:
                cur = psi_total(f"/proc/pressure/{kind}")
                for k, v in cur.items():
                    d = v - prev[kind].get(k, v)
                    if d > 2000:  # > 2 ms of stall in this interval
                        rec.setdefault("psi_us", {})[f"{kind}.{k}"] = d
                prev[kind] = cur
            st = steal_ticks()
            if st > prev_steal:
                rec["steal_ticks"] = st - prev_steal
            prev_steal = st
            for pid, info in list(pids.items()):
                role = info["role"]
                udp = udp_counters(pid)
                p = prev_udp.get(pid)
                if p:
                    bad = {k: udp[k] - p[k] for k in ("InErrors", "RcvbufErrors", "SndbufErrors", "NoPorts")
                           if k in udp and k in p and udp[k] > p[k]}
                    if bad:
                        rec.setdefault("udp_err", {})[role] = bad
                if udp:
                    prev_udp[pid] = udp
                rq = runq_wait_ns(pid)
                if pid in prev_rq and rq - prev_rq[pid] > 5e6:
                    rec.setdefault("runq_ms", {})[role] = round((rq - prev_rq[pid]) / 1e6, 1)
                prev_rq[pid] = rq
                for task in glob.glob(f"/proc/{pid}/task/[0-9]*"):
                    stat = read(task + "/stat", 300)
                    try:
                        state = stat.rsplit(")", 1)[1].split()[0]
                    except IndexError:
                        continue
                    if state == "D":
                        stack = read(task + "/stack", 2000).strip().splitlines()
                        rec.setdefault("dstate", []).append({
                            "role": role, "tid": int(task.rsplit("/", 1)[1]),
                            "wchan": read(task + "/wchan", 100),
                            "stack": [s.split("] ", 1)[-1] for s in stack[:8]]})
            notable = bool(rec)
            if notable or now - last_beat > 1e9:
                rec["t_raw_ns"] = now
                if not notable:
                    last_beat = now
                    rec["beat"] = {str(k): v["role"] for k, v in pids.items()}
                    rec["udp"] = {pids[k]["role"]: v for k, v in prev_udp.items() if k in pids}
                out.write(json.dumps(rec) + "\n")
                out.flush()


if __name__ == "__main__":
    main()
