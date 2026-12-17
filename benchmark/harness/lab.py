#!/usr/bin/env python3
"""Three-node network lab for the croc v11.7.2 vs croc-quic benchmark.

The spec (section 6) asks for three containers, sender, relay and receiver,
on two bridges: net-a joins sender and relay, net-b joins relay and
receiver. This lab builds the same topology with Linux network namespaces,
the isolation Docker itself uses, but without Docker Desktop's extra VM,
bridges and NAT on the data path:

    cq-snd [va-snd 10.10.1.1] ==net-a== [va-rly 10.10.1.2] cq-rly
    cq-rly [vb-rly 10.10.2.2] ==net-b== [vb-rcv 10.10.2.1] cq-rcv

The relay namespace does not forward, so sender and receiver can only talk
through the relay. Each node's processes run in a systemd scope limited to
2 GiB of memory and, on a host with at least 8 CPUs, to two CPUs of its own
(spec: 2 vCPU / 2 GiB per container). On a smaller host the three nodes
share every CPU (node_cpus below), and batch.json records it.

Network emulation follows the spec's rules:
  * nominal RTT is end to end, so every one of the four egress directions
    (sender->relay, relay->sender, relay->receiver, receiver->relay) gets
    netem delay RTT/4;
  * loss is applied only on leg 2, relay->receiver;
  * the bandwidth limit is applied only on leg 2, relay->receiver (netem
    rate);
  * every netem queue has limit 25000 packets, above the largest BDP of the
    experiments (1 Gbit/s x 300 ms would need 25000 packets of 1500 bytes).

The clock is held still for the duration of a campaign (clock_hold, see
the comment above it): under WSL2 two time-sync agents otherwise fight and
make CLOCK_MONOTONIC, on which netem and every protocol timer run, go
percents fast. The page-cache writeback limits are held at the kernel's
defaults too (writeback_hold, see the comment above it): the host's own
setting gave each 2 GiB node only about 18 MB of dirty pages, so receivers
waited for the disk.

Must run as root (ip netns, tc, systemd-run, adjtimex).
"""
import ctypes
import ctypes.util
import datetime
import json
import os
import platform
import re
import shutil
import subprocess
import time

# Node CPUs. On the first lab host (i7-1165G7, 4 cores, 8 threads) CPUs 2-3,
# 4-5 and 6-7 are the two threads of one core each (topology/
# thread_siblings_list), so every node had a core of its own and core 0
# (CPUs 0-1) was left to the system. A host with fewer than 8 CPUs cannot do
# that: there the nodes are not pinned and share every CPU. The AWS lab host
# (m7i-flex.large) has 2 vCPUs, the two threads of one core, so sender, relay
# and receiver share one core; every run records how busy the host's CPUs
# were and how much time the hypervisor took (bench.py, host_cpu).
DEDICATED_CPUS = {"snd": "2,3", "rly": "4,5", "rcv": "6,7"}


def node_cpus():
    """Each node's AllowedCPUs, or None when the nodes share every CPU."""
    return dict(DEDICATED_CPUS) if (os.cpu_count() or 1) >= 8 else None


NODE_CPUS = node_cpus()
NODES = {
    "snd": {"ns": "cq-snd", "cpus": NODE_CPUS["snd"] if NODE_CPUS else None},
    "rly": {"ns": "cq-rly", "cpus": NODE_CPUS["rly"] if NODE_CPUS else None},
    "rcv": {"ns": "cq-rcv", "cpus": NODE_CPUS["rcv"] if NODE_CPUS else None},
}
MEMORY_MAX = "2G"
# Each link: (name, (namespace, interface, address), (namespace, interface, address)).
LINKS = [
    ("net-a", ("cq-snd", "va-snd", "10.10.1.1/24"), ("cq-rly", "va-rly", "10.10.1.2/24")),
    ("net-b", ("cq-rly", "vb-rly", "10.10.2.2/24"), ("cq-rcv", "vb-rcv", "10.10.2.1/24")),
]
# Egress interface of each direction.
EGRESS = {
    "snd->rly": ("cq-snd", "va-snd"),
    "rly->snd": ("cq-rly", "va-rly"),
    "rly->rcv": ("cq-rly", "vb-rly"),  # leg 2 forward: loss and rate live here
    "rcv->rly": ("cq-rcv", "vb-rcv"),
}
RELAY_IP = {"snd": "10.10.1.2", "rcv": "10.10.2.2"}
NETEM_LIMIT = 25000
SOCKET_BUFFER_MAX = 16 * 1024 * 1024
# tx-udp-segmentation matters as much as gso: while it is on, a veth passes
# quic-go's UDP GSO super-packets (up to 64 KiB) to netem unsegmented.
OFFLOAD_FEATURES = ["tso", "gso", "gro", "tx-udp-segmentation"]
GSO_MAX_SEGS = 65535  # the kernel's default for a veth


