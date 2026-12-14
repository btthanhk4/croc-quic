#!/usr/bin/env python3
"""Job queue of the lab host: acceptance runs and experiments, one after
another, unattended.

    sudo server_queue.py run       what cq-queue.service runs
    sudo server_queue.py status    which jobs are done, running and left

The jobs are read from CQ_JOBS (default /etc/cq-queue/jobs, installed from
benchmark/harness/server-queue.jobs), one per line, "#" starting a comment:

    <id>  acceptance  <AC> ...   benchmark/acceptance/acceptance.py <AC> ...
    <id>  pcapcheck              benchmark/acceptance/quic_pcap_check.py
    <id>  campaign    <EXP>      benchmark/harness/campaign.sh <EXP>

The file is read again before each job, so a job added at the end is picked
up by the queue that is running.

A job whose results are already complete on this host is skipped, so the
queue can start over at any time and carry on where it stopped. The service
is enabled, so it starts again after a reboot, and bench.py --resume
continues an experiment batch that was cut short. A job counts as done when:

- acceptance: every AC has a result.json checked on this host (at CQ_SINCE
  or later), passed or not;
- pcapcheck: RFC-pcap/result.json was written after the newest AC-2 capture,
  and that capture was made on this host (the job waits for it);
- campaign: the newest batch of the experiment was made by the current
  binaries and configuration and holds every planned run (the test of
  bench.py --resume).

A job that ends without being done is tried once more at once, then left for
the next start of the queue.

The queue waits while cq-driver.service (the transient unit that started the
campaign) or any other lab run is active. While its jobs run, the public
relay, Docker and the periodic timers are stopped and snap auto-refresh is
held, so that none of them runs in the middle of a measurement. What was
running is started again when the queue ends, however it ends short of
SIGKILL. Stop the queue with `systemctl stop cq-queue`: systemd then stops
the job too, and bench.py and campaign.sh clean up after themselves.

The queue also makes BENCH_USER linger (loginctl enable-linger), and leaves
it so: otherwise systemd-logind deletes the timing marks of the run being
measured, which are BENCH_USER's files in /dev/shm, each time an SSH login of
that user ends (bench.py, "Host events").
"""
import datetime
import fcntl
import glob
import hashlib
import json
import math
import os
import shutil
import signal
import subprocess
import sys
import time

# bench.py is imported from the repo to judge the batches: no __pycache__ there.
sys.dont_write_bytecode = True
REPO = os.environ.get("CQ_REPO", "/home/ubuntu/croc-quic")
JOBS = os.environ.get("CQ_JOBS", "/etc/cq-queue/jobs")
LOGDIR = os.environ.get("CQ_LOGDIR", "/root/logs")
# Results checked before this time were made elsewhere (the laptop lab).
SINCE = os.environ.get("CQ_SINCE", "2026-12-14T15:00:00+00:00")
os.environ.setdefault("BENCH_USER", "ubuntu")
os.environ.setdefault("PYTHONDONTWRITEBYTECODE", "1")
USER = os.environ["BENCH_USER"]
WORK = os.environ.get("BENCH_WORK", f"/home/{USER}/cqbench")
ACCEPTANCE = os.path.join(REPO, "benchmark", "results", "acceptance")
RAW = os.path.join(REPO, "benchmark", "results", "raw")
ACCEPTANCE_SEED = 424242  # acceptance.py SEED
STATE = "/run/cq-queue.json"
LOCK = "/run/cq-queue.lock"
# What the queue stopped, kept on disk so that a runner that dies without
# starting it again (SIGKILL, power loss) leaves the work to the next one.
PAUSED = "/var/lib/cq-queue/paused.json"
QUEUE_LOG = os.path.join(LOGDIR, "queue.log")
KINDS = ("acceptance", "pcapcheck", "campaign")
ATTEMPTS = 2
POLL_S = 60

