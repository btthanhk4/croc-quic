#!/usr/bin/env python3
"""Network acceptance checks of the croc-quic spec, run in the namespace lab
(benchmark/harness/lab.py). Must run as root.

    sudo python3 acceptance.py [AC-2 AC-3 AC-4 AC-5 AC-6-lab AC-8-lab]

BENCH_QUIC_BIN selects the croc-quic binary (bench.BIN).

AC-2  tcpdump on all three nodes during a transfer: 0 TCP packets; the
      captures are saved (headers only).
AC-3  ss -tuanp in every node in the middle of a transfer: no TCP socket of
      any kind, one UDP port at the relay, one UDP socket (one QUIC
      connection) per client.
AC-4  nftables drops everything but UDP port 9009 in all three nodes: the
      transfer still succeeds and the file hashes match.
AC-5  nftables drops UDP port 9009 at the relay: the sender exits non-zero
      within 15 s, its message names UDP/QUIC, and no TCP SYN leaves it.
AC-6-lab  the parts of AC-6 the Go tests (src/croc/acceptance_test.go)
      cannot show: a 5 GiB file arrives with the same SHA-256; the receiver
      or the relay killed with SIGKILL at about 50% makes both sides fail,
      and a rerun with the same code moves only the missing part; Ctrl-C at
      the sender ends the receiver within 5 s.
AC-8-lab  the peak RSS (VmHWM) of the sender, the receiver and the relay
      while sending 5 GiB, against 100 MiB, at the spec's default point; the
      relay's descriptors and threads back to their idle level afterwards.
      The nodes' cgroup figures (memory.peak, anon, file) are recorded too.

Evidence goes to benchmark/results/acceptance/<AC>/ together with a
result.json per check.
"""
import datetime
import json
import os
import re
import signal
import subprocess
import sys
import time

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(os.path.dirname(HERE), "harness"))
import bench  # noqa: E402
import lab  # noqa: E402

OUT = os.path.join(bench.REPO, "benchmark", "results", "acceptance")
USER = bench.USER
WORK = bench.WORK
QUIC = bench.BIN["quic"]
CA = os.path.join(WORK, "certs", "ca.pem")
WORKLOAD = "20MiB"
SEED = 424242

ALL_LAB_IFACES = [("cq-snd", "va-snd"), ("cq-rly", "va-rly"), ("cq-rly", "vb-rly"), ("cq-rcv", "vb-rcv")]


def now():
    return datetime.datetime.now(datetime.timezone.utc).isoformat(timespec="seconds")


def outdir(ac):
    d = os.path.join(OUT, ac)
    os.makedirs(d, exist_ok=True)
    return d


def write_result(ac, result):
    result["checked"] = now()
    with open(os.path.join(outdir(ac), "result.json"), "w") as f:
        json.dump(result, f, indent=2)
    print(f"{ac}: {'PASS' if result.get('pass') else 'FAIL'} - {result.get('summary')}", flush=True)