def run(argv, check=True, timeout=120):
    """Run a command and return its stdout (text)."""
    proc = subprocess.run(argv, capture_output=True, text=True, timeout=timeout)
    if check and proc.returncode != 0:
        raise RuntimeError(f"{' '.join(argv)} failed ({proc.returncode}): {proc.stderr.strip()}")
    return proc.stdout


def nsexec(ns, argv):
    return ["ip", "netns", "exec", ns] + list(argv)


def node_command(node, argv, user=None, env=None):
    """Command line that runs argv on a lab node: in the node's namespace,
    in a systemd scope with the node's CPUs (if it has its own) and memory
    cap, optionally as an unprivileged user. systemd-run --scope and ip netns
    exec both exec, so the returned process id is the program's own."""
    spec = NODES[node]
    cmd = ["systemd-run", "--scope", "--quiet", "--collect", "-p", f"MemoryMax={MEMORY_MAX}"]
    if spec["cpus"]:
        cmd += ["-p", f"AllowedCPUs={spec['cpus']}"]
    cmd += ["--"]
    cmd += ["ip", "netns", "exec", spec["ns"]]
    if user is not None:
        cmd += ["setpriv", f"--reuid={user}", f"--regid={user}", "--init-groups", "--"]
    if env:
        cmd += ["env"] + [f"{k}={v}" for k, v in env.items()]
    return cmd + list(argv)


def namespaces():
    out = run(["ip", "netns", "list"], check=False)
    return {line.split()[0] for line in out.splitlines() if line.strip()}


def down():
    for ns in ("cq-snd", "cq-rly", "cq-rcv"):
        if ns in namespaces():
            run(["ip", "netns", "del", ns], check=False)


def set_socket_buffers():
    """Raise the socket buffer ceilings so that quic-go gets the 7 MiB UDP
    buffers it asks for and TCP autotuning is not capped below the BDP. The
    same values apply to both systems."""
    for key in ("net.core.rmem_max", "net.core.wmem_max"):
        run(["sysctl", "-qw", f"{key}={SOCKET_BUFFER_MAX}"], check=False)
        for ns in ("cq-snd", "cq-rly", "cq-rcv"):
            run(nsexec(ns, ["sysctl", "-qw", f"{key}={SOCKET_BUFFER_MAX}"]), check=False)


def up(offload=False):
    down()
    for ns in ("cq-snd", "cq-rly", "cq-rcv"):
        run(["ip", "netns", "add", ns])
        run(["ip", "-n", ns, "link", "set", "lo", "up"])
    for _, (ns1, if1, a1), (ns2, if2, a2) in LINKS:
        run(["ip", "link", "add", if1, "netns", ns1, "type", "veth", "peer", "name", if2, "netns", ns2])
        for ns, ifname, addr in ((ns1, if1, a1), (ns2, if2, a2)):
            run(["ip", "-n", ns, "addr", "add", addr, "dev", ifname])
            run(["ip", "-n", ns, "link", "set", ifname, "up"])
    # The relay is not a router: sender and receiver only meet through it.
    run(nsexec("cq-rly", ["sysctl", "-qw", "net.ipv4.ip_forward=0"]))
    set_socket_buffers()
    set_offload(offload)


def set_offload(on):
    """TSO/GSO/GRO and UDP segmentation offload on every lab interface. Off
    by default: netem drops whole GSO super-packets, which would turn 1%
    packet loss into bursts of up to 64 lost segments. E7 turns them on to
    measure their CPU effect.

    The features alone do not stop the super-packets, because the kernel
    splits them only after the qdisc, where netem is:
      * the kernel's TCP always builds them, two segments at a time even
        without TSO and GSO; gso_max_segs 1 stops that;
      * quic-go hands them to the kernel itself. Every croc-quic process of
        such a point, the relay included, runs with QUIC_GO_DISABLE_GSO
        (bench.py).
    Until 17/12 neither was done: at a nominal 1% the drop events hit 0.49%
    of croc v11's packets, 0.26% of croc-quic's and 0.16% of those of its
    second version. The batches of E3, E5 and OPT1 before that date compare
    systems that met a different number of losses."""
    state = "on" if on else "off"
    segments = GSO_MAX_SEGS if on else 1
    for _, (ns1, if1, _), (ns2, if2, _) in LINKS:
        for ns, ifname in ((ns1, if1), (ns2, if2)):
            args = []
            for feature in OFFLOAD_FEATURES:
                args += [feature, state]
            run(nsexec(ns, ["ethtool", "-K", ifname] + args), check=False)
            run(["ip", "-n", ns, "link", "set", "dev", ifname, "gso_max_segs", str(segments)])


def netem_args(delay_ms, loss_pct=0.0, rate_mbit=None):
    args = ["netem", "limit", str(NETEM_LIMIT), "delay", f"{delay_ms * 1000:.0f}us"]
    if loss_pct > 0:
        args += ["loss", f"{loss_pct}%"]
    if rate_mbit:
        args += ["rate", f"{rate_mbit}mbit"]
    return args


