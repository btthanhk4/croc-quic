#!/usr/bin/env python3
"""Phase P8 diagnosis: croc-quic transfers traced with qlog at all three nodes.

    sudo BENCH_QUIC_BIN=/home/thanhbt/bench/bin-final/croc-quic \\
        python3 benchmark/harness/diag.py [--rtt 20] [--loss 0] [--rate 100] \\
            [--points 100MiB:32768,100MiB:1048576,20MiB:32768] [--reps 2] [--plain-reps 1]

A point is WORKLOAD:CHUNK_SIZE. For every point the script runs --reps
transfers with `--qlog` on the relay, the sender and the receiver, and
--plain-reps without it, to show whether tracing changes the result. Runs
use bench.py's flags, datasets (E2's seed), streams (--streams, default 4),
lab and emulation (one operating point, E2's default unless told
otherwise); only the qlog flag is added. Each run gets a relay of its own, so
each run's traces sit in their own directory.

Per run it records the same measurements as bench.py (goodput, chunk waits,
CPU, relay counters) and, for a traced run, the summary of
analysis/qlog_summary.py: per connection (leg 1 sender->relay, leg 2
relay->receiver), the data rate, losses, congestion window, RTT, flow-control
frames and the share of 100 ms bins that were flow-control-blocked,
cwnd-limited or neither.

    benchmark/results/diag/<stamp>/environment.json
    benchmark/results/diag/<stamp>/runs.jsonl          one line per run, series left out
    benchmark/results/diag/<stamp>/qlog/<run>.json.gz  qlog_summary output with the bin series

The raw traces (hundreds of MB for a 100 MiB run) stay in
$BENCH_WORK/diag/<stamp>/<run>/{relay,snd,rcv}. As in bench.py, the croc
processes run in a tmpfs directory that holds their logs and timing marks
(croc's progress bar fsyncs a regular-file stderr after every render; see
bench.py, "Logs"); these are copied next to the traces after the run.

--host-writeback keeps the host's own page-cache writeback limits instead of
the kernel defaults that lab.writeback_hold() sets, to reproduce the
throttled receiver of the first E2/E6/E7 batches.
"""
import argparse
import datetime
import gzip
import json
import os
import random
import shutil
import signal
import subprocess
import sys
import time

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
sys.path.insert(0, os.path.join(os.path.dirname(HERE), "analysis"))
import bench  # noqa: E402
import lab  # noqa: E402
import qlog_summary  # noqa: E402

USER, WORK, BIN = bench.USER, bench.WORK, bench.BIN
SEED = 20261216  # E2's datasets
PORT = 9009
OUT_ROOT = os.path.join(bench.REPO, "benchmark", "results", "diag")
STARTED = set()  # processes of the run in progress, stopped if the script exits early


def owned_dir(path):
    os.makedirs(path, exist_ok=True)
    shutil.chown(path, USER, USER)
    return path


def start_relay(qlog_dir, log_path):
    argv = [BIN["quic"], "--pass", bench.RELAY_PASS]
    if qlog_dir:
        argv += ["--qlog", qlog_dir]
    argv += ["relay", "--port", str(PORT),
             "--tls-cert", os.path.join(WORK, "certs", "relay.pem"),
             "--tls-key", os.path.join(WORK, "certs", "relay.key"),
             "--source-join-limit", bench.JOIN_LIMIT, "--room-join-limit", bench.JOIN_LIMIT]
    log = open(log_path, "ab")
    proc = subprocess.Popen(lab.node_command("rly", argv, user=USER, env={"QUIC_GO_DISABLE_GSO": "true"}), cwd=WORK,
                            stdin=subprocess.DEVNULL, stdout=log, stderr=subprocess.STDOUT)
    log.close()
    STARTED.add(proc)
    time.sleep(1.0)
    if proc.poll() is not None:
        raise RuntimeError(f"relay exited at start; see {log_path}")
    return proc


def stop(proc, sig=signal.SIGTERM, wait=10):
    if proc.poll() is None:
        proc.send_signal(sig)
        try:
            proc.wait(timeout=wait)
        except subprocess.TimeoutExpired:
            proc.kill()
            proc.wait()
    STARTED.discard(proc)


def stop_all():
    for proc in list(STARTED):
        stop(proc, signal.SIGKILL, 5)