# Stopped while the jobs run, and started again afterwards if they were running.
TIMERS = ["apt-daily.timer", "apt-daily-upgrade.timer", "fwupd-refresh.timer", "sysstat-collect.timer",
          "sysstat-summary.timer", "sysstat-rotate.timer", "motd-news.timer", "man-db.timer",
          "dpkg-db-backup.timer", "logrotate.timer", "update-notifier-download.timer",
          "update-notifier-motd.timer", "systemd-tmpfiles-clean.timer", "fstrim.timer", "e2scrub_all.timer",
          "xfs_scrub_all.timer", "apport-autoreport.timer", "snapd.snap-repair.timer", "ua-timer.timer"]
SERVICES = ["croc-quic.service", "docker.socket", "docker.service", "containerd.service"]
# The queue does not start a job while one of these units is active or one of
# these programs is running (another run owns the lab).
WAIT_FOR_UNITS = ["cq-driver.service"]
LAB_PROGRAMS = {"bench.py", "diag.py", "stall_probe.py", "acceptance.py", "campaign.sh", "quic_pcap_check.py"}


def now():
    return datetime.datetime.now(datetime.timezone.utc).isoformat(timespec="seconds")


def parse_time(value):
    try:
        t = datetime.datetime.fromisoformat(value)
    except (TypeError, ValueError):
        return None
    return t if t.tzinfo else t.replace(tzinfo=datetime.timezone.utc)


SINCE_T = parse_time(SINCE)


def log(message):
    line = f"=== {now()} {message}"
    print(line, flush=True)
    os.makedirs(LOGDIR, exist_ok=True)
    with open(QUEUE_LOG, "a") as f:
        f.write(line + "\n")


def set_state(**state):
    state["updated"] = now()
    with open(STATE + ".tmp", "w") as f:
        json.dump(state, f)
    os.replace(STATE + ".tmp", STATE)


def read_state():
    try:
        with open(STATE) as f:
            return json.load(f)
    except (OSError, ValueError):
        return {}


def read_jobs():
    jobs = []
    with open(JOBS) as f:
        for n, line in enumerate(f, 1):
            words = line.split("#", 1)[0].split()
            if not words:
                continue
            if len(words) < 2 or words[1] not in KINDS or (words[1] != "pcapcheck" and len(words) < 3):
                raise SystemExit(f"{JOBS}:{n}: expected '<id> acceptance|pcapcheck|campaign <args>'")
            jobs.append({"id": words[0], "kind": words[1], "args": words[2:]})
    return jobs


# --- What is done ------------------------------------------------------------

def acceptance_result(ac):
    """(checked time, pass) of ac's result.json if it was checked on this
    host, else (None, None)."""
    try:
        with open(os.path.join(ACCEPTANCE, ac, "result.json")) as f:
            result = json.load(f)
    except (OSError, ValueError):
        return None, None
    checked = parse_time(result.get("checked"))
    if checked is None or checked < SINCE_T:
        return None, None
    return checked, result.get("pass")


def pcapcheck_state():
    """'done', 'pending', or 'blocked' (no AC-2 capture from this host yet)."""
    checked, _ = acceptance_result("AC-2")
    if checked is None:
        return "blocked"
    path = os.path.join(ACCEPTANCE, "RFC-pcap", "result.json")
    if os.path.exists(path) and datetime.datetime.fromtimestamp(
            os.path.getmtime(path), datetime.timezone.utc) >= checked:
        return "done"
    return "pending"


_bench = None
_digests = None


def bench():
    global _bench
    if _bench is None:
        sys.path.insert(0, os.path.join(REPO, "benchmark", "harness"))
        import bench as module
        _bench = module
    return _bench


def binary_digests():
    """sha256 of the two measured binaries, read once: they do not change
    while the queue runs, and hashing them every minute would be disk I/O
    during the measurements."""
    global _digests
    if _digests is None:
        _digests = {}
        for name, path in bench().BIN.items():
            h = hashlib.sha256()
            try:
                with open(path, "rb") as f:
                    for block in iter(lambda: f.read(1 << 20), b""):
                        h.update(block)
                _digests[name] = h.hexdigest()
            except OSError:
                _digests[name] = None
    return _digests


