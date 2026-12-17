#!/usr/bin/env python3
"""Benchmark harness: croc v11.7.2 (system A, TCP relay) vs croc-quic
(system B, QUIC relay) in the three-node namespace lab (lab.py).

    sudo python3 bench.py --exp E1            # run an experiment
    sudo python3 bench.py --exp E1 --plan     # only print the plan and estimate

What it does, following spec sections 6-7:
  * reads benchmark/configs/<EXP>.json (operating points, systems, runs);
  * estimates the run time and writes it into the config's "estimate" field
    before anything runs;
  * builds the lab, records the environment (kernel, CPU, congestion
    control, socket buffers, offloads) and, for every operating point, the
    checks: ping RTT within +-5%, iperf3 TCP and UDP on the shaped leg, tc
    counters;
  * runs, per (system, point) cell, 2 warm-ups that analysis discards and
    then N measured runs, all in one order shuffled with a recorded seed;
  * gives every run a timeout of 3x its expected time; a failed run stays in
    the raw data with its reason;
  * writes one JSON object per run to benchmark/results/raw/<EXP>/<batch>/runs.jsonl.

Each run starts the receiver first and the sender once the receiver is
waiting in its room, so the sender's T0..T3 contain no waiting for a human.
A point with "first": "snd" is the other way round, as in real use: the
sender waits in its room and the receiver comes SETTLE_S later, so T0..T3 and
the process start are the receiver's.
Milestones come from both binaries' benchtiming package (CROC_BENCH_TIMING):
    T0 dial-start (sender)          T1 transport-connected (sender)
    T2 peer-first-message (sender)  T3 peer-pake-complete (sender)
    T4 first-data-frame-received (receiver: the header of the first data
       frame has arrived, the spec's "first data byte at the receiver")
    T5 last-byte-written (receiver, last)  T6 transfer-verified (receiver, last)
Also kept: the sender's first-data-send (t_first_send_ms) and the receiver's
first-decrypted-data-byte (t_first_chunk_ms). The latter fires only once a
whole chunk has arrived, so with large chunks and several streams it comes
late (as T4 a 1 MiB chunk pilot reported 397 Mbit/s on a 100 Mbit/s link).
The receiver also records every chunk completion in memory ("chunk-done",
flushed at T6); the gaps between consecutive completions are H4's chunk
wait time.

A batch can be continued after an interruption (WSL shuts the distro down
when its last session ends): --resume picks up the newest batch of the
experiment if it was made by the same binaries and configuration, and runs
only the plan entries missing from its runs.jsonl.

Host events: the lab is a VM on a laptop. When Windows goes into Modern
Standby the VM is paused, and when it resumes its clock jumps and an
HTCondor restart undoes the writeback hold (below). Before every run the
harness therefore puts back a writeback hold that is gone and, if the clock
is more than 2 ms away from the host clock, waits until it has settled
again (restore_holds; what it did is stored with the next run as
"holds_restored"). A measured run that ends with the clock or the writeback
hold disturbed, or that moved its data but lost a side's timing marks, is
kept in runs.jsonl and repeated once at the end of the plan, under a new
order number with "replaces" naming the run it repeats, up to
REPLACEMENT_SHARE of the measured runs. analyze.py leaves the disturbed runs
out, and also every run that overlaps a time when the host ran on battery or
was in standby (Windows power events, saved under benchmark/results/host/).

The timing marks are lost when the host deletes them. On a server with
systemd-logind, RemoveIPC=yes (the default) deletes every file of
BENCH_USER in /dev/shm, RUN_TMP's marks among them, when BENCH_USER's last
login session ends, e.g. when an SSH login of that user closes, unless the
user lingers (loginctl enable-linger). The batch records whether the user
lingers ("bench_user_linger").

Clocks: the marks are CLOCK_MONOTONIC_RAW (src/benchtiming), and so are the
harness's wall times. The batch holds the kernel clock still
(lab.clock_hold) because under WSL2 two time-sync agents otherwise make
CLOCK_MONOTONIC, the clock of netem and of every protocol timer, run a few
percent fast; each run records how the clocks behaved ("clock").

Disk: the batch also holds the page-cache writeback limits at the kernel
defaults (lab.writeback_hold). With the host's own vm.dirty_bytes each 2 GiB
node could keep only about 18 MB of dirty pages, so a receiver of anything
larger than about 20 MB waited for the virtual disk; batch.json records the
limits found and set ("writeback_hold"), and each run records whether the
hold was still in force when it ended ("writeback").

Logs: the stdout/stderr of sender and receiver, their timing marks and
profiles go to RUN_TMP on tmpfs, which is also their working directory.
Both croc builds draw their progress bar with schollz/progressbar v3.19.1,
whose writeString() calls Sync() on the writer after every render when the
writer is an *os.File. With stderr redirected to a file on ext4, each render
(every 100 ms) was an fsync that waited for a journal commit, while the
goroutines moving the data waited on the bar's lock: sender and receiver
stalled together for 0.1-0.8 s (docs/design/quic-params.md, section 4). On
a terminal, as in real use, that Sync fails at once; on tmpfs it does
nothing. A failed run's files are copied to the batch's failed/ directory.

Memory: under WSL2 the page cache is memory the Windows host has committed
to the VM, and cached datasets grew the VM until Windows ran out of memory
and stopped it (lab.py, Page cache and the host's memory). Under WSL2 every
run therefore starts with lab.drop_page_cache(), recorded as
"page_cache_drop", and a run's sender reads its dataset from disk, the same
way for both systems. On a native Linux host nothing is dropped
("page_cache_drop" is null). On both, datasets leave the cache while they are
written or hashed (evict), so the warm-up runs are the first to read them.

CPU: on a host with fewer than 8 CPUs the three nodes share every CPU
(lab.node_cpus). Every run records host_cpu: the busy, iowait and steal
shares of all the host's CPU time during the run, from /proc/stat. Steal is
time the hypervisor gave elsewhere while a vCPU wanted to run (an EC2 flex
instance is not promised its full CPU at all times); busy near 100 on a
shared host means the run was bound by CPU, not by the emulated link.
"""
import argparse
import atexit
import csv
import datetime
import functools
import glob
import gzip
import hashlib
import io
import json
import math
import os
import random
import re
import select
import shutil
import signal
import string
import subprocess
import sys
import tarfile
import time

import lab

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.dirname(os.path.dirname(HERE))
CONFIGS = os.path.join(REPO, "benchmark", "configs")
RAW = os.path.join(REPO, "benchmark", "results", "raw")

USER = os.environ.get("BENCH_USER", "thanhbt")
WORK = os.environ.get("BENCH_WORK", f"/home/{USER}/cqbench")
# The run being measured keeps its logs, timing marks and profiles on tmpfs,
# which is also the working directory of sender and receiver (module
# docstring, "Logs").
RUN_TMP = os.environ.get("BENCH_RUN_TMP", "/dev/shm/croc-bench-run")
BIN = {
    "baseline": os.environ.get("BENCH_BASELINE_BIN", f"/home/{USER}/bench/bin/croc-baseline"),
    "quic": os.environ.get("BENCH_QUIC_BIN", f"/home/{USER}/bench/bin/croc-quic"),
    # An earlier croc-quic build, to measure a change against its predecessor
    # in the same batch. The batch records its SHA-256 (binary_info).
    "quic-prev": os.environ.get("BENCH_QUIC_PREV_BIN", f"/home/{USER}/bench/bin/croc-quic-prev"),
    # The croc-quic of E1 to E8, before any of the speed changes.
    "quic-first": os.environ.get("BENCH_QUIC_FIRST_BIN", f"/home/{USER}/bench/bin/croc-quic-first"),
}
# UDP port of each croc-quic system's relay: every system talks to a relay of
# its own build.
QUIC_PORT = {"quic": 9009, "quic-reno": 9011, "quic-prev": 9013, "quic-first": 9017}
GSO_PORT_OFFSET = 500
RELAY_PASS = "bench-relay-pass"
# System "quic-reno" is the croc-quic binary with both speed changes of
# 17/12/2026 switched off: plain Reno congestion control (one window for all
# streams) and the PAKE handshake with the relay. It reproduces croc-quic
# before those changes, so both can be measured in the same batch.
RENO_ENV = {"CROC_CONGESTION_FLOWS": "1", "CROC_LEGACY_RELAY_HANDSHAKE": "1"}
# Sender and receiver of the run in progress, killed if the harness stops.
ACTIVE = set()
JOIN_LIMIT = "1000000"  # same admission limits on both relays: never the bottleneck
# With "first": "snd" nothing marks that the sender has entered its room (its
# relay-control-ready comes once the receiver is there). croc v11 needs four
# client-relay round trips from the connected transport to the room, so after
# that mark the harness waits this long plus four end-to-end round trips.
SETTLE_S = 0.5
MiB = 1024 * 1024
# A run whose clock moved more than this away from the host clock was
# paused or stepped (module docstring, "Host events"). Held, the offset
# stays within lab.clock_settle's 2 ms.
HOST_OFFSET_MAX_MS = 20.0
# Disturbed measured runs are repeated, at most this share of the plan's
# measured runs per batch (so a broken environment cannot loop forever).
REPLACEMENT_SHARE = 0.25
# Order numbers of repeated runs start here, after every plan entry.
REPLACEMENT_BASE = 100000