def run_one(name, workload, chunk, streams, traced, rate_mbit, work_dir, out_dir, rng):
    send_path, manifest, total_bytes = bench.ensure_dataset(workload, SEED)
    expected = total_bytes * 8 / (rate_mbit * 1e6) if rate_mbit else 10.0
    timeout = max(3 * expected, 60.0)
    run_dir = owned_dir(os.path.join(work_dir, name))
    qdirs = {node: os.path.join(run_dir, node) for node in ("relay", "snd", "rcv")} if traced else {}
    recv_dir = os.path.join(WORK, "recv")
    shutil.rmtree(recv_dir, ignore_errors=True)
    owned_dir(recv_dir)
    ram_dir = os.path.join(bench.RUN_TMP, name)
    shutil.rmtree(ram_dir, ignore_errors=True)
    owned_dir(ram_dir)
    t_snd, t_rcv = os.path.join(ram_dir, "t-snd.jsonl"), os.path.join(ram_dir, "t-rcv.jsonl")

    relay = start_relay(qdirs.get("relay"), os.path.join(ram_dir, "relay.log"))
    code = bench.code_phrase(rng)
    common = ["--pass", bench.RELAY_PASS, "--no-compress", "--pake", "auto",
              "--ca-cert", os.path.join(WORK, "certs", "ca.pem"),
              "--streams", str(streams), "--chunk-size", str(chunk)]
    env = {"CROC_SECRET": code, "HOME": f"/home/{USER}", "QUIC_GO_DISABLE_GSO": "true"}
    rcv_cmd = [BIN["quic"], "--relay", f"{lab.RELAY_IP['rcv']}:{PORT}"] + common
    snd_cmd = [BIN["quic"], "--relay", f"{lab.RELAY_IP['snd']}:{PORT}"] + common
    if traced:
        rcv_cmd += ["--qlog", qdirs["rcv"]]
        snd_cmd += ["--qlog", qdirs["snd"]]
    rcv_cmd += ["--yes", "--overwrite", "--out", recv_dir]
    snd_cmd += ["send", "--hash", "xxhash", send_path]

    result = {"run": name, "workload": workload, "chunk_size": chunk, "streams": streams, "traced": traced,
              "bytes": total_bytes,
              "started": datetime.datetime.now(datetime.timezone.utc).isoformat(timespec="milliseconds")}
    relay_cpu0 = bench.read_proc_cpu(relay.pid)
    net0, netem0 = bench.relay_net_dev(relay.pid), bench.leg2_netem()
    logs = {n: open(os.path.join(ram_dir, f"{n}.log"), "wb") for n in ("snd", "rcv")}
    rcv = subprocess.Popen(lab.node_command("rcv", rcv_cmd, user=USER, env=dict(env, CROC_BENCH_TIMING=t_rcv)),
                           cwd=ram_dir, stdin=subprocess.DEVNULL, stdout=logs["rcv"], stderr=subprocess.STDOUT)
    STARTED.add(rcv)
    ready = bench.wait_for_mark(t_rcv, "relay-control-ready", 15)
    snd = subprocess.Popen(lab.node_command("snd", snd_cmd, user=USER, env=dict(env, CROC_BENCH_TIMING=t_snd)),
                           cwd=ram_dir, stdin=subprocess.DEVNULL, stdout=logs["snd"], stderr=subprocess.STDOUT)
    STARTED.add(snd)
    deadline = time.monotonic() + timeout
    exits = bench.wait_exits({"snd": snd, "rcv": rcv}, deadline, 10)
    (snd_rc, snd_ru, _), (rcv_rc, rcv_ru, _) = exits["snd"], exits["rcv"]
    for proc in (snd, rcv):
        if proc.returncode is None:
            proc.kill()
            try:
                os.waitpid(proc.pid, 0)
            except ChildProcessError:
                pass
        STARTED.discard(proc)
    for f in logs.values():
        f.close()
    time.sleep(1.0)  # the relay closes its side of both connections, which flushes its traces
    relay_cpu1 = bench.read_proc_cpu(relay.pid)
    net1, netem1 = bench.relay_net_dev(relay.pid), bench.leg2_netem()
    stop(relay)

    timed_out = snd_rc is None or rcv_rc is None
    ok_files, why = (False, "not checked")
    if not timed_out and snd_rc == 0 and rcv_rc == 0:
        ok_files, why = bench.check_received(send_path, manifest, recv_dir)
    series, clocks = {}, set()
    ms, mr = bench.read_marks(t_snd, clocks=clocks), bench.read_marks(t_rcv, series, clocks)
    for f in os.listdir(ram_dir):
        shutil.copy(os.path.join(ram_dir, f), run_dir)
    shutil.rmtree(ram_dir, ignore_errors=True)
    result.update({
        "receiver_waited": ready, "sender_rc": snd_rc, "receiver_rc": rcv_rc, "timed_out": timed_out,
        "files_ok": ok_files, "check": why,
        "success": (not timed_out) and snd_rc == 0 and rcv_rc == 0 and ok_files,
        "cpu_s": {
            "sender": round(snd_ru.ru_utime + snd_ru.ru_stime, 4) if snd_ru else None,
            "receiver": round(rcv_ru.ru_utime + rcv_ru.ru_stime, 4) if rcv_ru else None,
            "relay": round(relay_cpu1 - relay_cpu0, 4) if None not in (relay_cpu0, relay_cpu1) else None,
        },
        "net_relay": bench.net_delta(net0, net1),
        "netem_leg2": ({"packets": netem1["packets"] - netem0["packets"],
                        "dropped": netem1["dropped"] - netem0["dropped"]} if netem0 and netem1 else None),
        "chunk_wait": bench.chunk_waits(series.get("chunk-done", [])),
        "metrics": bench.metrics(ms, mr, total_bytes),
    })
    if traced:
        sizes = {}
        for node, d in qdirs.items():
            sizes[node] = sum(os.path.getsize(os.path.join(d, f)) for f in os.listdir(d)) if os.path.isdir(d) else 0
        result["qlog_bytes"] = sizes
        summary = qlog_summary.main([run_dir, "--bin-ms", "100"])
        with gzip.open(os.path.join(out_dir, "qlog", f"{name}.json.gz"), "wt") as f:
            json.dump(summary, f)
        result["qlog"] = [{k: v for k, v in c.items() if k != "series"} for c in summary["connections"]]
    m = result["metrics"]
    print(f"{name}: success={result['success']} goodput={m.get('goodput_data_mbit')} Mbit/s "
          f"data={m.get('t_data_ms')} ms chunk-wait p95={(result['chunk_wait'] or {}).get('p95_ms')} "
          f"max={(result['chunk_wait'] or {}).get('max_ms')}", flush=True)
    return result