def experiment_state(exp):
    """(complete, planned runs present, planned runs, batch) of the newest
    batch of exp, judged as bench.py --resume judges it, without writing
    anything (bench.find_resumable rewrites runs.jsonl, which a running batch
    is appending to)."""
    b = bench()
    cfg = b.load_config(exp)
    order = b.plan(cfg)
    planned = {r["order"] for r in order}
    dirs = sorted(d for d in glob.glob(os.path.join(RAW, exp, "*")) if os.path.isdir(d))
    if not dirs:
        return False, 0, len(order), None
    batch = os.path.basename(dirs[-1])
    try:
        with open(os.path.join(dirs[-1], "batch.json")) as f:
            meta = json.load(f)
    except (OSError, ValueError):
        return False, 0, len(order), batch
    made_by = meta.get("binaries") or {}
    if meta.get("config_hash") != b.config_hash(cfg) or any(
            (made_by.get(name) or {}).get("sha256") != digest for name, digest in binary_digests().items()):
        return False, 0, len(order), f"{batch} (other binaries or configuration: a new batch will start)"
    runs = b.load_runs_file(os.path.join(dirs[-1], "runs.jsonl"))
    present = {r["order"] for r in runs if r.get("order", -1) >= 0}
    cap = math.ceil(b.REPLACEMENT_SHARE * sum(1 for r in order if b.is_measured(r)))
    used = sum(1 for r in runs if r.get("replaces") is not None)
    complete = present >= planned and (not b.pending_replacements(runs) or used >= cap)
    return complete, len(present & planned), len(order), batch


def job_done(job):
    if job["kind"] == "acceptance":
        return all(acceptance_result(ac)[0] is not None for ac in job["args"])
    if job["kind"] == "pcapcheck":
        return pcapcheck_state() == "done"
    return all(experiment_state(exp)[0] for exp in job["args"])


def job_ready(job):
    return job["kind"] != "pcapcheck" or pcapcheck_state() != "blocked"


# --- The lab and the host ----------------------------------------------------

def unit_active(unit):
    return subprocess.run(["systemctl", "is-active", "--quiet", unit]).returncode == 0


def lab_processes():
    """[(pid, argv)] of the programs that use the lab, other than this one."""
    found = []
    for pid in os.listdir("/proc"):
        if not pid.isdigit() or int(pid) == os.getpid():
            continue
        try:
            with open(f"/proc/{pid}/cmdline", "rb") as f:
                argv = [a.decode(errors="replace") for a in f.read().split(b"\0") if a]
        except OSError:
            continue
        if any(os.path.basename(a) in LAB_PROGRAMS for a in argv):
            found.append((int(pid), argv))
    return found


def lab_busy():
    for unit in WAIT_FOR_UNITS:
        if unit_active(unit):
            return f"{unit} is active"
    procs = lab_processes()
    if procs:
        return "lab in use by pid " + ", ".join(f"{pid} ({' '.join(argv)[:60]})" for pid, argv in procs[:2])
    return None


def load_paused():
    try:
        with open(PAUSED) as f:
            return json.load(f)
    except (OSError, ValueError):
        return None


def pause():
    """Stop what must not run during a measurement; return (and keep on
    disk) what to start again, with what an earlier runner left stopped."""
    before = load_paused() or {"units": [], "snap_hold": False}
    units = [u for u in TIMERS + SERVICES if unit_active(u)]
    if units:
        subprocess.run(["systemctl", "stop", *units], check=False)
    held = bool(shutil.which("snap")) and subprocess.run(
        ["snap", "refresh", "--hold=48h"], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL).returncode == 0
    log(f"stopped: {' '.join(units) or 'nothing'}; snap auto-refresh {'held' if held else 'not held'}")
    known = TIMERS + SERVICES
    paused = {"units": sorted(set(before["units"]) | set(units), key=lambda u: known.index(u) if u in known else 0),
              "snap_hold": held or before["snap_hold"]}
    os.makedirs(os.path.dirname(PAUSED), exist_ok=True)
    with open(PAUSED + ".tmp", "w") as f:
        json.dump(paused, f)
    os.replace(PAUSED + ".tmp", PAUSED)
    return paused