# --------------------------------------------------------------------------
# Datasets: deterministic, incompressible (AES-256-CTR keystream of a seed).


def parse_size(text):
    text = str(text).strip()
    units = {"B": 1, "KiB": 1024, "MiB": MiB, "GiB": 1024 * MiB}
    for unit, factor in sorted(units.items(), key=lambda kv: -len(kv[0])):
        if text.endswith(unit):
            return int(float(text[: -len(unit)]) * factor)
    return int(text)


EVICT_EVERY = 256 * MiB


def evict(f, sync=False):
    """Drop the pages of an open file from the page cache (written ones are
    first written back). Under WSL2 cached datasets grow the VM until Windows
    runs out of memory (lab.drop_page_cache)."""
    if sync:
        f.flush()
        os.fdatasync(f.fileno())
    os.posix_fadvise(f.fileno(), 0, 0, os.POSIX_FADV_DONTNEED)


def keystream_file(path, size, label):
    """Write size bytes of AES-256-CTR keystream keyed by label."""
    os.makedirs(os.path.dirname(path), exist_ok=True)
    tmp = path + ".tmp"
    with open(tmp, "wb") as out:
        if size > 0:
            enc = subprocess.Popen(["openssl", "enc", "-aes-256-ctr", "-nosalt", "-pbkdf2",
                                    "-pass", f"pass:{label}", "-in", "/dev/zero"],
                                   stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
            left = size
            since = 0
            while left > 0:
                chunk = enc.stdout.read(min(left, 4 * MiB))
                if not chunk:
                    raise RuntimeError("openssl keystream ended early")
                out.write(chunk)
                left -= len(chunk)
                since += len(chunk)
                if since >= EVICT_EVERY:
                    evict(out, sync=True)
                    since = 0
            enc.kill()
            enc.wait()
        evict(out, sync=True)
    os.replace(tmp, path)


def compressible(workload):
    """Text workloads are sent as a user would, without --no-compress."""
    return str(workload) == "gosrc" or str(workload).startswith("jsonl:")


@functools.lru_cache(maxsize=1)
def gosrc_tar():
    """The Go files of the installed Go distribution in one tar archive, the
    same bytes on every host with that Go version."""
    root = os.path.join(os.environ.get("GOROOT", "/usr/local/go"), "src")
    paths = sorted(os.path.relpath(os.path.join(d, f), root) for d, _, files in os.walk(root) for f in files if f.endswith(".go"))
    out = io.BytesIO()
    with tarfile.open(fileobj=out, mode="w", format=tarfile.USTAR_FORMAT) as tar:
        for rel in paths:
            with open(os.path.join(root, rel), "rb") as f:
                data = f.read()
            info = tarfile.TarInfo("src/" + rel)
            info.size = len(data)
            tar.addfile(info, io.BytesIO(data))
    return out.getvalue()


def json_lines(size, seed):
    """A web server's log: one JSON object per line."""
    rng = random.Random(f"{seed}:jsonl")
    agents = [f"Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 Chrome/{v}.0.{rng.randrange(10000)}.{rng.randrange(200)} Safari/537.36" for v in range(118, 146)]
    paths = ["/api/items", "/api/cart", "/api/search", "/login", "/static/app.js", "/static/site.css", "/img/banner"]
    out, total, t = [], 0, 1_765_000_000_000
    while total < size:
        t += rng.randrange(40)
        line = json.dumps({"ts": t, "ip": ".".join(str(rng.randrange(256)) for _ in range(4)), "method": rng.choice(["GET", "GET", "GET", "POST"]),
                           "path": f"{rng.choice(paths)}/{rng.randrange(100000)}", "status": rng.choice([200] * 12 + [304, 404, 500]),
                           "bytes": rng.randrange(200, 90000), "ms": round(rng.expovariate(1 / 35), 2), "session": f"{rng.getrandbits(64):016x}",
                           "agent": rng.choice(agents)}) + "\n"
        out.append(line)
        total += len(line)
    return "".join(out).encode()[:size]


def text_file(path, data):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path + ".tmp", "wb") as out:
        out.write(data)
        evict(out, sync=True)
    os.replace(path + ".tmp", path)


def workload_files(workload, seed):
    """[(relative path, size)] of a workload. A workload is a single size
    ("100MiB"), "N x SIZE", "mixed:N:MIN:MAX" (log-uniform sizes),
    "tree:DEPTH:FANOUT:FILES:SIZE" (a directory tree), all of random bytes, or
    text in one file: "gosrc" (gosrc_tar) or "jsonl:SIZE" (json_lines)."""
    w = str(workload)
    if w == "gosrc":
        return [("data.bin", len(gosrc_tar()))]
    if w.startswith("jsonl:"):
        return [("data.bin", parse_size(w.split(":")[1]))]
    if w.startswith("mixed:"):
        _, n, lo, hi = w.split(":")
        rng = random.Random(f"{seed}:{w}")
        lo, hi = math.log(parse_size(lo)), math.log(parse_size(hi))
        return [(f"f{i:04d}.bin", int(math.exp(rng.uniform(lo, hi)))) for i in range(int(n))]
    if w.startswith("tree:"):
        _, depth, fanout, files, size = w.split(":")
        depth, fanout, files, size = int(depth), int(fanout), int(files), parse_size(size)
        out = []

        def walk(prefix, level):
            for f in range(files):
                out.append((os.path.join(prefix, f"f{f}.bin"), size))
            if level < depth:
                for d in range(fanout):
                    walk(os.path.join(prefix, f"d{level}{d}"), level + 1)
        walk("", 1)
        return out
    many = re.fullmatch(r"(\d+)x(\d+(?:\.\d+)?(?:B|KiB|MiB|GiB)?)", w)
    if many:
        return [(f"f{i:04d}.bin", parse_size(many.group(2))) for i in range(int(many.group(1)))]
    return [("data.bin", parse_size(w))]


def dataset_name(workload):
    return "".join(c if c.isalnum() or c in "-_." else "_" for c in str(workload))


def ensure_dataset(workload, seed):
    """Create the dataset once and return (send path, manifest, total bytes).
    A single-file workload is sent as a file, others as a directory."""
    files = workload_files(workload, seed)
    base = os.path.join(WORK, "data", f"seed{seed}", dataset_name(workload))
    manifest_path = base + ".manifest.json"
    if os.path.exists(manifest_path):
        with open(manifest_path) as f:
            manifest = json.load(f)
    else:
        manifest = {}
        for rel, size in files:
            path = os.path.join(base, rel) if len(files) > 1 else base + ".bin"
            if compressible(workload):
                text_file(path, gosrc_tar() if workload == "gosrc" else json_lines(size, seed))
            else:
                keystream_file(path, size, f"{seed}:{workload}:{rel}")
            digest = file_digest(path) if size <= 2 * 1024 * MiB else None
            manifest[rel] = {"size": size, "sha256": digest}
        with open(manifest_path, "w") as f:
            json.dump(manifest, f, indent=1, sort_keys=True)
        subprocess.run(["chown", "-R", f"{USER}:{USER}", os.path.join(WORK, "data")], check=False)
    send_path = base + ".bin" if len(files) == 1 else base
    total = sum(v["size"] for v in manifest.values())
    return send_path, manifest, total