class Transfer:
    """A croc-quic transfer through the lab relay, started in the background."""

    def __init__(self, relay_port=9009, workload=WORKLOAD, logdir=None):
        self.send_path, self.manifest, self.total = bench.ensure_dataset(workload, SEED)
        self.recv_dir = os.path.join(WORK, "recv-acceptance")
        subprocess.run(["rm", "-rf", self.recv_dir], check=False)
        os.makedirs(self.recv_dir)
        subprocess.run(["chown", f"{USER}:{USER}", self.recv_dir], check=False)
        self.code = f"9137-accept-{int(time.time())}-check"
        self.port = relay_port
        self.logdir = logdir or WORK

    def start(self, wait_receiver=True):
        env = {"CROC_SECRET": self.code, "HOME": f"/home/{USER}"}
        common = ["--pass", bench.RELAY_PASS, "--no-compress", "--ca-cert", CA]
        rcv = [QUIC, "--relay", f"10.10.2.2:{self.port}"] + common + ["--yes", "--overwrite", "--out", self.recv_dir]
        snd = [QUIC, "--relay", f"10.10.1.2:{self.port}"] + common + ["send", self.send_path]
        self.rcv_log = open(os.path.join(self.logdir, "receiver.log"), "wb")
        self.snd_log = open(os.path.join(self.logdir, "sender.log"), "wb")
        self.rcv = subprocess.Popen(lab.node_command("rcv", rcv, user=USER, env=env),
                                    stdin=subprocess.DEVNULL, stdout=self.rcv_log, stderr=subprocess.STDOUT)
        if wait_receiver:
            time.sleep(1.0)
        self.started = time.monotonic()
        self.snd = subprocess.Popen(lab.node_command("snd", snd, user=USER, env=env),
                                    stdin=subprocess.DEVNULL, stdout=self.snd_log, stderr=subprocess.STDOUT)

    def wait(self, timeout=120):
        rc_s = self.snd.wait(timeout=timeout)
        self.sender_seconds = time.monotonic() - self.started
        try:
            rc_r = self.rcv.wait(timeout=30)
        except subprocess.TimeoutExpired:
            self.rcv.kill()
            rc_r = None
        self.snd_log.close()
        self.rcv_log.close()
        return rc_s, rc_r

    def check(self):
        return bench.check_received(self.send_path, self.manifest, self.recv_dir)


def start_relay(logdir):
    log = open(os.path.join(logdir, "relay.log"), "wb")
    argv = [QUIC, "--pass", bench.RELAY_PASS, "relay", "--port", "9009",
            "--tls-cert", os.path.join(WORK, "certs", "relay.pem"),
            "--tls-key", os.path.join(WORK, "certs", "relay.key")]
    proc = subprocess.Popen(lab.node_command("rly", argv, user=USER), stdin=subprocess.DEVNULL,
                            stdout=log, stderr=subprocess.STDOUT)
    time.sleep(1.0)
    return proc


def stop(proc):
    if proc and proc.poll() is None:
        proc.terminate()
        try:
            proc.wait(timeout=10)
        except subprocess.TimeoutExpired:
            proc.kill()


def tcpdump_start(ns, iface, path):
    """Headers only (-s 96) and a 64 MiB capture buffer, so that the kernel
    drops nothing; tcpdump's own drop counters are checked afterwards."""
    err = open(path + ".stderr", "w")
    return subprocess.Popen(lab.nsexec(ns, ["tcpdump", "-i", iface, "-n", "-s", "96", "-B", "65536", "-w", path]),
                            stdout=subprocess.DEVNULL, stderr=err)


def tcpdump_stats(path):
    """(captured, dropped by kernel) from tcpdump's exit report."""
    try:
        text = open(path + ".stderr").read()
    except OSError:
        return None, None
    captured = re.search(r"(\d+) packets captured", text)
    dropped = re.search(r"(\d+) packets dropped by kernel", text)
    return (int(captured.group(1)) if captured else None, int(dropped.group(1)) if dropped else None)


def tcpdump_count(path, expr):
    out = subprocess.run(["tcpdump", "-n", "-r", path, expr], capture_output=True, text=True).stdout
    return len([line for line in out.splitlines() if line.strip()])


def nft(ns, ruleset):
    subprocess.run(lab.nsexec(ns, ["nft", "-f", "-"]), input=ruleset, text=True, check=True)


def nft_flush(ns):
    subprocess.run(lab.nsexec(ns, ["nft", "flush", "ruleset"]), check=False)


ONLY_UDP_9009 = """
table inet acceptance {
  chain input {
    type filter hook input priority 0; policy drop;
    iif "lo" accept
    udp dport 9009 accept
    udp sport 9009 accept
    counter comment "dropped input"
  }
  chain output {
    type filter hook output priority 0; policy drop;
    oif "lo" accept
    udp dport 9009 accept
    udp sport 9009 accept
    counter comment "dropped output"
  }
}
"""

BLOCK_UDP_9009_AT_RELAY = """
table inet acceptance {
  chain input {
    type filter hook input priority 0; policy accept;
    udp dport 9009 counter drop
  }
}
"""


