#!/usr/bin/env python3
"""Per-run summaries of a stall probe (benchmark/harness/stall_probe.py),
over the data phase of each run: from the receiver's
first-data-frame-received mark to its last-byte-written mark (both
CLOCK_MONOTONIC_RAW, the clock of the probe).

    stall_report.py diag PROBE.jsonl[.gz] MARKS
        runs of diag.py. MARKS is the diag work directory, which holds
        run*/t-rcv.jsonl, or the marks.jsonl that `marks` wrote from it
    stall_report.py marks DIAG_WORKDIR > marks.jsonl
        the two receiver marks of each diag.py run, one line per run
    stall_report.py batch BASE
        a bench.py batch: BASE holds runs.jsonl (marks come from it) and
        probe.jsonl[.gz], or BASE/raw/<EXP>/<stamp>/runs.jsonl and
        BASE/probe.jsonl as the harness left them
    stall_report.py stacks BASE ORDER...
        kernel stacks of the croc threads in D state during those runs

Per run it sums: PSI stall time (ms; cpu, io, memory; "some" and "full"),
run-queue wait of each croc process's threads (ms), UDP errors of each
node's namespace, steal ticks, and counts D-state samples by (role, wchan).
The files results/diag/*/probe-per-run.txt and probe-stacks.txt were
written by this script; for example, from the repository root:

    stall_report.py batch benchmark/results/diag/20261214T123334Z-stalltest-longrelay
    stall_report.py diag benchmark/results/diag/20261214T122555Z-stallprobe2/probe.jsonl.gz \\
        benchmark/results/diag/20261214T122555Z-stallprobe2/marks.jsonl"""
import collections
import glob
import gzip
import json
import os
import sys

MARKS = ("first-data-frame-received", "last-byte-written")


def load(path):
    opener = gzip.open if path.endswith(".gz") else open
    with opener(path, "rt") as f:
        return [json.loads(line) for line in f]


def find(base, name):
    """base/name, or its gzip-compressed copy base/name.gz."""
    path = os.path.join(base, name)
    return path if os.path.exists(path) else path + ".gz"


def aggregate(notable, t1, t2):
    agg = collections.Counter()
    ds = collections.Counter()
    for q in notable:
        if not t1 <= q["t_raw_ns"] <= t2:
            continue
        for k, v in (q.get("psi_us") or {}).items():
            agg["psi_ms." + k] += v / 1000
        for role, v in (q.get("runq_ms") or {}).items():
            agg["runq_ms." + role] += v
        for role, bad in (q.get("udp_err") or {}).items():
            for k, v in bad.items():
                agg[f"udp.{role}.{k}"] += v
        if "steal_ticks" in q:
            agg["steal"] += q["steal_ticks"]
        for d in q.get("dstate", []):
            ds[(d["role"], d["wchan"])] += 1
    return {k: round(v, 1) for k, v in sorted(agg.items())}, dict(ds)


def receiver_marks(path):
    out = {}
    with open(path) as f:
        for line in f:
            try:
                r = json.loads(line)
            except ValueError:
                continue
            if "mark" in r:
                out.setdefault(r["mark"], []).append(r["t_ns"])
    return out


def workdir_marks(workdir):
    """(run name, receiver marks) of each diag.py run, in name order."""
    for run in sorted(glob.glob(os.path.join(workdir, "run*"))):
        p = os.path.join(run, "t-rcv.jsonl")
        if os.path.exists(p):
            yield os.path.basename(run), receiver_marks(p)


def marks(workdir):
    for name, m in workdir_marks(workdir):
        print(json.dumps({"run": name, "marks": {k: m[k] for k in MARKS if k in m},
                          "mark_names": sorted(m)[:12]}))


def diag(probe_path, source):
    notable = [p for p in load(probe_path) if "beat" not in p]
    if os.path.isdir(source):
        runs = ((name, m, sorted(m)[:12]) for name, m in workdir_marks(source))
    else:
        runs = ((r["run"], r["marks"], r["mark_names"]) for r in load(source))
    for name, m, names in runs:
        if MARKS[0] not in m or MARKS[1] not in m:
            print(name, "marks:", names)
            continue
        t1, t2 = m[MARKS[0]][0], m[MARKS[1]][0]
        agg, ds = aggregate(notable, t1, t2)
        print(f"{name:28s} data {(t2 - t1) / 1e6:7.1f} ms {agg} D={ds}")


def batch_runs(base):
    if os.path.exists(os.path.join(base, "runs.jsonl")):
        return load(os.path.join(base, "runs.jsonl"))
    return load(glob.glob(os.path.join(base, "raw", "*", "*", "runs.jsonl"))[0])


def batch(base):
    probe = load(find(base, "probe.jsonl"))
    notable = [p for p in probe if "beat" not in p]
    gaps = sorted((p["probe_gap_ms"] for p in probe if "probe_gap_ms" in p), reverse=True)[:8]
    print(f"probe lines {len(probe)}, notable {len(notable)}, probe gaps {gaps}")
    for r in batch_runs(base):
        mr = r["marks_receiver"]
        t1, t2 = mr["first-data-frame-received"][0], mr["last-byte-written"][0]
        agg, ds = aggregate(notable, t1, t2)
        m, cw, cpu = r["metrics"], r["chunk_wait"], r["cpu_s"]
        print(f"#{r['order']:2d} {r['point']['label']:13s} gp {m['goodput_data_mbit']:6.2f} cwmax {cw['max_ms']:7.1f} "
              f"cpu s/r/rly {cpu['sender']:.2f}/{cpu['receiver']:.2f}/{cpu['relay']:.2f} {agg} D={ds}")


def stacks(base, orders):
    runs = {r["order"]: r for r in batch_runs(base)}
    probe = load(find(base, "probe.jsonl"))
    for order in orders:
        r = runs[order]
        mr = r["marks_receiver"]
        t1, t2 = mr["first-data-frame-received"][0], mr["last-byte-written"][0]
        counts, when = collections.Counter(), []
        for p in probe:
            if t1 <= p["t_raw_ns"] <= t2 and p.get("dstate"):
                when.append(round((p["t_raw_ns"] - t1) / 1e6))
                for d in p["dstate"]:
                    counts[" < ".join(d["stack"][:7])] += 1
        print(f"== run #{order} {r['point']['label']} gp {r['metrics']['goodput_data_mbit']}")
        for s, n in counts.most_common(8):
            print(f"   {n:4d} {s}")
        if when:
            print("   D-state from", when[0], "ms to", when[-1], "ms after first data frame")


def main():
    if len(sys.argv) >= 4 and sys.argv[1] == "diag":
        diag(sys.argv[2], sys.argv[3])
    elif len(sys.argv) == 3 and sys.argv[1] == "marks":
        marks(sys.argv[2])
    elif len(sys.argv) == 3 and sys.argv[1] == "batch":
        batch(sys.argv[2])
    elif len(sys.argv) >= 4 and sys.argv[1] == "stacks":
        stacks(sys.argv[2], [int(o) for o in sys.argv[3:]])
    else:
        sys.exit(__doc__)


if __name__ == "__main__":
    main()
