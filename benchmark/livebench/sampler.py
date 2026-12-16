#!/usr/bin/env python3
"""Sample a process's CPU time and memory once per second (LS-AC0).

usage: sampler.py PID OUT.jsonl
Each line: unix time, CPU ticks (user+system) of PID, its RSS in kB, and the
host's UDP datagram counters. Stops when PID exits.
"""
import json
import os
import sys
import time

pid, out = int(sys.argv[1]), sys.argv[2]
ticks = os.sysconf("SC_CLK_TCK")


def udp():
    with open("/proc/net/snmp") as f:
        rows = [line.split() for line in f if line.startswith("Udp:")]
    return dict(zip(rows[0][1:], map(int, rows[1][1:])))


with open(out, "w") as f:
    while True:
        try:
            with open(f"/proc/{pid}/stat") as s:
                fields = s.read().rsplit(")", 1)[1].split()
            with open(f"/proc/{pid}/status") as s:
                rss = next(int(line.split()[1]) for line in s if line.startswith("VmRSS:"))
        except (FileNotFoundError, ProcessLookupError, StopIteration):
            break
        u = udp()
        f.write(json.dumps({"t": time.time(), "cpu_s": (int(fields[11]) + int(fields[12])) / ticks,
                            "rss_kb": rss, "udp_out": u["OutDatagrams"], "udp_in": u["InDatagrams"]}) + "\n")
        f.flush()
        time.sleep(1)