def ac2_ac3():
    d2, d3 = outdir("AC-2"), outdir("AC-3")
    relay = start_relay(d2)
    caps = {}
    dumps = []
    for ns, iface in ALL_LAB_IFACES:
        path = os.path.join(d2, f"{ns}-{iface}.pcap")
        caps[f"{ns}/{iface}"] = path
        dumps.append(tcpdump_start(ns, iface, path))
    time.sleep(1.0)
    t = Transfer(logdir=d2)
    t.start()
    # AC-3: socket tables in the middle of the transfer (20 MiB at 100 Mbit/s
    # lasts about 1.8 s after a setup of about 0.2 s; sample after 1.0 s).
    time.sleep(1.0)
    ss = {}
    for node in ("snd", "rly", "rcv"):
        ns = lab.NODES[node]["ns"]
        ss[node] = subprocess.run(lab.nsexec(ns, ["ss", "-tuanp"]), capture_output=True, text=True).stdout
        with open(os.path.join(d3, f"ss-{node}.txt"), "w") as f:
            f.write(ss[node])
    rc_s, rc_r = t.wait()
    ok, why = t.check()
    time.sleep(0.5)
    for p in dumps:
        p.terminate()
        p.wait()
    stop(relay)

    counts = {}
    for k, v in caps.items():
        captured, dropped = tcpdump_stats(v)
        counts[k] = {"all": tcpdump_count(v, ""), "tcp": tcpdump_count(v, "tcp"),
                     "udp": tcpdump_count(v, "udp"), "udp_not_9009": tcpdump_count(v, "udp and not port 9009"),
                     "tcpdump_captured": captured, "tcpdump_dropped_by_kernel": dropped}
    tcp_total = sum(c["tcp"] for c in counts.values())
    dropped_total = sum(c["tcpdump_dropped_by_kernel"] or 0 for c in counts.values())
    write_result("AC-2", {
        "pass": rc_s == 0 and rc_r == 0 and ok and tcp_total == 0 and dropped_total == 0
        and all(c["udp"] > 0 and c["tcpdump_dropped_by_kernel"] is not None for c in counts.values()),
        "summary": f"transfer rc={rc_s}/{rc_r} files={why}; TCP packets on all lab interfaces: {tcp_total}; "
                   f"packets the capture missed: {dropped_total}",
        "packet_counts": counts, "captures": {k: os.path.basename(v) for k, v in caps.items()},
        "workload": WORKLOAD})

    def rows(text):
        return [line.split() for line in text.splitlines()[1:] if line.strip()]
    tcp_rows = {n: [r for r in rows(t_) if r[0] == "tcp"] for n, t_ in ss.items()}
    udp_rows = {n: [r for r in rows(t_) if r[0] == "udp"] for n, t_ in ss.items()}
    relay_ports = {r[4].rsplit(":", 1)[1] for r in udp_rows["rly"]}
    client_sockets = {n: len(udp_rows[n]) for n in ("snd", "rcv")}
    write_result("AC-3", {
        "pass": all(not v for v in tcp_rows.values()) and relay_ports == {"9009"}
        and client_sockets == {"snd": 1, "rcv": 1},
        "summary": f"TCP sockets: {sum(len(v) for v in tcp_rows.values())}; relay UDP ports {sorted(relay_ports)}; "
                   f"UDP sockets per client {client_sockets}",
        "tcp_sockets": tcp_rows, "udp_sockets": udp_rows})


def ac4():
    d = outdir("AC-4")
    for node in ("snd", "rly", "rcv"):
        nft(lab.NODES[node]["ns"], ONLY_UDP_9009)
    try:
        relay = start_relay(d)
        t = Transfer(logdir=d)
        t.start()
        rc_s, rc_r = t.wait()
        ok, why = t.check()
        stop(relay)
        rules = {node: subprocess.run(lab.nsexec(lab.NODES[node]["ns"], ["nft", "list", "ruleset"]),
                                      capture_output=True, text=True).stdout for node in ("snd", "rly", "rcv")}
    finally:
        for node in ("snd", "rly", "rcv"):
            nft_flush(lab.NODES[node]["ns"])
    for node, text in rules.items():
        with open(os.path.join(d, f"nft-{node}.txt"), "w") as f:
            f.write(text)
    write_result("AC-4", {"pass": rc_s == 0 and rc_r == 0 and ok,
                          "summary": f"only UDP 9009 allowed in all nodes: sender rc={rc_s}, receiver rc={rc_r}, files {why}",
                          "sha256_checked": True})