def shape(rtt_ms, loss_pct, rate_mbit, quarter_ms=None):
    """Apply the spec's emulation for one operating point: a delay of RTT/4
    on each of the four egress directions (or quarter_ms, the value
    calibrate() found), loss and rate only relay->receiver."""
    quarter = rtt_ms / 4.0 if quarter_ms is None else quarter_ms
    for direction, (ns, ifname) in EGRESS.items():
        leg2 = direction == "rly->rcv"
        args = netem_args(quarter, loss_pct if leg2 else 0.0, rate_mbit if leg2 else None)
        run(nsexec(ns, ["tc", "qdisc", "replace", "dev", ifname, "root"] + args))


def qdisc_stats():
    stats = {}
    for direction, (ns, ifname) in EGRESS.items():
        stats[direction] = run(nsexec(ns, ["tc", "-s", "qdisc", "show", "dev", ifname]))
    return stats


def netem_counters():
    return {direction: parse_netem_counters(text) for direction, text in qdisc_stats().items()}


def counter_delta(before, after, direction="rly->rcv"):
    a, b = before.get(direction) or {}, after.get(direction) or {}
    if not a or not b:
        return {}
    sent = b["packets"] - a["packets"]
    dropped = b["dropped"] - a["dropped"]
    return {"direction": direction, "packets_sent": sent, "packets_dropped": dropped,
            "drop_pct": 100.0 * dropped / (sent + dropped) if sent + dropped else None}


def parse_netem_counters(text):
    m = re.search(r"Sent (\d+) bytes (\d+) pkt \(dropped (\d+), overlimits (\d+)", text)
    if not m:
        return {}
    return {"bytes": int(m.group(1)), "packets": int(m.group(2)), "dropped": int(m.group(3))}


def ping(src_node, dst_ip, count=20, interval=0.05):
    out = run(nsexec(NODES[src_node]["ns"], ["ping", "-n", "-q", "-c", str(count), "-i", str(interval), dst_ip]),
              check=False, timeout=60)
    m = re.search(r"= ([\d.]+)/([\d.]+)/([\d.]+)/([\d.]+) ms", out)
    loss = re.search(r"([\d.]+)% packet loss", out)
    if not m:
        return {"ok": False, "output": out}
    result = {"ok": True, "min_ms": float(m.group(1)), "avg_ms": float(m.group(2)),
              "max_ms": float(m.group(3)), "mdev_ms": float(m.group(4)),
              "loss_pct": float(loss.group(1)) if loss else None}
    if result["min_ms"] <= 0.0:
        # ping times replies with CLOCK_REALTIME and clamps a negative trip
        # time to 0 ("time of day goes back"): a clock step, not a 0 ms
        # path. Such a sample says nothing about the RTT; measure_rtt skips
        # it. (Seen at 200 and 300 ms before clock_hold existed.)
        result.update(ok=False, reason="zero minimum RTT: CLOCK_REALTIME stepped during the sample")
    return result