def unpause(paused):
    if paused["units"]:
        subprocess.run(["systemctl", "start", *paused["units"]], check=False)
    if paused["snap_hold"]:
        subprocess.run(["snap", "refresh", "--unhold"], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    if os.path.exists(PAUSED):
        os.remove(PAUSED)
    log(f"started again: {' '.join(paused['units']) or 'nothing'}"
        f"{'; snap auto-refresh released' if paused['snap_hold'] else ''}")


def execute(job):
    env = dict(os.environ)
    if job["kind"] == "acceptance":
        cmd = ["timeout", "3h", "python3", "benchmark/acceptance/acceptance.py", *job["args"]]
    elif job["kind"] == "pcapcheck":
        cmd = ["timeout", "30m", "python3", "benchmark/acceptance/quic_pcap_check.py"]
    else:
        cmd = ["bash", "benchmark/harness/campaign.sh", *job["args"]]
        env.update(CLEAN_DATASETS="1", CAMPAIGN_LOG=os.path.join(LOGDIR, "campaign.log"),
                   EXP_TIMEOUT=os.environ.get("EXP_TIMEOUT", "6h"))
    with open(os.path.join(LOGDIR, f"queue-{job['id']}.log"), "a") as out:
        out.write(f"=== {now()} {' '.join(cmd)}\n")
        out.flush()
        rc = subprocess.run(cmd, cwd=REPO, env=env, stdin=subprocess.DEVNULL, stdout=out,
                            stderr=subprocess.STDOUT).returncode
        out.write(f"=== {now()} exit {rc}\n")
    if job["kind"] == "acceptance":
        # As the driver does: keep each run's environment, free the disk.
        env_file = os.path.join(ACCEPTANCE, "environment.json")
        if os.path.exists(env_file):
            os.replace(env_file, os.path.join(ACCEPTANCE, f"environment-{job['id']}.json"))
        for path in [os.path.join(WORK, "data", f"seed{ACCEPTANCE_SEED}"), os.path.join(WORK, "recv-acceptance"),
                     *glob.glob(os.path.join(WORK, "recv-ac*"))]:
            shutil.rmtree(path, ignore_errors=True)
    subprocess.run(["chown", "-R", f"{USER}:{USER}", os.path.join(REPO, "benchmark", "results"), WORK],
                   check=False)
    return rc


# --- Commands ------------------------------------------------------------------

def run():
    lock = open(LOCK, "w")
    try:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
    except BlockingIOError:
        print("another queue runner is active", file=sys.stderr)
        return 0
    signal.signal(signal.SIGTERM, lambda *_: sys.exit(143))
    signal.signal(signal.SIGHUP, lambda *_: sys.exit(129))
    jobs = read_jobs()  # a malformed file fails now, not after hours of waiting
    log(f"queue start: {len(jobs)} jobs in {JOBS}")
    lingers = subprocess.run(["loginctl", "enable-linger", USER], stdout=subprocess.DEVNULL,
                             stderr=subprocess.DEVNULL).returncode == 0
    log(f"loginctl enable-linger {USER}: {'done' if lingers else 'FAILED'}")
    tries, waiting, wait_since, stopped = {}, None, None, False
    paused = load_paused()  # left stopped by a runner that did not finish
    try:
        while True:
            busy = lab_busy()
            if busy:
                reason = busy.split(" (")[0]
                if reason != waiting:
                    waiting, wait_since = reason, now()
                    log(f"waiting: {busy}")
                set_state(phase="waiting", reason=busy, since=wait_since)
                time.sleep(POLL_S)
                continue
            waiting = None
            todo = [j for j in read_jobs()
                    if tries.get(j["id"], 0) < ATTEMPTS and job_ready(j) and not job_done(j)]
            if not todo:
                break
            job = todo[0]
            if not stopped:
                paused, stopped = pause(), True
            tries[job["id"]] = tries.get(job["id"], 0) + 1
            set_state(phase="running", job=job["id"], attempt=tries[job["id"]], since=now())
            log(f"{job['id']} start (attempt {tries[job['id']]}): {job['kind']} {' '.join(job['args'])}")
            rc = execute(job)
            log(f"{job['id']} exit {rc}: {'done' if job_done(job) else 'NOT done'}")
        left = [j["id"] for j in read_jobs() if not job_done(j)]
        log("queue finished: " + (f"not done: {' '.join(left)}" if left else "every job done"))
        set_state(phase="finished", not_done=left, since=now())
    finally:
        if paused is not None:
            unpause(paused)
    return 0


def status():
    state = read_state()
    print(f"cq-queue.service: {'active' if unit_active('cq-queue.service') else 'not active'}; "
          f"cq-driver.service: {'active' if unit_active('cq-driver.service') else 'not active'}")
    phase = state.get("phase")
    if phase == "waiting":
        print(f"queue: waiting since {state.get('since')}: {state.get('reason')}")
    elif phase == "running":
        print(f"queue: running {state.get('job')} (attempt {state.get('attempt')}) since {state.get('since')}")
    elif phase:
        print(f"queue: {phase} at {state.get('since')}" +
              (f"; not done: {' '.join(state['not_done'])}" if state.get("not_done") else ""))
    procs = lab_processes()
    print()
    print(f"{'job':14s} {'what':32s} {'state':9s} progress")
    hours_left = 0.0
    for job in read_jobs():
        what = f"{job['kind']} {' '.join(job['args'])}"
        running = False
        if job["kind"] == "acceptance":
            running = any(os.path.basename(a) == "acceptance.py" and set(job["args"]) & set(argv)
                          for _, argv in procs for a in argv)
            results = [acceptance_result(ac) for ac in job["args"]]
            progress = ", ".join(f"{ac} {'-' if t is None else ('PASS' if ok else 'FAIL')}"
                                 for ac, (t, ok) in zip(job["args"], results))
            done = all(t is not None for t, _ in results)
        elif job["kind"] == "pcapcheck":
            running = any(os.path.basename(a) == "quic_pcap_check.py" for _, argv in procs for a in argv)
            st = pcapcheck_state()
            progress, done = ("waits for AC-2 on this host" if st == "blocked" else ""), st == "done"
        else:
            exp = job["args"][0]
            running = any("--exp" in argv and exp in argv for _, argv in procs)
            complete, present, planned, batch = experiment_state(exp)
            progress = f"{present}/{planned} runs" + (f", batch {batch}" if batch else "")
            done = complete
            if not complete:
                est = (bench().load_config(exp).get("estimate") or {}).get("hours")
                if est:
                    hours_left += est * (1 - present / planned)
        label = "running" if running else ("done" if done else "pending")
        print(f"{job['id']:14s} {what[:32]:32s} {label:9s} {progress}")
    print()
    print(f"experiments left, by the configs' estimates: {hours_left:.1f} h "
          "(on the laptop E6 took 3x its estimate)")
    usage = shutil.disk_usage("/")
    print(f"disk /: {usage.free / 2**30:.1f} GiB free of {usage.total / 2**30:.1f} GiB")
    if os.path.exists(QUEUE_LOG):
        with open(QUEUE_LOG) as f:
            tail = f.readlines()[-4:]
        print("\n" + QUEUE_LOG + ":")
        print("".join(tail).rstrip())
    return 0


def main():
    if len(sys.argv) != 2 or sys.argv[1] not in ("run", "status"):
        sys.exit(__doc__)
    if os.geteuid() != 0:
        sys.exit("run as root")
    sys.exit(run() if sys.argv[1] == "run" else status())


if __name__ == "__main__":
    main()