def ac5():
    d = outdir("AC-5")
    nft("cq-rly", BLOCK_UDP_9009_AT_RELAY)
    try:
        relay = start_relay(d)
        dump_path = os.path.join(d, "sender-va-snd.pcap")
        dump = tcpdump_start("cq-snd", "va-snd", dump_path)
        time.sleep(1.0)
        t = Transfer(logdir=d)
        t.start(wait_receiver=False)
        try:
            rc_s = t.snd.wait(timeout=60)
        except subprocess.TimeoutExpired:
            t.snd.kill()
            rc_s = None
        seconds = time.monotonic() - t.started
        t.rcv.kill()
        t.rcv.wait()
        t.snd_log.close()
        t.rcv_log.close()
        time.sleep(0.5)
        dump.terminate()
        dump.wait()
        stop(relay)
        rules = subprocess.run(lab.nsexec("cq-rly", ["nft", "list", "ruleset"]), capture_output=True, text=True).stdout
    finally:
        nft_flush("cq-rly")
    with open(os.path.join(d, "nft-rly.txt"), "w") as f:
        f.write(rules)
    with open(os.path.join(d, "sender.log"), "rb") as f:
        message = f.read().decode("utf-8", "replace")
    syn = tcpdump_count(dump_path, "tcp[tcpflags] & tcp-syn != 0")
    tcp = tcpdump_count(dump_path, "tcp")
    names_udp = "UDP" in message and "QUIC" in message
    write_result("AC-5", {
        "pass": rc_s not in (None, 0) and seconds <= 15 and names_udp and syn == 0 and tcp == 0,
        "summary": f"sender rc={rc_s} after {seconds:.1f} s; message names UDP and QUIC: {names_udp}; "
                   f"TCP packets from the sender: {tcp} (SYN {syn})",
        "seconds": round(seconds, 2), "message_tail": message.strip().splitlines()[-3:]})


# --------------------------------------------------------------------------
# AC-6 and AC-8 in the lab


LARGE = "5GiB"
SMALL = "100MiB"
BLOCK = 32 * 1024  # croc-quic's default chunk size (src/croc/quic_streams.go)


def croc_exe(pid):
    """True once the process has exec'd into the croc-quic binary (before
    that it is the Python fork or one of node_command's wrappers)."""
    try:
        return os.path.realpath(f"/proc/{pid}/exe") == os.path.realpath(QUIC)
    except OSError:
        return False


def cgroup_dir(pid):
    try:
        with open(f"/proc/{pid}/cgroup") as f:
            for line in f:
                if line.startswith("0::"):
                    return "/sys/fs/cgroup" + line.strip()[3:]
    except OSError:
        pass
    return None


def read_first_int(path):
    try:
        with open(path) as f:
            return int(f.read().split()[0])
    except (OSError, ValueError, IndexError):
        return None


def memory_stat(cg):
    out = {}
    try:
        with open(os.path.join(cg, "memory.stat")) as f:
            for line in f:
                key, value = line.split()
                if key in ("anon", "file"):
                    out[key] = int(value)
    except (OSError, ValueError):
        pass
    return out


def proc_counts(pid):
    """(open descriptors, threads) of a live process."""
    try:
        fds = len(os.listdir(f"/proc/{pid}/fd"))
        with open(f"/proc/{pid}/status") as f:
            threads = next(int(line.split()[1]) for line in f if line.startswith("Threads:"))
        return fds, threads
    except (OSError, StopIteration, ValueError):
        return None, None