def file_digest(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        since = 0
        while True:
            block = f.read(4 * MiB)
            if not block:
                break
            h.update(block)
            since += len(block)
            if since >= EVICT_EVERY:
                evict(f)
                since = 0
        evict(f)
    return h.hexdigest()


def check_received(send_path, manifest, recv_dir):
    """Every file present with the right size, and the right SHA-256 for
    files up to 2 GiB (croc itself verifies every file's hash before it
    exits 0, so larger files are covered by croc's own check)."""
    single = len(manifest) == 1 and send_path.endswith(".bin") and os.path.isfile(send_path)
    root = recv_dir if single else os.path.join(recv_dir, os.path.basename(send_path))
    for rel, info in manifest.items():
        path = os.path.join(recv_dir, os.path.basename(send_path)) if single else os.path.join(root, rel)
        if not os.path.exists(path):
            return False, f"missing {rel}"
        if os.path.getsize(path) != info["size"]:
            return False, f"size of {rel}: {os.path.getsize(path)} != {info['size']}"
        if info.get("sha256") and file_digest(path) != info["sha256"]:
            return False, f"sha256 of {rel} differs"
    return True, "ok"


# --------------------------------------------------------------------------
# Processes


def read_proc_cpu(pid):
    """utime + stime of a live process, in seconds."""
    try:
        with open(f"/proc/{pid}/stat") as f:
            fields = f.read().rsplit(")", 1)[1].split()
        ticks = os.sysconf("SC_CLK_TCK")
        return (int(fields[11]) + int(fields[12])) / ticks
    except (OSError, IndexError, ValueError):
        return None


def read_proc_hwm_kib(pid):
    try:
        with open(f"/proc/{pid}/status") as f:
            for line in f:
                if line.startswith("VmHWM:"):
                    return int(line.split()[1])
    except OSError:
        pass
    return None


def reset_proc_hwm(pid):
    try:
        with open(f"/proc/{pid}/clear_refs", "w") as f:
            f.write("5")  # reset the peak RSS (VmHWM)
    except OSError:
        pass


class Relays:
    """Long-lived relays in the relay namespace. croc-quic needs one relay
    (UDP 9009) for every stream count; croc v11 takes its data channel count
    from the relay's port list (min(ports-1, 8)), so it gets one relay per
    channel count on its own port range."""

    def __init__(self, logdir):
        self.logdir = logdir
        self.procs = {}

    def relay_for(self, system, parallel, gso=False):
        env = {}
        if system.startswith("quic"):
            name = system if system in QUIC_PORT else "quic"
            # The relay follows the point's GSO setting like the two clients
            # (lab.set_offload says why), so a point with GSO has its own.
            key = (name, "gso" if gso else "nogso")
            port = QUIC_PORT[name] + (GSO_PORT_OFFSET if gso else 0)
            if name == "quic-reno":
                env.update(RENO_ENV)
            if not gso:
                env["QUIC_GO_DISABLE_GSO"] = "true"
            # No cap on QUIC connections per source either (S-8; croc v11 has
            # none): E5 opens 1 + 32 connections per peer, and a run killed at
            # its timeout leaves its connections at the relay until the idle
            # timeout, so the default cap could refuse the next run.
            argv = [BIN.get(name, BIN["quic"]), "--pass", RELAY_PASS, "relay", "--port", str(port),
                    "--tls-cert", os.path.join(WORK, "certs", "relay.pem"),
                    "--tls-key", os.path.join(WORK, "certs", "relay.key"),
                    "--source-join-limit", JOIN_LIMIT, "--room-join-limit", JOIN_LIMIT,
                    "--max-conns-per-source", "0"]
        else:
            if parallel > 8:
                raise ValueError("croc v11 opens at most 8 data channels")
            key = ("baseline", parallel)
            port = 9009 if parallel == 4 else 9100 + 20 * parallel
            ports = ",".join(str(port + i) for i in range(parallel + 1))
            argv = [BIN["baseline"], "--pass", RELAY_PASS, "relay", "--ports", ports,
                    "--source-join-limit", JOIN_LIMIT, "--room-join-limit", JOIN_LIMIT]
        proc = self.procs.get(key)
        if proc is None or proc.poll() is not None:
            log = open(os.path.join(self.logdir, f"relay-{key[0]}-{key[1]}.log"), "ab")
            proc = subprocess.Popen(lab.node_command("rly", argv, user=USER, env=env), cwd=WORK, stdin=subprocess.DEVNULL,
                                    stdout=log, stderr=subprocess.STDOUT)
            self.procs[key] = proc
            time.sleep(1.0)
            if proc.poll() is not None:
                raise RuntimeError(f"relay {key} exited at start; see {log.name}")
        return proc, port

    def stop(self):
        for proc in self.procs.values():
            if proc.poll() is None:
                proc.send_signal(signal.SIGTERM)
        for proc in self.procs.values():
            try:
                proc.wait(timeout=10)
            except subprocess.TimeoutExpired:
                proc.kill()
        self.procs = {}


def wait_exits(procs, deadline, grace):
    """Wait for every process of {name: Popen} and return {name: (returncode,
    rusage, exit time on raw_now's clock)}; (None, None, None) for one still
    running at the deadline. The wait sleeps in poll(2) on pidfds, so the exit
    times are exact and no CPU is spent meanwhile. A process that is alone at
    the deadline gets grace more seconds, counted from its peer's exit."""
    out = {name: (None, None, None) for name in procs}
    fds = {os.pidfd_open(proc.pid): name for name, proc in procs.items()}
    poller = select.poll()
    for fd in fds:
        poller.register(fd, select.POLLIN)
    try:
        while fds:
            left = deadline - time.monotonic()
            if left <= 0:
                break
            for fd, _ in poller.poll(left * 1000 + 1):
                at = raw_now()
                name = fds.pop(fd)
                poller.unregister(fd)
                os.close(fd)
                proc = procs[name]
                _, status, usage = os.wait4(proc.pid, 0)
                proc.returncode = os.waitstatus_to_exitcode(status)
                out[name] = (proc.returncode, usage, at)
                deadline = max(deadline, time.monotonic() + grace)
    finally:
        for fd in fds:
            os.close(fd)
    return out


def read_marks(path, series=None, clocks=None):
    """Milestones {name: [t_ns, ...]}; series lines go into `series` if a
    dict is given, and the clock names the lines carry into `clocks` if a
    set is given."""
    marks = {}
    if not os.path.exists(path):
        return marks
    with open(path) as f:
        for line in f:
            try:
                rec = json.loads(line)
            except json.JSONDecodeError:
                continue
            if clocks is not None:
                clocks.add(rec.get("clock", "realtime"))
            if "mark" in rec:
                marks.setdefault(rec["mark"], []).append(rec["t_ns"])
            elif "series" in rec and series is not None:
                series.setdefault(rec["series"], []).extend(rec["t_ns"])
    return marks


def raw_now():
    """CLOCK_MONOTONIC_RAW in seconds: the clock of the timing marks."""
    return time.clock_gettime(time.CLOCK_MONOTONIC_RAW)


def clock_sample():
    return (time.clock_gettime(time.CLOCK_MONOTONIC), raw_now(), time.time(), lab.host_offset_ms())


def host_cpu_sample():
    """The "cpu" line of /proc/stat: user, nice, system, idle, iowait, irq,
    softirq and steal, in clock ticks summed over all CPUs."""
    try:
        with open("/proc/stat") as f:
            fields = f.readline().split()
    except OSError:
        return None
    if len(fields) < 9 or fields[0] != "cpu":
        return None
    return [int(x) for x in fields[1:9]]


def host_cpu_delta(a, b):
    """How the host's CPUs were used during a run, in percent of the CPU time
    of all CPUs together: busy (user, nice, system, irq, softirq), iowait, and
    steal, the time the hypervisor gave to something else while a vCPU wanted
    to run. Where the nodes share the CPUs (lab.NODE_CPUS is None), busy near
    100 means the run was bound by CPU, not by the emulated link."""
    if a is None or b is None:
        return None
    d = [y - x for x, y in zip(a, b)]
    total = sum(d)
    if total <= 0:
        return None
    user, nice, system, idle, iowait, irq, softirq, steal = d

    def pct(v):
        return round(100.0 * v / total, 2)
    return {"busy_pct": pct(user + nice + system + irq + softirq), "iowait_pct": pct(iowait),
            "steal_pct": pct(steal), "cpu_seconds": round(total / os.sysconf("SC_CLK_TCK"), 2)}


def clock_check(before, after):
    """How the clocks behaved during a run. With lab.clock_hold() in force
    CLOCK_MONOTONIC runs at the raw rate (ratio 1 within 1e-3), the wall
    clock is not stepped (within 1 ms) and stays within HOST_OFFSET_MAX_MS
    of the host clock. Anything else means a time-sync agent was active, or
    the VM was paused, and the emulated link ran on a distorted clock."""
    (m0, r0, w0, h0), (m1, r1, w1, h1) = before, after
    ratio = (m1 - m0) / (r1 - r0) if r1 > r0 else None
    step_ms = ((w1 - w0) - (m1 - m0)) * 1000
    host_ok = all(h is None or abs(h) <= HOST_OFFSET_MAX_MS for h in (h0, h1))
    return {"monotonic_over_raw": round(ratio, 6) if ratio is not None else None,
            "realtime_step_ms": round(step_ms, 3), "host_offset_ms": [h0, h1],
            "ok": ratio is not None and abs(ratio - 1) <= 1e-3 and abs(step_ms) <= 1.0 and host_ok}


def restore_holds():
    """Before a run: put back the writeback hold if something undid it, and
    if the clock has moved more than 2 ms away from the host clock (the VM
    was paused), wait until it has settled again. Returns what was done, or
    None when both holds were in force."""
    done = {}
    writeback = lab.writeback_check()
    if not writeback["ok"]:
        done["writeback_found"] = writeback
        done["writeback_after"] = lab.writeback_reapply()
    offset = lab.host_offset_ms()
    if offset is not None and abs(offset) > 2.0:
        done["host_offset_ms"] = offset
        done["clock_settle"] = lab.clock_settle()
    if done:
        done["at"] = datetime.datetime.now(datetime.timezone.utc).isoformat(timespec="seconds")
    return done or None


def user_lingers(user):
    """Whether systemd-logind keeps user's files in /dev/shm after the user's
    last login session ends: True when the user lingers (loginctl
    enable-linger), None when logind does not run on this host."""
    if not os.path.isdir("/run/systemd/users"):
        return None
    return os.path.exists(os.path.join("/var/lib/systemd/linger", user))


def disturbed(res):
    """The host-side reasons why a run does not measure its nominal point;
    empty when there are none: the clock was disturbed ("clock"), the
    writeback hold was gone ("writeback"), or the run moved its data but one
    side's timing marks are missing ("timing"), which happens when the host
    deletes the marks file under RUN_TMP (module docstring, "Host
    events")."""
    reasons = [name for name in ("clock", "writeback") if not (res.get(name) or {}).get("ok", True)]
    if res.get("success") and not (res.get("marks_sender") and res.get("marks_receiver")):
        reasons.append("timing")
    return reasons


def is_measured(r):
    return not r.get("warmup") and not r.get("profile")


def pending_replacements(runs):
    """Plan entries that repeat the disturbed measured runs of a batch which
    have not been repeated yet (a repetition that is itself disturbed is
    repeated in turn)."""
    repeated = {r.get("replaces") for r in runs if r.get("replaces") is not None}
    return [{"system": r["system"], "point": r["point"], "warmup": False, "rep": r.get("rep"),
             "replaces": r["order"]}
            for r in runs if is_measured(r) and disturbed(r) and r["order"] not in repeated]


def chunk_waits(times_ns):
    """H4: gaps between consecutive chunk completions at the receiver."""
    t = sorted(times_ns)
    gaps = sorted((b - a) / 1e6 for a, b in zip(t, t[1:]))
    if not gaps:
        return {"chunks": len(t)}

    def q(p):
        pos = (len(gaps) - 1) * p
        lo, hi = math.floor(pos), math.ceil(pos)
        return gaps[lo] + (gaps[hi] - gaps[lo]) * (pos - lo)
    return {"chunks": len(t), "gaps": len(gaps), "p50_ms": round(q(0.5), 4), "p95_ms": round(q(0.95), 4),
            "p99_ms": round(q(0.99), 4), "max_ms": round(gaps[-1], 4), "mean_ms": round(sum(gaps) / len(gaps), 4)}


def relay_net_dev(pid):
    """Bytes and packets on the relay's two interfaces (the relay's network
    namespace, read through its /proc entry: no process is spawned)."""
    out = {}
    try:
        with open(f"/proc/{pid}/net/dev") as f:
            for line in f.readlines()[2:]:
                name, data = line.split(":", 1)
                name = name.strip()
                if name in ("va-rly", "vb-rly"):
                    v = [int(x) for x in data.split()]
                    out[name] = {"rx_bytes": v[0], "rx_packets": v[1], "tx_bytes": v[8], "tx_packets": v[9]}
    except (OSError, ValueError, IndexError):
        return {}
    return out


def net_delta(before, after):
    if not before or not after:
        return None
    out = {}
    for ifname in before:
        if ifname in after:
            out[ifname] = {k: after[ifname][k] - before[ifname][k] for k in before[ifname]}
    return out


def leg2_netem():
    """netem counters on the shaped direction (relay -> receiver)."""
    ns, ifname = lab.EGRESS["rly->rcv"]
    try:
        return lab.parse_netem_counters(lab.run(lab.nsexec(ns, ["tc", "-s", "qdisc", "show", "dev", ifname]),
                                                check=False, timeout=10))
    except Exception:  # noqa: BLE001 - a missing counter must not fail a run
        return {}


def wait_for_mark(path, mark, timeout):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        if mark in read_marks(path):
            return True
        time.sleep(0.01)
    return False


def code_phrase(rng):
    words = ["".join(rng.choice(string.ascii_lowercase) for _ in range(6)) for _ in range(3)]
    return f"{rng.randrange(1000, 9999)}-" + "-".join(words)


# --------------------------------------------------------------------------
# Plan and estimate


def load_config(exp):
    with open(os.path.join(CONFIGS, f"{exp}.json")) as f:
        return json.load(f)


def config_hash(cfg):
    """sha256 of the experiment definition (the plan estimate excluded: it is
    rewritten before every batch)."""
    body = {k: v for k, v in cfg.items() if k != "estimate"}
    return hashlib.sha256(json.dumps(body, sort_keys=True).encode()).hexdigest()


def cells(cfg):
    """[(system, point)] with defaults filled in."""
    out = []
    for point in cfg["points"]:
        p = dict(cfg["defaults"])
        p.update(point)
        for system in p.get("systems", cfg["systems"]):
            if system == "baseline" and int(p["parallel"]) > 8:
                continue  # croc v11 cannot open more than 8 data channels
            out.append((system, p))
    return out


def point_key(p):
    keys = ("workload", "rtt_ms", "loss_pct", "rate_mbit", "parallel", "chunk_size", "offload", "gso", "label")
    return json.dumps({k: p.get(k) for k in keys}, sort_keys=True)


def mathis_bytes_per_s(rtt_ms, loss_pct, flows):
    """Upper estimate for loss-limited TCP-like throughput (Mathis et al.)."""
    if loss_pct <= 0:
        return float("inf")
    mss = 1448
    return flows * (mss / (max(rtt_ms, 1) / 1000.0)) * (1.22 / math.sqrt(loss_pct / 100.0))


# Where the nodes share the CPUs (lab.NODE_CPUS is None; the AWS lab host has
# one core for all three), a fast link is limited by CPU, not by its rate.
# The expected time of a run, and so its timeout (3x), then assumes at most
# SHARED_CPU_MBIT. This sets only the timeout, not what is measured.
SHARED_CPU_MBIT = float(os.environ.get("BENCH_SHARED_CPU_MBIT", "100"))


def expected_seconds(system, p, total_bytes, nfiles):
    rtt = float(p["rtt_ms"])
    rate = float(p["rate_mbit"]) * 1e6 / 8 * 0.92
    if lab.NODE_CPUS is None:
        rate = min(rate, SHARED_CPU_MBIT * 1e6 / 8)
    flows = int(p["parallel"])
    rate = min(rate, mathis_bytes_per_s(rtt, float(p["loss_pct"]), flows))
    setup = 1.0 + 30 * rtt / 1000.0
    per_file = nfiles * 4 * rtt / 1000.0
    return setup + per_file + total_bytes / rate + 2.0  # + hashing and process start


def plan(cfg):
    rng = random.Random(cfg["seed"])
    runs = []
    for system, p in cells(cfg):
        n_runs = int(p.get("runs", cfg["runs"]))
        n_warm = int(p.get("warmups", cfg["warmups"]))
        for i in range(n_warm):
            runs.append({"system": system, "point": p, "warmup": True, "rep": i})
        for i in range(n_runs):
            runs.append({"system": system, "point": p, "warmup": False, "rep": i})
        # CPU-profiled runs (E7) come after every timed run and are never
        # part of the statistics: profiling costs CPU.
        for i in range(int(p.get("profile_runs", cfg.get("profile_runs", 0)))):
            runs.append({"system": system, "point": p, "warmup": False, "profile": True, "rep": i})
    warm = [r for r in runs if r["warmup"]]
    measured = [r for r in runs if not r["warmup"] and not r.get("profile")]
    profiled = [r for r in runs if r.get("profile")]
    rng.shuffle(warm)
    rng.shuffle(measured)
    order = warm + measured + profiled
    for i, r in enumerate(order):
        r["order"] = i
    return order


def estimate(cfg, order):
    total = 0.0
    per_cell = {}
    for r in order:
        files = workload_files(r["point"]["workload"], cfg["seed"])
        size = sum(s for _, s in files)
        t = expected_seconds(r["system"], r["point"], size, len(files)) + 1.5
        total += t
        key = f'{r["system"]} {r["point"].get("label") or r["point"]["workload"]}'
        per_cell[key] = per_cell.get(key, 0) + t
    points = {point_key(r["point"]) for r in order}
    total += 25 * len(points)  # verification (ping + 2x iperf3) per point
    return {"runs": len(order), "operating_points": len(points), "seconds": round(total),
            "hours": round(total / 3600, 2), "per_cell_seconds": {k: round(v) for k, v in sorted(per_cell.items())},
            "written": datetime.datetime.now(datetime.timezone.utc).isoformat(timespec="seconds")}


# --------------------------------------------------------------------------
# One run


def run_one(cfg, run, relays, batch_dir, rng):
    p = run["point"]
    system = run["system"]
    send_path, manifest, total_bytes = ensure_dataset(p["workload"], cfg["seed"])
    nfiles = len(manifest)
    expected = expected_seconds(system, p, total_bytes, nfiles)
    timeout = max(3 * expected, 30.0)
    parallel = int(p["parallel"])
    relay_proc, port = relays.relay_for(system, parallel, bool(p.get("gso", False)))

    recv_dir = os.path.join(WORK, "recv")
    shutil.rmtree(recv_dir, ignore_errors=True)
    os.makedirs(recv_dir)
    shutil.chown(recv_dir, USER, USER)
    tmp = RUN_TMP
    shutil.rmtree(tmp, ignore_errors=True)
    os.makedirs(tmp)
    shutil.chown(tmp, USER, USER)
    # After the previous run's files are gone: every run starts with an empty
    # page cache, and the VM gives the memory back to Windows (lab.py).
    page_cache = lab.drop_page_cache()
    t_snd, t_rcv = os.path.join(tmp, "t-snd.jsonl"), os.path.join(tmp, "t-rcv.jsonl")

    code = code_phrase(rng)
    common = ["--pass", RELAY_PASS, "--pake", "auto"] + ([] if compressible(p["workload"]) else ["--no-compress"])
    extra_env = {}
    if system.startswith("quic"):
        trust = ["--ca-cert", os.path.join(WORK, "certs", "ca.pem")]
        send_flags = ["--hash", "xxhash"]
        global_flags = trust + ["--streams", str(parallel)]
        if p.get("chunk_size"):
            global_flags += ["--chunk-size", str(int(p["chunk_size"]))]
        if system == "quic-conns":
            global_flags += ["--experiment-conn-per-stream"]
        if system == "quic-reno":
            extra_env.update(RENO_ENV)
        if not p.get("gso", False):
            extra_env["QUIC_GO_DISABLE_GSO"] = "true"
    else:
        global_flags = []
        send_flags = ["--no-local", "--transport", "relay", "--hash", "xxhash"]
    binary = BIN.get(system, BIN["quic"])  # quic-reno and quic-conns are modes of the quic build
    rcv_cmd = [binary,
               "--relay", f"{lab.RELAY_IP['rcv']}:{port}"] + common + global_flags + \
              ["--yes", "--overwrite", "--out", recv_dir]
    snd_cmd = [binary,
               "--relay", f"{lab.RELAY_IP['snd']}:{port}"] + common + global_flags + \
              ["send"] + send_flags + [send_path]

    logs = {n: open(os.path.join(tmp, f"{n}.log"), "wb") for n in ("snd", "rcv")}
    env_rcv = dict(extra_env, CROC_SECRET=code, CROC_BENCH_TIMING=t_rcv, HOME=f"/home/{USER}")
    env_snd = dict(extra_env, CROC_SECRET=code, CROC_BENCH_TIMING=t_snd, HOME=f"/home/{USER}")
    profile = bool(run.get("profile"))
    if profile:
        env_snd["CROC_CPUPROFILE"] = os.path.join(tmp, "cpu-snd.pprof")
        env_rcv["CROC_CPUPROFILE"] = os.path.join(tmp, "cpu-rcv.pprof")
    result = {"exp": cfg["id"], "config_hash": config_hash(cfg), "seed": cfg["seed"], "system": system,
              "warmup": run["warmup"], "profile": profile, "rep": run["rep"],
              "order": run["order"], "point": p, "point_key": point_key(p), "bytes": total_bytes,
              "files": nfiles, "expected_s": round(expected, 2), "timeout_s": round(timeout, 1),
              "page_cache_drop": page_cache,
              "started": datetime.datetime.now(datetime.timezone.utc).isoformat(timespec="milliseconds")}

    relay_cpu0 = read_proc_cpu(relay_proc.pid)
    reset_proc_hwm(relay_proc.pid)
    net0, netem0 = relay_net_dev(relay_proc.pid), leg2_netem()
    host0 = host_cpu_sample()
    clock0 = clock_sample()
    wall0 = raw_now()
    launched = {}

    def launch(side):
        command, env = (rcv_cmd, env_rcv) if side == "rcv" else (snd_cmd, env_snd)
        launched[side] = raw_now()
        proc = subprocess.Popen(lab.node_command(side, command, user=USER, env=env), cwd=tmp,
                                stdin=subprocess.DEVNULL, stdout=logs[side], stderr=subprocess.STDOUT)
        ACTIVE.add(proc)
        return proc

    second = "rcv" if p.get("first") == "snd" else "snd"
    if second == "snd":
        rcv = launch("rcv")
        ready = wait_for_mark(t_rcv, "relay-control-ready", 15)
        snd = launch("snd")
    else:
        snd = launch("snd")
        ready = wait_for_mark(t_snd, "transport-connected", 15)
        time.sleep(SETTLE_S + 4 * p["rtt_ms"] / 1000.0)
        rcv = launch("rcv")
    snd0 = launched["snd"]
    deadline = time.monotonic() + timeout
    exits = wait_exits({"snd": snd, "rcv": rcv}, deadline, 10)
    (snd_rc, snd_ru, snd_exit), (rcv_rc, rcv_ru, rcv_exit) = exits["snd"], exits["rcv"]
    snd_wall = (snd_exit or raw_now()) - snd0
    wall = max(snd_exit or raw_now(), rcv_exit or raw_now()) - wall0
    clock1 = clock_sample()
    host1 = host_cpu_sample()
    timed_out = snd_rc is None or rcv_rc is None
    for proc in (snd, rcv):
        if proc.returncode is None:
            proc.kill()
            try:
                os.waitpid(proc.pid, 0)
            except ChildProcessError:
                pass
    ACTIVE.discard(snd)
    ACTIVE.discard(rcv)
    for f in logs.values():
        f.close()
    relay_cpu1 = read_proc_cpu(relay_proc.pid)
    net1, netem1 = relay_net_dev(relay_proc.pid), leg2_netem()

    ok_files, why = (False, "not checked")
    if not timed_out and snd_rc == 0 and rcv_rc == 0:
        ok_files, why = check_received(send_path, manifest, recv_dir)
    series, clocks = {}, set()
    ms, mr = read_marks(t_snd, clocks=clocks), read_marks(t_rcv, series, clocks)
    result.update({
        "receiver_waited": ready,
        "came_second": second,
        "wall_s": round(wall, 3),
        "sender_wall_s": round(snd_wall, 3),
        "sender_rc": snd_rc, "receiver_rc": rcv_rc, "timed_out": timed_out,
        "files_ok": ok_files, "check": why,
        "success": (not timed_out) and snd_rc == 0 and rcv_rc == 0 and ok_files,
        "cpu_s": {
            "sender": round(snd_ru.ru_utime + snd_ru.ru_stime, 4) if snd_ru else None,
            "receiver": round(rcv_ru.ru_utime + rcv_ru.ru_stime, 4) if rcv_ru else None,
            "relay": round(relay_cpu1 - relay_cpu0, 4) if relay_cpu0 is not None and relay_cpu1 is not None else None,
        },
        "peak_rss_kib": {
            "sender": snd_ru.ru_maxrss if snd_ru else None,
            "receiver": rcv_ru.ru_maxrss if rcv_ru else None,
            "relay": read_proc_hwm_kib(relay_proc.pid),
        },
        "marks_sender": {k: v for k, v in ms.items()},
        "marks_receiver": {k: v for k, v in mr.items()},
        "net_relay": net_delta(net0, net1),
        "netem_leg2": ({"packets": netem1["packets"] - netem0["packets"],
                        "dropped": netem1["dropped"] - netem0["dropped"]} if netem0 and netem1 else None),
        "chunk_wait": chunk_waits(series.get("chunk-done", [])),
        "clock": dict(clock_check(clock0, clock1), marks=sorted(clocks)),
        "writeback": lab.writeback_check(),
        "host_cpu": host_cpu_delta(host0, host1),
    })
    if not result["success"]:
        result["error"] = ("timeout" if timed_out else
                           f"exit sender={snd_rc} receiver={rcv_rc}" if snd_rc != 0 or rcv_rc != 0 else f"check: {why}")
    if cfg.get("keep_series") and series.get("chunk-done"):
        sdir = os.path.join(batch_dir, "series")
        os.makedirs(sdir, exist_ok=True)
        t = sorted(series["chunk-done"])
        with gzip.open(os.path.join(sdir, f"run{run['order']:04d}-{system}.json.gz"), "wt") as f:
            json.dump({"series": "chunk-done", "t0_ns": t[0], "deltas_ns": [b - a for a, b in zip(t, t[1:])]}, f)
        result["series_file"] = f"series/run{run['order']:04d}-{system}.json.gz"
    result["metrics"] = metrics(ms, mr, total_bytes, snd_exit, rcv_exit, second, launched[second])
    if profile:
        prof_dir = os.path.join(batch_dir, "profiles")
        os.makedirs(prof_dir, exist_ok=True)
        result["profiles"] = []
        for side in ("snd", "rcv"):
            src = os.path.join(tmp, f"cpu-{side}.pprof")
            if os.path.exists(src):
                name = f"{p.get('label') or 'point'}-{system}-rep{run['rep']}-{side}.pprof"
                shutil.copy(src, os.path.join(prof_dir, name))
                result["profiles"].append(os.path.join("profiles", name))
    if not result["success"]:
        keep = os.path.join(batch_dir, "failed", f"run{run['order']:04d}-{system}")
        os.makedirs(keep, exist_ok=True)
        for name in ("snd.log", "rcv.log", "t-snd.jsonl", "t-rcv.jsonl"):
            src = os.path.join(tmp, name)
            if os.path.exists(src):
                shutil.copy(src, keep)
    return result


def metrics(ms, mr, total_bytes, snd_exit=None, rcv_exit=None, second="snd", launched=None):
    """Metrics of one run from the marks (ns) of sender and receiver and the
    exit times (s) of both processes, all on CLOCK_MONOTONIC_RAW. second names
    the party that came last: T0 to T3 are its marks, and launched is the time
    (s) at which its command started."""
    def first(m, k):
        return m[k][0] if k in m else None

    def last(m, k):
        return m[k][-1] if k in m else None

    m0 = mr if second == "rcv" else ms
    t0 = first(m0, "dial-start")
    t1 = first(m0, "transport-connected")
    t1d = first(m0, "transport-dial-start")
    t2 = first(m0, "peer-first-message")
    t3 = first(m0, "peer-pake-complete")
    t4 = first(mr, "first-data-frame-received")
    t4_send = first(ms, "first-data-send")
    t4_chunk = first(mr, "first-decrypted-data-byte")
    t6 = last(mr, "transfer-verified")
    # Bundled transfers of small files write through the bundle path, which
    # has no last-byte mark: their data phase ends at verification.
    t5 = last(mr, "last-byte-written") or t6

    def ms_between(a, b):
        return round((b - a) / 1e6, 3) if a is not None and b is not None else None

    out = {
        "t4_mark": "first-data-frame-received" if t4 is not None else None,
        "t5_mark": "last-byte-written" if "last-byte-written" in mr else "transfer-verified",
        "t_transport_handshake_ms": ms_between(t1d, t1),
        "t_paired_ms": ms_between(t0, t2),
        "t_setup_ms": ms_between(t0, t3),
        "t_transport_ms": ms_between(t0, t1),
        "t_pake_ms": ms_between(t2, t3),
        "t_first_byte_ms": ms_between(t0, t4),
        "t_first_send_ms": ms_between(t0, t4_send),
        "t_first_chunk_ms": ms_between(t0, t4_chunk),
        "t_data_ms": ms_between(t4, t5),
        "t_total_ms": ms_between(t0, t6),
        # What the user waits for: each command returning to the prompt.
        "t_sender_exit_ms": ms_between(t0, snd_exit * 1e9) if snd_exit else None,
        "t_receiver_exit_ms": ms_between(t0, rcv_exit * 1e9) if rcv_exit else None,
        # The same from the start of the command that came second, whatever
        # that build does before it dials.
        "t_command_ms": ms_between(launched * 1e9, t6) if launched else None,
        "t_command_exit_ms": (ms_between(launched * 1e9, max(snd_exit, rcv_exit) * 1e9)
                              if launched and snd_exit and rcv_exit else None),
    }
    if out["t_data_ms"]:
        out["goodput_data_mbit"] = round(total_bytes * 8 / (out["t_data_ms"] / 1000) / 1e6, 3)
    if out["t_total_ms"]:
        out["goodput_total_mbit"] = round(total_bytes * 8 / (out["t_total_ms"] / 1000) / 1e6, 3)
    return out


# --------------------------------------------------------------------------


def binary_info():
    info = {}
    for name, path in BIN.items():
        info[name] = {"path": path, "sha256": file_digest(path) if os.path.exists(path) else None}
    for name, repo in (("quic", REPO), ("baseline", os.path.join(os.path.dirname(REPO), "croc-v11.7.2"))):
        try:
            rev = subprocess.run(["git", "-C", repo, "describe", "--always", "--dirty"],
                                 capture_output=True, text=True, timeout=30).stdout.strip()
        except (OSError, subprocess.TimeoutExpired):
            rev = ""
        info[name]["git"] = rev
    return info


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--exp", help="experiment id: benchmark/configs/<EXP>.json")
    parser.add_argument("--plan", action="store_true", help="print the plan and estimate, run nothing")
    parser.add_argument("--max-hours", type=float, default=None,
                        help="stop starting new runs after this long (the batch stays usable)")
    parser.add_argument("--resume", action="store_true",
                        help="continue the newest batch of this experiment if the same binaries and "
                             "configuration made it; do nothing if it is complete")
    parser.add_argument("--csv", metavar="BATCH_DIR", help="only (re)write runs.csv of a batch, then exit")
    args = parser.parse_args()
    if args.csv:
        export_csv(args.csv)
        return
    if not args.exp:
        parser.error("--exp is required")
    # SIGTERM (e.g. from timeout) unwinds like an exception, so that the
    # finally blocks stop the relays and any sender or receiver.
    signal.signal(signal.SIGTERM, lambda *_: sys.exit(143))

    cfg = load_config(args.exp)
    order = plan(cfg)
    est = estimate(cfg, order)
    cfg["estimate"] = est
    with open(os.path.join(CONFIGS, f"{args.exp}.json"), "w") as f:
        json.dump(cfg, f, indent=2)
        f.write("\n")
    print(f"{args.exp}: {est['runs']} runs over {est['operating_points']} points, "
          f"estimated {est['hours']} h", flush=True)
    if args.plan:
        for k, v in est["per_cell_seconds"].items():
            print(f"  {v:7d} s  {k}")
        return

    if os.geteuid() != 0:
        sys.exit("run as root (network namespaces, tc, systemd-run)")
    linger = user_lingers(USER)
    if linger is False:
        print(f"warning: {USER} does not linger, so systemd-logind deletes the timing marks in {RUN_TMP} "
              f"whenever {USER}'s last login session ends (the run is then repeated); "
              f"run: loginctl enable-linger {USER}", file=sys.stderr, flush=True)
    if not lab.clock_state()["held"]:
        atexit.register(lab.clock_release)
    clock_hold = lab.clock_hold()
    if not os.path.exists(lab.WRITEBACK_STATE_FILE):
        atexit.register(lab.writeback_release)
    writeback_hold = lab.writeback_hold()
    binaries = binary_info()
    chash = config_hash(cfg)
    batch_dir, done_orders, meta, prior = None, set(), None, []
    # Repetitions of disturbed runs (module docstring, "Host events").
    repl = {"max": math.ceil(REPLACEMENT_SHARE * sum(1 for r in order if is_measured(r))), "used": 0,
            "next": REPLACEMENT_BASE}
    if args.resume:
        batch_dir, done_orders, meta, prior = find_resumable(args.exp, binaries, chash)
        repl["used"] = sum(1 for r in prior if r.get("replaces") is not None)
        repl["next"] = max([r["order"] for r in prior if r.get("order", -1) >= REPLACEMENT_BASE],
                           default=REPLACEMENT_BASE - 1) + 1
        if (batch_dir and done_orders >= {r["order"] for r in order}
                and (not pending_replacements(prior) or repl["used"] >= repl["max"])):
            print(f"{args.exp}: batch {os.path.basename(batch_dir)} is complete; nothing to do", flush=True)
            return
    resumed = batch_dir is not None
    if resumed:
        stamp = os.path.basename(batch_dir)
        print(f"{args.exp}: resuming batch {stamp}: {sum(1 for o in done_orders if o < REPLACEMENT_BASE)} of "
              f"{len(order)} runs done, {len(pending_replacements(prior))} disturbed runs to repeat", flush=True)
    else:
        stamp = datetime.datetime.now().strftime("%Y%m%d-%H%M%S")
        batch_dir = os.path.join(RAW, args.exp, stamp)
        os.makedirs(batch_dir, exist_ok=True)
    os.makedirs(os.path.join(WORK, "certs"), exist_ok=True)
    if not os.path.exists(os.path.join(WORK, "certs", "relay.pem")):
        subprocess.run(["bash", os.path.join(HERE, "devca.sh"), os.path.join(WORK, "certs"), USER], check=True)

    # Datasets first, so that generating them never overlaps a run.
    for p in {point_key(r["point"]): r["point"] for r in order}.values():
        ensure_dataset(p["workload"], cfg["seed"])

    offload = bool(cfg["defaults"].get("offload", False))
    lab.up(offload=offload)
    if resumed:
        segment = {"at": datetime.datetime.now(datetime.timezone.utc).isoformat(timespec="seconds"),
                   "runs_done_before": len(done_orders), "environment": lab.environment(),
                   "clock_hold": clock_hold, "writeback_hold": writeback_hold,
                   "bench_user_linger": linger, "verification": {}}
        meta.setdefault("resumed", []).append(segment)
        verification = segment["verification"]
    else:
        meta = {"config": cfg, "config_hash": chash, "batch": stamp, "environment": lab.environment(),
                "clock_hold": clock_hold, "writeback_hold": writeback_hold, "bench_user_linger": linger,
                "binaries": binaries, "order_seed": cfg["seed"], "verification": {}}
        verification = meta["verification"]
    current = None
    quarters = {}
    for r in order:
        p = r["point"]
        key = point_key(p)
        if key in verification:
            continue
        lab.set_offload(bool(p.get("offload", offload)))
        cal = lab.calibrate(float(p["rtt_ms"]), float(p["loss_pct"]), float(p["rate_mbit"]))
        quarters[key] = cal["quarter_ms"]
        verification[key] = lab.verify(float(p["rtt_ms"]), float(p["loss_pct"]), float(p["rate_mbit"]))
        v = verification[key]
        v["calibration"] = cal
        udp = v.get("iperf3_udp", {})
        print(f"  verify {key}: per-hop delay {cal['quarter_ms']:.4f} ms, rtt {v.get('rtt_measured_ms')} ms "
              f"({v.get('rtt_error_pct')}%), tcp {v.get('iperf3_tcp', {}).get('received_mbit')} Mbit/s, "
              f"udp loss {udp.get('lost_percent')}% (netem {udp.get('netem', {}).get('drop_pct')}%)", flush=True)
    with open(os.path.join(batch_dir, "batch.json"), "w") as f:
        json.dump(meta, f, indent=1)

    todo = [r for r in order if r["order"] not in done_orders]

    def add_replacement(entry):
        """Queue entry (a disturbed run's plan entry) once more, within the cap."""
        if repl["used"] >= repl["max"]:
            print(f"  replacement cap of {repl['max']} reached: run {entry['replaces']} is not repeated", flush=True)
            return None
        entry = dict(entry, order=repl["next"])
        repl["next"] += 1
        repl["used"] += 1
        todo.append(entry)
        return entry["order"]

    for entry in pending_replacements(prior):
        add_replacement(entry)
    if resumed:
        # The page cache and the relays are cold again: one unrecorded-in-
        # statistics warm-up per system before the plan continues.
        extra, seen_systems = [], set()
        for r in todo:
            if r["system"] not in seen_systems:
                seen_systems.add(r["system"])
                # Built from a queued repetition, the warm-up must not carry
                # its "replaces": only the measured repetition answers it.
                base = {k: v for k, v in r.items() if k != "replaces"}
                extra.append(dict(base, warmup=True, resume_warmup=True,
                                  order=-len(meta["resumed"]) * 1000 - len(extra)))
        todo = extra + todo

    relays = Relays(batch_dir)
    rng = random.Random(f"{cfg['seed']}:codes:{len(done_orders)}")
    started = time.monotonic()
    out_path = os.path.join(batch_dir, "runs.jsonl")
    done = sum(1 for o in done_orders if o < REPLACEMENT_BASE)
    try:
        with open(out_path, "a") as out:
            i = 0
            while i < len(todo):  # add_replacement may extend todo
                r = todo[i]
                i += 1
                if args.max_hours and time.monotonic() - started > args.max_hours * 3600:
                    print("max-hours reached; stopping", flush=True)
                    break
                p = r["point"]
                key = point_key(p)
                if key != current:
                    lab.set_offload(bool(p.get("offload", offload)))
                    lab.shape(float(p["rtt_ms"]), float(p["loss_pct"]), float(p["rate_mbit"]), quarters[key])
                    current = key
                restored = restore_holds()
                if restored:
                    meta.setdefault("holds_restored", []).append(dict(restored, before_order=r["order"]))
                    print(f"  holds restored before run {r['order']}: "
                          f"{', '.join(k for k in ('writeback_found', 'host_offset_ms') if k in restored)}", flush=True)
                res = run_one(cfg, r, relays, batch_dir, rng)
                if r.get("resume_warmup"):
                    res["resume_warmup"] = True
                if r.get("replaces") is not None:
                    res["replaces"] = r["replaces"]
                if restored:
                    res["holds_restored"] = restored
                out.write(json.dumps(res) + "\n")
                out.flush()
                if 0 <= r["order"] < REPLACEMENT_BASE:
                    done += 1
                flags = disturbed(res) if is_measured(r) else []
                again = add_replacement({"system": r["system"], "point": p, "warmup": False, "rep": r.get("rep"),
                                         "replaces": r["order"]}) if flags else None
                m = res["metrics"]
                kind = "warm" if r["warmup"] else ("prof" if r.get("profile") else "run ")
                note = ""
                if r.get("replaces") is not None:
                    note += f" (repeats run {r['replaces']})"
                if flags:
                    note += f" DISTURBED: {'+'.join(flags)}" + (f", repeated as run {again}" if again else "")
                print(f"[{done}/{len(order)}] {res['system']:10s} {p.get('label') or p['workload']:>14s} "
                      f"{kind} ok={res['success']} "
                      f"setup={m.get('t_setup_ms')} total={m.get('t_total_ms')} "
                      f"goodput={m.get('goodput_data_mbit')}{note}", flush=True)
    finally:
        for proc in list(ACTIVE):
            if proc.returncode is None:
                proc.kill()
        relays.stop()
        meta["finished"] = datetime.datetime.now(datetime.timezone.utc).isoformat(timespec="seconds")
        meta["completed_runs"] = done
        meta["planned_runs"] = len(order)
        meta["replacement_runs"] = {"queued": repl["used"], "cap": repl["max"]}
        meta["qdisc_after"] = lab.qdisc_stats()
        with open(os.path.join(batch_dir, "batch.json"), "w") as f:
            json.dump(meta, f, indent=1)
        try:
            export_csv(batch_dir)
        except Exception as e:  # noqa: BLE001 - the JSONL stays the raw record
            print(f"csv export failed: {e}", flush=True)
        subprocess.run(["chown", "-R", f"{USER}:{USER}", batch_dir], check=False)
    print(f"wrote {out_path}")


def load_runs_file(path):
    """Valid lines of a runs.jsonl; a line cut short by an interruption is
    dropped (that run is simply run again on --resume)."""
    runs = []
    if os.path.exists(path):
        with open(path) as f:
            for line in f:
                try:
                    runs.append(json.loads(line))
                except json.JSONDecodeError:
                    continue
    return runs


def find_resumable(exp, binaries, chash):
    """(batch_dir, done orders, meta, runs) of the newest batch of exp, if it
    was made by the same binaries and configuration; otherwise
    (None, set(), None, [])."""
    dirs = sorted(d for d in glob.glob(os.path.join(RAW, exp, "*")) if os.path.isdir(d))
    if not dirs:
        return None, set(), None, []
    d = dirs[-1]
    try:
        with open(os.path.join(d, "batch.json")) as f:
            meta = json.load(f)
    except (OSError, json.JSONDecodeError):
        return None, set(), None, []
    old = meta.get("binaries") or {}
    if meta.get("config_hash") != chash or any(
            (old.get(k) or {}).get("sha256") != v.get("sha256") for k, v in binaries.items()):
        print(f"{exp}: newest batch {os.path.basename(d)} differs in binaries or configuration; starting a new one",
              flush=True)
        return None, set(), None, []
    path = os.path.join(d, "runs.jsonl")
    runs = load_runs_file(path)
    with open(path + ".tmp", "w") as f:  # drop a line cut short by the interruption
        for r in runs:
            f.write(json.dumps(r) + "\n")
    os.replace(path + ".tmp", path)
    return d, {r["order"] for r in runs if r.get("order", -1) >= 0}, meta, runs


CSV_FIELDS = ["exp_id", "system", "config_hash", "run_idx", "seed", "warmup", "profile", "label", "workload",
              "rtt_ms", "loss_pct", "rate_mbit", "parallel", "chunk_size", "offload", "gso", "bytes", "files",
              "success", "error", "t0_ns", "t1_ms", "t2_ms", "t3_ms", "t4_ms", "t5_ms", "t6_ms",
              "t_setup_ms", "t_data_ms", "t_total_ms", "goodput_data_mbit", "sender_wall_s",
              "came_second", "t_sender_exit_ms", "t_receiver_exit_ms", "t_command_ms", "t_command_exit_ms",
              "cpu_sender_s", "cpu_receiver_s", "cpu_relay_s", "rss_sender_kib", "rss_receiver_kib",
              "rss_relay_kib", "wire_bytes_relay", "netem_dropped", "chunk_wait_p95_ms",
              "clock", "clock_ok", "clock_monotonic_over_raw", "clock_realtime_step_ms"]


def export_csv(batch_dir):
    """runs.csv next to runs.jsonl: one row per run with the spec's columns
    (exp_id, system, config_hash, run_idx, seed, T0-T6, bytes, CPU, peak RAM,
    success, error). T1-T6 are milliseconds after T0; T0 is in nanoseconds of
    the clock named in "clock" (monotonic_raw, or realtime in batches made
    before the marks moved to CLOCK_MONOTONIC_RAW). T0-T3 are the marks of the
    party that came second ("came_second", the sender unless the point says
    otherwise)."""
    runs = load_runs_file(os.path.join(batch_dir, "runs.jsonl"))
    with open(os.path.join(batch_dir, "runs.csv"), "w", newline="") as f:
        w = csv.DictWriter(f, fieldnames=CSV_FIELDS)
        w.writeheader()
        for r in runs:
            ms, mr = r.get("marks_sender") or {}, r.get("marks_receiver") or {}
            m0 = mr if r.get("came_second") == "rcv" else ms
            t0 = (m0.get("dial-start") or [None])[0]
            marks = [(m0, "transport-connected", 0), (m0, "peer-first-message", 0), (m0, "peer-pake-complete", 0),
                     (mr, "first-data-frame-received", 0), (mr, "last-byte-written", -1),
                     (mr, "transfer-verified", -1)]
            rel = []
            for src, name, idx in marks:
                v = (src.get(name) or [None])[idx]
                rel.append(round((v - t0) / 1e6, 3) if v is not None and t0 is not None else None)
            if rel[4] is None:
                rel[4] = rel[5]  # bundled small files: no per-file last-byte mark
            p, m = r.get("point") or {}, r.get("metrics") or {}
            cpu, rss = r.get("cpu_s") or {}, r.get("peak_rss_kib") or {}
            net = r.get("net_relay") or {}
            wire = sum(v.get("rx_bytes", 0) + v.get("tx_bytes", 0) for v in net.values()) if net else None
            row = {"exp_id": r.get("exp"), "system": r.get("system"), "config_hash": r.get("config_hash"),
                   "run_idx": r.get("order"), "seed": r.get("seed"), "warmup": r.get("warmup"),
                   "profile": r.get("profile"), "label": p.get("label"), "bytes": r.get("bytes"),
                   "files": r.get("files"), "success": r.get("success"), "error": r.get("error"),
                   "t0_ns": t0, "t_setup_ms": m.get("t_setup_ms"), "t_data_ms": m.get("t_data_ms"),
                   "t_total_ms": m.get("t_total_ms"), "goodput_data_mbit": m.get("goodput_data_mbit"),
                   "sender_wall_s": r.get("sender_wall_s"), "came_second": r.get("came_second"),
                   "t_sender_exit_ms": m.get("t_sender_exit_ms"), "t_receiver_exit_ms": m.get("t_receiver_exit_ms"),
                   "t_command_ms": m.get("t_command_ms"), "t_command_exit_ms": m.get("t_command_exit_ms"),
                   "cpu_sender_s": cpu.get("sender"),
                   "cpu_receiver_s": cpu.get("receiver"), "cpu_relay_s": cpu.get("relay"),
                   "rss_sender_kib": rss.get("sender"), "rss_receiver_kib": rss.get("receiver"),
                   "rss_relay_kib": rss.get("relay"), "wire_bytes_relay": wire,
                   "netem_dropped": (r.get("netem_leg2") or {}).get("dropped"),
                   "chunk_wait_p95_ms": (r.get("chunk_wait") or {}).get("p95_ms")}
            clock = r.get("clock") or {}
            row.update({"clock": ",".join(clock.get("marks") or []) or "realtime", "clock_ok": clock.get("ok"),
                        "clock_monotonic_over_raw": clock.get("monotonic_over_raw"),
                        "clock_realtime_step_ms": clock.get("realtime_step_ms")})
            for k in ("workload", "rtt_ms", "loss_pct", "rate_mbit", "parallel", "chunk_size", "offload", "gso"):
                row[k] = p.get(k)
            for i, v in enumerate(rel, start=1):
                row[f"t{i}_ms"] = v
            w.writerow(row)


if __name__ == "__main__":
    main()