def iperf3(udp_rate_mbit=None, seconds=3):
    """iperf3 across leg 2 in the relay->receiver direction (-R: the server
    in the relay namespace sends), the shaped direction."""
    server = subprocess.Popen(nsexec("cq-rly", ["iperf3", "-s", "-1", "-B", "10.10.2.2", "-p", "5201"]),
                              stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    try:
        time.sleep(0.3)
        argv = ["iperf3", "-c", "10.10.2.2", "-p", "5201", "-R", "-J", "-t", str(seconds)]
        if udp_rate_mbit:
            argv += ["-u", "-b", f"{udp_rate_mbit}M", "-l", "1200"]
        out = run(nsexec("cq-rcv", argv), check=False, timeout=seconds + 30)
    finally:
        try:
            server.wait(timeout=10)
        except subprocess.TimeoutExpired:
            server.kill()
    try:
        data = json.loads(out)
    except json.JSONDecodeError:
        return {"ok": False, "output": out[-2000:]}
    end = data.get("end", {})
    if udp_rate_mbit:
        # In -R mode "sum" can describe the sending side; prefer the
        # receiver's own summary when this iperf3 writes one.
        summ = end.get("sum_received") or end.get("sum", {})
        return {"ok": True, "protocol": "udp", "offered_mbit": udp_rate_mbit, "seconds": seconds,
                "summary": "sum_received" if "sum_received" in end else "sum",
                "received_mbit": summ.get("bits_per_second", 0) / 1e6,
                "lost_percent": summ.get("lost_percent", end.get("sum", {}).get("lost_percent"))}
    recv = end.get("sum_received", {})
    return {"ok": True, "protocol": "tcp", "received_mbit": recv.get("bits_per_second", 0) / 1e6,
            "retransmits": end.get("sum_sent", {}).get("retransmits")}


def measure_rtt(count=50, interval=0.02, rtt_ms=None, tolerance_pct=5.0, tries=3):
    """End-to-end idle RTT sender->relay->receiver: the sum of the minimum
    ping RTT of both legs. Minima, because averages add netem's per-packet
    timer jitter and, on lossy points, nothing else differs.

    The host is a 4-core laptop CPU whose hyperthreads are the lab's vCPUs:
    a burst of host activity can hold every ping of a one-second sample
    above the emulated delay (one sample at 20 ms read 21.07 ms, the next
    20.3 ms). When rtt_ms is given and a sample falls outside the
    tolerance, up to `tries` samples are taken and the per-leg minima over
    all of them are used; every sample is returned."""
    samples = []
    for _ in range(tries):
        leg1 = ping("snd", RELAY_IP["snd"], count, interval)
        leg2 = ping("rcv", RELAY_IP["rcv"], count, interval)
        samples.append({"leg1": leg1, "leg2": leg2})
        ok = [s for s in samples if s["leg1"].get("ok") and s["leg2"].get("ok")]
        if not ok:
            continue
        measured = min(s["leg1"]["min_ms"] for s in ok) + min(s["leg2"]["min_ms"] for s in ok)
        if not rtt_ms or abs(measured - rtt_ms) / rtt_ms * 100 <= tolerance_pct:
            return measured, samples
    ok = [s for s in samples if s["leg1"].get("ok") and s["leg2"].get("ok")]
    if not ok:
        return None, samples
    return min(s["leg1"]["min_ms"] for s in ok) + min(s["leg2"]["min_ms"] for s in ok), samples


def calibrate(rtt_ms, loss_pct, rate_mbit, tolerance_pct=5.0, max_steps=4):
    """Find the per-hop netem delay that gives the nominal RTT.

    netem's timers and the veth softirqs add about 50 us per hop on this
    host (a nominal 1 ms measured 1.211 ms, 20 ms measured 20.225 ms; P3 in
    docs/progress.md), which alone breaks the spec's +-5% check below
    a few ms. Start from RTT/4 and, while the measured RTT is outside the
    tolerance, correct the per-hop delay by a quarter of the error. The
    returned quarter_ms is always the last one measured."""
    quarter = rtt_ms / 4.0
    steps = []
    for step in range(max_steps):
        shape(rtt_ms, loss_pct, rate_mbit, quarter)
        measured, _ = measure_rtt(rtt_ms=rtt_ms, tolerance_pct=tolerance_pct)
        if measured is None:
            break
        error = (measured - rtt_ms) / rtt_ms * 100 if rtt_ms else 0.0
        steps.append({"quarter_ms": round(quarter, 4), "rtt_measured_ms": measured, "error_pct": round(error, 3)})
        if abs(error) <= tolerance_pct or step == max_steps - 1:
            break
        quarter = max(0.0, quarter - (measured - rtt_ms) / 4.0)
    shape(rtt_ms, loss_pct, rate_mbit, quarter)
    return {"nominal_quarter_ms": rtt_ms / 4.0, "quarter_ms": quarter, "steps": steps}


def verify(rtt_ms, loss_pct, rate_mbit, iperf=True):
    """Checks the spec asks for before a batch, on the emulation as it is
    now applied: ping RTT within +-5% of the nominal RTT, iperf3 TCP and UDP
    on the shaped leg, tc counters.

    The UDP test offers 90% of the rate limit for 5 s: at the full rate the
    queue grows (the limit counts Ethernet headers, iperf3's rate does not)
    and a short test then reports the queued tail inconsistently (one 3 s
    test at 1% loss reported 5.8%; netem's counters said 0.8%). The netem
    counter delta over the same test is recorded next to iperf3's figure."""
    measured, samples = measure_rtt(rtt_ms=rtt_ms)
    result = {"rtt_ms": rtt_ms, "loss_pct": loss_pct, "rate_mbit": rate_mbit,
              "ping_samples": samples}
    if measured is not None:
        result["rtt_measured_ms"] = measured
        result["rtt_error_pct"] = (measured - rtt_ms) / rtt_ms * 100 if rtt_ms else None
        result["rtt_within_5pct"] = abs(result["rtt_error_pct"]) <= 5.0 if rtt_ms else None
    if iperf:
        result["iperf3_tcp"] = iperf3()
        before = netem_counters()
        result["iperf3_udp"] = iperf3(udp_rate_mbit=round(0.9 * (rate_mbit or 1000), 3), seconds=5)
        result["iperf3_udp"]["netem"] = counter_delta(before, netem_counters())
    result["qdisc"] = qdisc_stats()
    return result


# --- Clock --------------------------------------------------------------------
#
# Two agents set the clock of the WSL2 VM, whose kernel every distro shares.
# WSL's own system distro (Azure Linux) runs chronyd with the Hyper-V PTP
# clock (/dev/ptp_hyperv, "PHC0") as its reference, so it slews the kernel
# clock toward the Windows clock. Ubuntu's systemd-timesyncd steps the same
# clock toward NTP time (ntp.ubuntu.com). On the lab host the two references
# differed by about half a second, so the agents fought: CLOCK_REALTIME was
# stepped back by ~0.5 s every ~32 s (timesyncd's poll interval), chronyd
# slewed it forward again by moving the kernel tick between 10115 and 10577
# (nominal 10000), and CLOCK_MONOTONIC ran 1.6-1.8% fast against the host's
# QueryPerformanceCounter over 60 s; CLOCK_MONOTONIC_RAW agreed with it.
# netem's delay and rate, the TCP stack and quic-go all time themselves with
# CLOCK_MONOTONIC, so the emulated link itself ran a varying few percent
# fast. (Found with ftrace's sys_enter_clock_adjtime event; chronyc in the
# system distro then reported 0.27 ppm once timesyncd was gone.)
#
# clock_hold() leaves WSL's chronyd as the only agent for the campaign: it
# stops and masks timesyncd until clock_release() or the next boot, then
# waits until CLOCK_MONOTONIC runs at the raw rate again. Separately, the
# timing marks use CLOCK_MONOTONIC_RAW (src/benchtiming), so no step or slew
# can distort a measured interval, and every run records how the clocks
# behaved (bench.py clock_check).

CLOCK_STATE_FILE = "/run/croc-bench-clock.json"
HV_TIMESYNC_IMPLICIT = "/sys/module/hv_utils/parameters/timesync_implicit"
TIMESYNCD = "systemd-timesyncd"


class _Timeval(ctypes.Structure):
    _fields_ = [("tv_sec", ctypes.c_long), ("tv_usec", ctypes.c_long)]


class _Timex(ctypes.Structure):
    """glibc's struct timex (x86_64)."""
    _fields_ = [("modes", ctypes.c_uint), ("offset", ctypes.c_long), ("freq", ctypes.c_long),
                ("maxerror", ctypes.c_long), ("esterror", ctypes.c_long), ("status", ctypes.c_int),
                ("constant", ctypes.c_long), ("precision", ctypes.c_long), ("tolerance", ctypes.c_long),
                ("time", _Timeval), ("tick", ctypes.c_long), ("ppsfreq", ctypes.c_long),
                ("jitter", ctypes.c_long), ("shift", ctypes.c_int), ("stabil", ctypes.c_long),
                ("jitcnt", ctypes.c_long), ("calcnt", ctypes.c_long), ("errcnt", ctypes.c_long),
                ("stbcnt", ctypes.c_long), ("tai", ctypes.c_int), ("_reserved", ctypes.c_int * 11)]


def _adjtimex_read():
    """The kernel's time discipline (adjtimex with modes 0 changes nothing)."""
    tx = _Timex()
    libc = ctypes.CDLL(ctypes.util.find_library("c"), use_errno=True)
    state = libc.adjtimex(ctypes.byref(tx))
    if state < 0:
        err = ctypes.get_errno()
        raise OSError(err, f"adjtimex: {os.strerror(err)}")
    return state, tx


def clock_state():
    """The kernel's time discipline and the agents that may drive it."""
    state, tx = _adjtimex_read()
    try:
        with open(HV_TIMESYNC_IMPLICIT) as f:
            implicit = f.read().strip()
    except OSError:
        implicit = None
    return {"tick": tx.tick, "freq_ppm": round(tx.freq / 65536.0, 3), "offset": tx.offset,
            "status": f"0x{tx.status:x}", "adjtimex_state": state,
            "hv_timesync_implicit": implicit,
            "timesyncd": run(["systemctl", "is-active", TIMESYNCD], check=False).strip(),
            "host_offset_ms": host_offset_ms(), "held": os.path.exists(CLOCK_STATE_FILE)}


def clock_rate(seconds=5.0):
    """Elapsed CLOCK_MONOTONIC over CLOCK_MONOTONIC_RAW during an idle
    interval, and how far CLOCK_REALTIME stepped: 1.0 and 0.0 ms for a
    clock that nothing disturbs."""
    def sample():
        return (time.clock_gettime(time.CLOCK_MONOTONIC), time.clock_gettime(time.CLOCK_MONOTONIC_RAW),
                time.time())
    m0, r0, w0 = sample()
    time.sleep(seconds)
    m1, r1, w1 = sample()
    return {"seconds_raw": round(r1 - r0, 6), "monotonic_over_raw": round((m1 - m0) / (r1 - r0), 6),
            "realtime_minus_monotonic_ms": round(((w1 - w0) - (m1 - m0)) * 1000, 3)}


HOST_PTP = "/dev/ptp_hyperv"


def host_offset_ms():
    """Windows clock minus CLOCK_REALTIME, from the Hyper-V PTP clock that
    WSL's chronyd follows; None outside Hyper-V."""
    try:
        fd = os.open(HOST_PTP, os.O_RDONLY)
    except OSError:
        return None
    try:
        clock_id = ((~fd) << 3) | 3  # FD_TO_CLOCKID
        return round((time.clock_gettime(clock_id) - time.time()) * 1000, 3)
    finally:
        os.close(fd)


def clock_settle(window=10.0, need=3, tolerance=1e-4, offset_ms=2.0, max_wait=600.0):
    """Wait until `need` consecutive windows show CLOCK_MONOTONIC within
    `tolerance` of the raw rate, no realtime step over 1 ms, and the clock
    within `offset_ms` of the host clock. The last condition matters: after
    timesyncd's last step chronyd needs a few of its 8 s polls before it
    slews the difference (up to ~0.5 s) back, at up to a few percent, so a
    clock can look steady for 30 s and then run 0.7% fast for a minute."""
    windows, good = [], 0
    deadline = time.monotonic() + max_wait
    while time.monotonic() < deadline:
        w = clock_rate(window)
        w["tick"] = _adjtimex_read()[1].tick
        w["host_offset_ms"] = host_offset_ms()
        windows.append(w)
        steady = (abs(w["monotonic_over_raw"] - 1) <= tolerance and abs(w["realtime_minus_monotonic_ms"]) <= 1.0
                  and (w["host_offset_ms"] is None or abs(w["host_offset_ms"]) <= offset_ms))
        if steady:
            good += 1
            if good >= need:
                return {"settled": True, "windows": windows}
        else:
            good = 0
    return {"settled": False, "windows": windows}


def clock_hold():
    """Leave WSL's chronyd as the only clock agent for a campaign: stop and
    mask Ubuntu's systemd-timesyncd (--runtime: until clock_release() or the
    next boot; the mask also blocks its D-Bus activation), then wait for the
    clock to settle. The state found is saved to CLOCK_STATE_FILE for
    clock_release(); holding a held clock only re-checks that it is settled."""
    if os.path.exists(CLOCK_STATE_FILE):
        with open(CLOCK_STATE_FILE) as f:
            saved = json.load(f)
        saved["recheck"] = clock_settle()
        return saved
    before = clock_state()
    saved = {"before": before, "at": datetime.datetime.now(datetime.timezone.utc).isoformat(timespec="seconds")}
    with open(CLOCK_STATE_FILE, "w") as f:
        json.dump(saved, f)
    run(["systemctl", "stop", TIMESYNCD], check=False)
    run(["systemctl", "mask", "--runtime", TIMESYNCD], check=False)
    saved["settle"] = clock_settle()
    saved["after"] = clock_state()
    with open(CLOCK_STATE_FILE, "w") as f:
        json.dump(saved, f)
    return saved


def clock_release():
    """Give the clock back to the agents that drove it before clock_hold()."""
    if not os.path.exists(CLOCK_STATE_FILE):
        return None
    with open(CLOCK_STATE_FILE) as f:
        before = json.load(f)["before"]
    run(["systemctl", "unmask", "--runtime", TIMESYNCD], check=False)
    if before.get("timesyncd") == "active":
        run(["systemctl", "start", TIMESYNCD], check=False)
    os.remove(CLOCK_STATE_FILE)
    return clock_state()


# --- Page-cache writeback -----------------------------------------------------
#
# The receiver writes every file it gets to disk, through the page cache. On
# the lab host an HTCondor install (condor.service, enabled) runs
# /usr/libexec/condor/linux_kernel_tuning each time condor_master starts,
# which writes vm.dirty_bytes = 100000000 and records it in
# /etc/sysctl.d/99-htcondor.conf. The kernel cannot apply a byte limit to a
# memory cgroup directly; it scales it by the cgroup's share of the
# available memory (mm/page-writeback.c, domain_dirty_limits). A node with
# MemoryMax=2G on this 11.5 GiB host therefore gets about 18 MB of dirty and
# under-writeback pages, and background writeback starts at half of that.
# Above the limit balance_dirty_pages() makes the writing thread wait for the
# disk. A receiver at 100 Mbit/s reaches it after about 20 MB, so every
# larger transfer measured the WSL virtual disk as well as the network. It
# was found when E7 (1 GiB at 1 Gbit/s) ran at 22-39 MB/s for both systems
# while the receiver's cgroup sat at 18 MB dirty plus writeback.
#
# writeback_hold() puts the kernel's defaults back for a campaign
# (vm.dirty_ratio 20, vm.dirty_background_ratio 10; writing a ratio clears
# the matching byte limit), which gives each node about 400 MB before
# throttling and 200 MB before background writeback. writeback_release()
# restores the values found. A condor_master restart during a campaign
# writes the byte limit again. That happened on 14/12: Windows went into
# Modern Standby, and when the VM resumed with its clock 49 minutes behind,
# condor_master restarted and re-ran its tuning. So bench.py checks the hold
# before every run and puts it back (writeback_reapply), every run records
# writeback_check() at its end, and analyze.py leaves out a run that ended
# with the hold gone.

WRITEBACK_STATE_FILE = "/run/croc-bench-writeback.json"
WRITEBACK_KEYS = ("vm.dirty_bytes", "vm.dirty_background_bytes", "vm.dirty_ratio", "vm.dirty_background_ratio")
WRITEBACK_HELD = {"vm.dirty_ratio": 20, "vm.dirty_background_ratio": 10}


def writeback_state():
    return {key: run(["sysctl", "-n", key], check=False).strip() for key in WRITEBACK_KEYS}


def writeback_check():
    """Whether the writeback hold is still in force, read straight from
    /proc/sys (cheap enough for every run)."""
    now = {}
    for key in WRITEBACK_KEYS:
        try:
            with open("/proc/sys/" + key.replace(".", "/")) as f:
                now[key] = int(f.read().strip())
        except (OSError, ValueError):
            now[key] = None
    held = all(now.get(key) == value for key, value in WRITEBACK_HELD.items())
    held = held and now.get("vm.dirty_bytes") == 0 and now.get("vm.dirty_background_bytes") == 0
    return dict(now, ok=held)


def writeback_hold():
    """Kernel-default dirty-page limits for a campaign; the values found are
    saved to WRITEBACK_STATE_FILE for writeback_release(). Holding a held
    state only reports it."""
    if os.path.exists(WRITEBACK_STATE_FILE):
        with open(WRITEBACK_STATE_FILE) as f:
            saved = json.load(f)
        saved["now"] = writeback_state()
        return saved
    saved = {"before": writeback_state(),
             "at": datetime.datetime.now(datetime.timezone.utc).isoformat(timespec="seconds")}
    with open(WRITEBACK_STATE_FILE, "w") as f:
        json.dump(saved, f)
    for key, value in WRITEBACK_HELD.items():
        run(["sysctl", "-qw", f"{key}={value}"])
    saved["after"] = writeback_state()
    with open(WRITEBACK_STATE_FILE, "w") as f:
        json.dump(saved, f)
    return saved


def writeback_reapply():
    """Write the held limits again after something undid them during a
    hold. WRITEBACK_STATE_FILE keeps the values found before the hold, so
    writeback_release() still restores those."""
    for key, value in WRITEBACK_HELD.items():
        run(["sysctl", "-qw", f"{key}={value}"])
    return writeback_check()


def writeback_release():
    """Restore the dirty-page limits that writeback_hold() found. Of each
    byte/ratio pair only one is in force; writing it clears the other."""
    if not os.path.exists(WRITEBACK_STATE_FILE):
        return None
    with open(WRITEBACK_STATE_FILE) as f:
        before = json.load(f)["before"]
    for bytes_key, ratio_key in (("vm.dirty_bytes", "vm.dirty_ratio"),
                                 ("vm.dirty_background_bytes", "vm.dirty_background_ratio")):
        if before.get(bytes_key, "0") not in ("", "0"):
            run(["sysctl", "-qw", f"{bytes_key}={before[bytes_key]}"], check=False)
        elif before.get(ratio_key):
            run(["sysctl", "-qw", f"{ratio_key}={before[ratio_key]}"], check=False)
    os.remove(WRITEBACK_STATE_FILE)
    return writeback_state()


# --- Page cache and the host's memory -------------------------------------------
#
# Under WSL2 the VM's memory, page cache included, is memory that Windows has
# committed to the VM. Windows gets it back only when Linux frees it (free
# page reporting; dmesg: "Free page reporting enabled"), and Linux frees clean
# page cache only under its own memory pressure, which the VM (11.8 GB) reaches
# long after the host has run out. On 14/12 the host's commit limit was
# 41.8 GB, of which Windows and its applications held about 32 GB with the VM
# idle. The AC-6-lab run read and wrote a 5 GiB file; the VM grew with the
# page cache, Windows ran out of commit ("Your system is low on virtual
# memory" at 13:42:37Z) and the VM stopped four seconds later, in the middle
# of the run (benchmark/results/invalid/README.md, section "Bộ nhớ của máy
# Windows"). Reading 2 GiB into the cache and dropping it again moved the
# host's commit charge from 31.9 GB to 35.7 GB and back to 32.5 GB within
# 40 s.
#
# drop_page_cache() writes back dirty pages and drops the clean page cache of
# the whole VM. bench.py calls it before every run and acceptance.py before
# every lab transfer, so during a run the cache of each node is bounded by its
# MemoryMax (2 GiB), and every run of both systems starts with its dataset out
# of the cache. bench.py also drops a dataset's pages while it writes or
# hashes it (evict).
#
# Only under WSL2. On a native Linux host the page cache is the machine's own
# memory, and dropping it would make every run read its dataset from the disk,
# which would then be part of what is measured; there drop_page_cache() does
# nothing and returns None.

WSL2 = "microsoft" in platform.release().lower()


def meminfo_mib(key):
    try:
        with open("/proc/meminfo") as f:
            for line in f:
                if line.startswith(key + ":"):
                    return int(line.split()[1]) // 1024
    except (OSError, ValueError, IndexError):
        pass
    return None


def drop_page_cache():
    """Under WSL2: sync, then drop the clean page cache (vm.drop_caches = 1).
    Returns the time it took and the size of the page cache before and after,
    in MiB. Elsewhere it does nothing and returns None (see above)."""
    if not WSL2:
        return None
    t0 = time.monotonic()
    before = meminfo_mib("Cached")
    os.sync()
    with open("/proc/sys/vm/drop_caches", "w") as f:
        f.write("1\n")
    return {"ms": round((time.monotonic() - t0) * 1000, 1), "cached_mib_before": before,
            "cached_mib_after": meminfo_mib("Cached")}


def environment():
    """What the spec asks to record before each batch."""
    env = {
        "kernel": platform.release(),
        "machine": platform.machine(),
        "cpu_model": "",
        "cpu_count": os.cpu_count(),
        "wsl2": WSL2,
    }
    try:
        with open("/proc/cpuinfo") as f:
            for line in f:
                if line.startswith("model name"):
                    env["cpu_model"] = line.split(":", 1)[1].strip()
                    break
    except OSError:
        pass
    env["host"] = {}
    for key in ("sys_vendor", "product_name"):  # on EC2: "Amazon EC2" and the instance type
        try:
            with open(f"/sys/class/dmi/id/{key}") as f:
                env["host"][key] = f.read().strip()
        except OSError:
            env["host"][key] = None
    env["host"]["mem_total_mib"] = meminfo_mib("MemTotal")
    env["thread_siblings"] = {}
    for cpu in range(os.cpu_count() or 0):
        try:
            with open(f"/sys/devices/system/cpu/cpu{cpu}/topology/thread_siblings_list") as f:
                env["thread_siblings"][f"cpu{cpu}"] = f.read().strip()
        except OSError:
            pass
    env["node_cpus"] = NODE_CPUS or "shared: the nodes are not pinned and share every CPU"
    for key in ("net.ipv4.tcp_congestion_control", "net.core.rmem_max", "net.core.wmem_max",
                "net.ipv4.tcp_rmem", "net.ipv4.tcp_wmem", "net.core.default_qdisc"):
        env[key] = run(["sysctl", "-n", key], check=False).strip()
        env[key + "@cq-rly"] = run(nsexec("cq-rly", ["sysctl", "-n", key]), check=False).strip()
    env["quic_go_congestion_control"] = "Reno (quic-go v0.66.0; from 2026-12-17 patched, see third_party/quic-go/CROC-QUIC-PATCH.md)"
    env["ethtool_k"] = {}
    for _, (ns1, if1, _), (ns2, if2, _) in LINKS:
        for ns, ifname in ((ns1, if1), (ns2, if2)):
            out = run(nsexec(ns, ["ethtool", "-k", ifname]), check=False)
            env["ethtool_k"][f"{ns}/{ifname}"] = {
                k: v for k, v in re.findall(
                    r"^(tcp-segmentation-offload|generic-segmentation-offload|generic-receive-offload|"
                    r"tx-udp-segmentation|rx-udp-gro-forwarding): (\w+)", out, re.M)}
    env["mtu"] = {ifname: run(nsexec(ns, ["cat", f"/sys/class/net/{ifname}/mtu"]), check=False).strip()
                  for _, (ns, ifname, _), _ in LINKS}
    env["tools"] = {name: shutil.which(name) for name in ("tc", "iperf3", "tcpdump", "nft", "ethtool")}
    env["clock"] = clock_state()
    env["clock_rate_5s"] = clock_rate(5.0)
    env["writeback"] = dict(writeback_state(), held=os.path.exists(WRITEBACK_STATE_FILE))
    return env


if __name__ == "__main__":
    import argparse

    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = parser.add_subparsers(dest="cmd", required=True)
    p_up = sub.add_parser("up")
    p_up.add_argument("--offload", action="store_true")
    sub.add_parser("down")
    p_shape = sub.add_parser("shape")
    p_shape.add_argument("rtt_ms", type=float)
    p_shape.add_argument("loss_pct", type=float)
    p_shape.add_argument("rate_mbit", type=float)
    p_verify = sub.add_parser("verify")
    p_verify.add_argument("rtt_ms", type=float)
    p_verify.add_argument("loss_pct", type=float)
    p_verify.add_argument("rate_mbit", type=float)
    sub.add_parser("env")
    sub.add_parser("clock", help="print the clock discipline and a 5 s rate check")
    sub.add_parser("clock-hold", help="stop the time-sync agents for a campaign")
    sub.add_parser("clock-release", help="restore the time-sync agents")
    sub.add_parser("writeback-hold", help="kernel-default dirty-page limits for a campaign")
    sub.add_parser("writeback-release", help="restore the dirty-page limits found by writeback-hold")
    args = parser.parse_args()
    if args.cmd == "clock":
        print(json.dumps({"state": clock_state(), "rate": clock_rate(5.0)}, indent=2))
    elif args.cmd == "clock-hold":
        print(json.dumps(clock_hold(), indent=2))
    elif args.cmd == "clock-release":
        print(json.dumps(clock_release(), indent=2))
    elif args.cmd == "writeback-hold":
        print(json.dumps(writeback_hold(), indent=2))
    elif args.cmd == "writeback-release":
        print(json.dumps(writeback_release(), indent=2))
    elif args.cmd == "up":
        up(offload=args.offload)
    elif args.cmd == "down":
        down()
    elif args.cmd == "shape":
        shape(args.rtt_ms, args.loss_pct, args.rate_mbit)
    elif args.cmd == "verify":
        print(json.dumps(verify(args.rtt_ms, args.loss_pct, args.rate_mbit), indent=2))
    elif args.cmd == "env":
        print(json.dumps(environment(), indent=2))