class Watch:
    """Samples one croc process: its VmHWM, which exec resets (the wait4
    rusage of a process forked from Python keeps the fork's ~30 MiB, see
    benchmark/README.md), and the memory of its node's systemd scope. Only
    samples taken after the exec into croc count."""

    def __init__(self, pid):
        self.pid = pid
        self.cg = None
        self.hwm_kib = None
        self.anon_max = None
        self.file_max = None
        self.cg_peak = None

    def sample(self):
        if not croc_exe(self.pid):
            return
        hwm = bench.read_proc_hwm_kib(self.pid)
        if hwm is not None:
            self.hwm_kib = max(self.hwm_kib or 0, hwm)
        if self.cg is None:
            self.cg = cgroup_dir(self.pid)
        if self.cg:
            st = memory_stat(self.cg)
            if "anon" in st:
                self.anon_max = max(self.anon_max or 0, st["anon"])
            if "file" in st:
                self.file_max = max(self.file_max or 0, st["file"])
            peak = read_first_int(os.path.join(self.cg, "memory.peak"))
            if peak is not None:
                self.cg_peak = max(self.cg_peak or 0, peak)

    def result(self):
        return {"vmhwm_kib": self.hwm_kib, "cgroup": self.cg, "cgroup_memory_peak_bytes": self.cg_peak,
                "cgroup_anon_max_bytes": self.anon_max, "cgroup_file_max_bytes": self.file_max}


def forwarded(relay_pid):
    """Bytes the relay namespace has sent towards the receiver (vb-rly)."""
    return (bench.relay_net_dev(relay_pid).get("vb-rly") or {}).get("tx_bytes")


def present_bytes(path, block=BLOCK):
    """Bytes of a partly received file that hold data: croc-quic sizes the
    file first and writes each chunk at its offset, so a block of zeros is a
    chunk not received yet (the datasets are random, see bench.py)."""
    present = 0
    with open(path, "rb") as f:
        while True:
            b = f.read(block)
            if not b:
                break
            if b.count(0) != len(b):
                present += len(b)
    return present


def sha256sum(path):
    """SHA-256 of a file, read without leaving it in the page cache: a 5 GiB
    file kept there grows the WSL VM until Windows runs out of memory
    (lab.drop_page_cache)."""
    return bench.file_digest(path)


def log_tail(path, n=3):
    try:
        with open(path, "rb") as f:
            lines = [line for line in f.read().decode("utf-8", "replace").splitlines() if line.strip()]
        return lines[-n:]
    except OSError:
        return []