def main():
    if os.geteuid() != 0:
        sys.exit("run as root")
    ap = argparse.ArgumentParser()
    ap.add_argument("--rtt", type=float, default=20)
    ap.add_argument("--loss", type=float, default=0)
    ap.add_argument("--rate", type=float, default=100)
    ap.add_argument("--streams", type=int, default=4)
    ap.add_argument("--points", default="100MiB:32768,100MiB:1048576,20MiB:32768")
    ap.add_argument("--reps", type=int, default=2)
    ap.add_argument("--plain-reps", type=int, default=1)
    ap.add_argument("--seed", type=int, default=20261223)
    ap.add_argument("--label", default="")
    ap.add_argument("--host-writeback", action="store_true",
                    help="keep the host's page-cache writeback limits (to reproduce the throttled receiver)")
    args = ap.parse_args()
    points = []
    for item in args.points.split(","):
        workload, chunk = item.split(":")
        points.append((workload, int(chunk)))

    stamp = datetime.datetime.now(datetime.timezone.utc).strftime("%Y%m%dT%H%M%SZ")
    if args.label:
        stamp += "-" + args.label
    out_dir = os.path.join(OUT_ROOT, stamp)
    os.makedirs(os.path.join(out_dir, "qlog"), exist_ok=True)
    work_dir = owned_dir(os.path.join(WORK, "diag", stamp))
    if not os.path.exists(os.path.join(WORK, "certs", "relay.pem")):
        sys.exit(f"missing {WORK}/certs: run bench.py once first")
    for workload, _ in points:
        bench.ensure_dataset(workload, SEED)

    # Every (point, traced) pair in one interleaved order, so drift spreads evenly.
    plan = [(w, c, True) for _ in range(args.reps) for w, c in points] + \
           [(w, c, False) for _ in range(args.plain_reps) for w, c in points]
    rng = random.Random(args.seed)
    rng.shuffle(plan)

    lab.up(offload=False)
    calibration = lab.calibrate(args.rtt, args.loss, args.rate)
    clock = lab.clock_hold()
    writeback = lab.writeback_hold() if not args.host_writeback else None
    try:
        check = lab.verify(args.rtt, args.loss, args.rate, iperf=False)
        with open(os.path.join(out_dir, "environment.json"), "w") as f:
            json.dump({"environment": lab.environment(), "binaries": bench.binary_info(), "clock_hold": clock,
                       "writeback_hold": writeback,
                       "calibration": calibration, "verification": check, "plan": plan, "order_seed": args.seed,
                       "point": {"rtt_ms": args.rtt, "loss_pct": args.loss, "rate_mbit": args.rate,
                                 "streams": args.streams, "dataset_seed": SEED}}, f, indent=1)
        with open(os.path.join(out_dir, "runs.jsonl"), "a") as runs:
            for i, (workload, chunk, traced) in enumerate(plan):
                name = f"run{i:02d}-{workload}-c{chunk // 1024}k-{'qlog' if traced else 'plain'}"
                result = run_one(name, workload, chunk, args.streams, traced, args.rate, work_dir, out_dir, rng)
                runs.write(json.dumps(result) + "\n")
                runs.flush()
    finally:
        stop_all()
        if writeback is not None:
            lab.writeback_release()
        lab.clock_release()
        subprocess.run(["chown", "-R", f"{USER}:{USER}", out_dir], check=False)
    print(out_dir)


if __name__ == "__main__":
    main()