class LabTransfer:
    """One croc-quic transfer through the lab relay, sampled every 50 ms.
    act(fraction, elapsed) is called while it runs, with the fraction of the
    payload the relay has forwarded to the receiver; it may kill a process."""

    def __init__(self, d, tag, workload, code, recv_dir, fresh=True):
        self.d, self.tag = d, tag
        self.send_path, self.manifest, self.total = bench.ensure_dataset(workload, SEED)
        self.recv_dir = recv_dir
        if fresh:
            subprocess.run(["rm", "-rf", recv_dir], check=False)
            os.makedirs(recv_dir)
            subprocess.run(["chown", f"{USER}:{USER}", recv_dir], check=False)
        self.code = code

    def run(self, relay, act=None, timeout=900):
        page_cache = lab.drop_page_cache()
        env = {"CROC_SECRET": self.code, "HOME": f"/home/{USER}"}
        common = ["--pass", bench.RELAY_PASS, "--no-compress", "--ca-cert", CA]
        rcv = [QUIC, "--relay", "10.10.2.2:9009"] + common + ["--yes", "--overwrite", "--out", self.recv_dir]
        snd = [QUIC, "--relay", "10.10.1.2:9009"] + common + ["send", self.send_path]
        self.rcv_log_path = os.path.join(self.d, f"{self.tag}-receiver.log")
        self.snd_log_path = os.path.join(self.d, f"{self.tag}-sender.log")
        base = forwarded(relay.pid)
        with open(self.rcv_log_path, "wb") as rl, open(self.snd_log_path, "wb") as sl:
            self.rcv = subprocess.Popen(lab.node_command("rcv", rcv, user=USER, env=env),
                                        stdin=subprocess.DEVNULL, stdout=rl, stderr=subprocess.STDOUT)
            time.sleep(1.0)
            self.t0 = time.monotonic()
            self.snd = subprocess.Popen(lab.node_command("snd", snd, user=USER, env=env),
                                        stdin=subprocess.DEVNULL, stdout=sl, stderr=subprocess.STDOUT)
            watches = {"sender": Watch(self.snd.pid), "receiver": Watch(self.rcv.pid)}
            self.exit_at = {}
            fraction = 0.0
            while time.monotonic() - self.t0 < timeout:
                now = time.monotonic() - self.t0
                for name, proc in (("sender", self.snd), ("receiver", self.rcv)):
                    if name not in self.exit_at and proc.poll() is not None:
                        self.exit_at[name] = now
                if len(self.exit_at) == 2:
                    break
                for w in watches.values():
                    w.sample()
                if relay.poll() is None:
                    sent = forwarded(relay.pid)
                    if sent is not None and base is not None:
                        fraction = (sent - base) / self.total
                if act:
                    act(fraction, now)
                time.sleep(0.05)
            for proc in (self.snd, self.rcv):
                if proc.poll() is None:
                    proc.kill()
                    proc.wait()
        end = forwarded(relay.pid) if relay.poll() is None else None
        return {
            "rc": {"sender": self.snd.returncode, "receiver": self.rcv.returncode},
            "exit_after_s": {k: round(v, 3) for k, v in self.exit_at.items()},
            "forwarded_to_receiver_bytes": (end - base) if end is not None and base is not None else None,
            "memory": {k: w.result() for k, w in watches.items()},
            "log_tail": {"sender": log_tail(self.snd_log_path), "receiver": log_tail(self.rcv_log_path)},
            "page_cache_drop": page_cache,
        }

    def received_path(self):
        return os.path.join(self.recv_dir, os.path.basename(self.send_path))

    def check(self):
        return bench.check_received(self.send_path, self.manifest, self.recv_dir)


def start_lab_relay(d, tag):
    log = open(os.path.join(d, f"{tag}-relay.log"), "ab")
    argv = [QUIC, "--pass", bench.RELAY_PASS, "relay", "--port", "9009",
            "--tls-cert", os.path.join(WORK, "certs", "relay.pem"),
            "--tls-key", os.path.join(WORK, "certs", "relay.key")]
    proc = subprocess.Popen(lab.node_command("rly", argv, user=USER), stdin=subprocess.DEVNULL,
                            stdout=log, stderr=subprocess.STDOUT)
    deadline = time.monotonic() + 10
    while not croc_exe(proc.pid) and time.monotonic() < deadline:
        time.sleep(0.05)
    time.sleep(1.0)
    return proc


def interrupted(d, scenario, workload=SMALL):
    """Interrupt a transfer at about 50% (scenario: 'receiver' or 'relay'
    gets SIGKILL, 'ctrl-c' sends SIGINT to the sender), then rerun it with
    the same code into the same directory and measure what the rerun moves."""
    tag = f"{scenario}"
    code = f"7351-resume-{scenario.replace('-', '')}-{int(time.time())}"
    recv_dir = os.path.join(WORK, f"recv-ac6-{scenario}")
    relay = start_lab_relay(d, tag)
    t = LabTransfer(d, f"{tag}-first", workload, code, recv_dir)
    hit = {}

    def act(fraction, now):
        if hit or fraction < 0.5:
            return
        hit["at_s"], hit["fraction"] = round(now, 3), round(fraction, 4)
        if scenario == "receiver":
            t.rcv.kill()
        elif scenario == "relay":
            relay.kill()
        else:
            t.snd.send_signal(signal.SIGINT)
    first = t.run(relay, act=act, timeout=300)
    if scenario == "relay":
        relay.wait()
        relay = start_lab_relay(d, f"{tag}-restarted")
    partial = t.received_path()
    have = present_bytes(partial) if os.path.exists(partial) else 0
    time.sleep(2.0)
    rerun = LabTransfer(d, f"{tag}-rerun", workload, code, recv_dir, fresh=False).run(relay, timeout=300)
    ok, why = t.check()
    stop(relay)
    after = {k: round(v - hit.get("at_s", 0), 3) for k, v in first["exit_after_s"].items()}
    missing = t.total - have
    moved = rerun["forwarded_to_receiver_bytes"]
    return {
        "scenario": scenario, "workload": workload, "payload_bytes": t.total,
        "interrupted": hit, "first": first, "exit_after_interrupt_s": after,
        "present_after_first_bytes": have, "missing_after_first_bytes": missing,
        "rerun": rerun, "rerun_moved_over_missing": round(moved / missing, 4) if moved and missing else None,
        "files": why, "sha256_ok": ok,
    }


def ac6_lab():
    d = outdir("AC-6-lab")
    out = {}
    # 1. A 5 GiB file, checked with sha256sum on both sides (bench's manifest
    # only holds digests of files up to 2 GiB).
    code = f"7351-large-{int(time.time())}-check"
    recv_dir = os.path.join(WORK, "recv-ac6-large")
    relay = start_lab_relay(d, "large")
    t = LabTransfer(d, "large", LARGE, code, recv_dir)
    large = t.run(relay, timeout=1800)
    stop(relay)
    src, dst = sha256sum(t.send_path), sha256sum(t.received_path()) if os.path.exists(t.received_path()) else None
    large.update({"payload_bytes": t.total, "sha256_sent": src, "sha256_received": dst, "sha256_match": src == dst})
    subprocess.run(["rm", "-rf", recv_dir], check=False)
    out["large"] = large
    # 2-4. Interruptions at about 50% and the rerun.
    for scenario in ("receiver", "relay", "ctrl-c"):
        out[scenario] = interrupted(d, scenario)
    r, y, c = out["receiver"], out["relay"], out["ctrl-c"]

    def failed(res):
        return all(v not in (None, 0) for v in res["first"]["rc"].values())

    def resumed(res):
        ratio = res["rerun_moved_over_missing"]
        return (res["sha256_ok"] and res["rerun"]["rc"] == {"sender": 0, "receiver": 0}
                and 0.3 <= res["present_after_first_bytes"] / res["payload_bytes"] <= 0.7
                and ratio is not None and ratio <= 1.1)
    checks = {
        "large_sha256_match": large["sha256_match"] and large["rc"] == {"sender": 0, "receiver": 0},
        "receiver_killed_sender_fails": out["receiver"]["first"]["rc"]["sender"] not in (None, 0),
        "receiver_killed_rerun_resumes": resumed(r),
        "relay_killed_both_fail": failed(y),
        "relay_killed_rerun_resumes": resumed(y),
        "ctrl_c_receiver_ends_within_5s": (c["exit_after_interrupt_s"].get("receiver") or 99) <= 5.0
        and c["first"]["rc"]["receiver"] not in (None, 0),
        "ctrl_c_rerun_resumes": resumed(c),
    }
    write_result("AC-6-lab", {
        "pass": all(checks.values()), "checks": checks,
        "summary": f"5 GiB sha256 match {large['sha256_match']}; failure exits after interrupt: receiver killed -> "
                   f"sender {r['exit_after_interrupt_s'].get('sender')} s; relay killed -> "
                   f"{y['exit_after_interrupt_s']}; Ctrl-C -> receiver {c['exit_after_interrupt_s'].get('receiver')} s; "
                   f"rerun moved / missing: {r['rerun_moved_over_missing']}, {y['rerun_moved_over_missing']}, "
                   f"{c['rerun_moved_over_missing']}",
        "results": out, "point": "RTT 20 ms, 0% loss, 100 Mbit/s", "binary": QUIC})


def ac8_lab(runs_small=3):
    d = outdir("AC-8-lab")
    relay = start_lab_relay(d, "series")
    idle_before = proc_counts(relay.pid)
    series = []
    for i, workload in enumerate([SMALL] * runs_small + [LARGE]):
        bench.reset_proc_hwm(relay.pid)
        relay_watch = Watch(relay.pid)
        code = f"8462-ram-{i}-{int(time.time())}"
        recv_dir = os.path.join(WORK, "recv-ac8")
        t = LabTransfer(d, f"run{i}-{workload}", workload, code, recv_dir)

        def act(fraction, now, w=relay_watch):
            w.sample()
        res = t.run(relay, act=act, timeout=1800)
        relay_watch.sample()
        res["memory"]["relay"] = relay_watch.result()
        ok, why = t.check()
        res.update({"workload": workload, "payload_bytes": t.total, "files": why, "files_ok": ok})
        series.append(res)
        subprocess.run(["rm", "-rf", recv_dir], check=False)
    time.sleep(3.0)
    idle_after = proc_counts(relay.pid)
    stop(relay)

    def peak(role, workload):
        return [r["memory"][role]["vmhwm_kib"] for r in series if r["workload"] == workload]
    ratios = {}
    for role in ("sender", "receiver", "relay"):
        small = sorted(v for v in peak(role, SMALL) if v)
        large = [v for v in peak(role, LARGE) if v]
        if small and large:
            ratios[role] = {"small_kib": small, "large_kib": large,
                            "large_over_small_max": round(max(large) / max(small), 4),
                            "large_over_small_median": round(max(large) / small[len(small) // 2], 4)}
    all_ok = all(r["files_ok"] and r["rc"] == {"sender": 0, "receiver": 0} for r in series)
    checks = {
        "transfers_ok": all_ok,
        "sender_ratio_le_1_2": ratios.get("sender", {}).get("large_over_small_median", 99) <= 1.2,
        "receiver_ratio_le_1_2": ratios.get("receiver", {}).get("large_over_small_median", 99) <= 1.2,
        "relay_fds_back": idle_before[0] is not None and idle_after[0] == idle_before[0],
    }
    write_result("AC-8-lab", {
        "pass": all(checks.values()), "checks": checks,
        "summary": f"VmHWM 5 GiB / 100 MiB (median of {runs_small}): "
                   + ", ".join(f"{k} {v['large_over_small_median']}" for k, v in ratios.items())
                   + f"; relay fds/threads idle {idle_before} -> after {idle_after}",
        "ratios": ratios, "relay_idle_before": {"fds": idle_before[0], "threads": idle_before[1]},
        "relay_idle_after": {"fds": idle_after[0], "threads": idle_after[1]},
        "series": series, "point": "RTT 20 ms, 0% loss, 100 Mbit/s; 4 streams, 32 KiB chunks (defaults)",
        "binary": QUIC})


def main():
    if os.geteuid() != 0:
        sys.exit("run as root")
    wanted = sys.argv[1:] or ["AC-2", "AC-3", "AC-4", "AC-5"]
    os.makedirs(os.path.join(WORK, "certs"), exist_ok=True)
    if not os.path.exists(os.path.join(WORK, "certs", "relay.pem")):
        subprocess.run(["bash", os.path.join(bench.HERE, "devca.sh"), os.path.join(WORK, "certs"), USER], check=True)
    bench.ensure_dataset(WORKLOAD, SEED)
    if "AC-6-lab" in wanted or "AC-8-lab" in wanted:
        bench.ensure_dataset(SMALL, SEED)
        bench.ensure_dataset(LARGE, SEED)
    lab.up(offload=False)
    lab.shape(20, 0, 100)
    clock = lab.clock_hold()
    writeback = lab.writeback_hold()
    try:
        with open(os.path.join(outdir("."), "environment.json"), "w") as f:
            json.dump({"environment": lab.environment(), "binaries": bench.binary_info(), "clock_hold": clock,
                       "writeback_hold": writeback, "point": "RTT 20 ms, 0% loss, 100 Mbit/s"}, f, indent=1)
        if "AC-2" in wanted or "AC-3" in wanted:
            ac2_ac3()
        if "AC-4" in wanted:
            ac4()
        if "AC-5" in wanted:
            ac5()
        if "AC-6-lab" in wanted:
            ac6_lab()
        if "AC-8-lab" in wanted:
            ac8_lab()
    finally:
        lab.writeback_release()
        lab.clock_release()
        subprocess.run(["chown", "-R", f"{USER}:{USER}", OUT], check=False)


if __name__ == "__main__":
    main()
