"""Windows loopback bench: relay + sender + receiver as real processes.
usage: win_files.py <set> <n> <exe>...   set = NxBYTES, e.g. 1000x100000"""
import sys, os, subprocess, time, random, shutil, hashlib, json, statistics as st
sys.stdout.reconfigure(encoding='utf-8')
spec, n, exes = sys.argv[1], int(sys.argv[2]), sys.argv[3:]
count, size = map(int, spec.split("x"))
base = r"D:\cq-tmp\lat\win"; src = os.path.join(base, "src-" + spec, "data"); C = r"D:\cq-tmp\lat\certs"
if not os.path.isdir(src):
    os.makedirs(src); r = random.Random(1)
    for i in range(count):
        d = os.path.join(src, f"d{i//100:03d}"); os.makedirs(d, exist_ok=True)
        open(os.path.join(d, f"f{i:05d}.bin"), "wb").write(r.randbytes(size))
def tree(p):
    out = {}
    for dp, _, fs in os.walk(p):
        for f in fs:
            q = os.path.join(dp, f); out[os.path.relpath(q, p)] = hashlib.sha256(open(q, "rb").read()).hexdigest()
    return out
want = tree(src)
res = {e: [] for e in exes}
port = 23500
for it in range(n):
    for e in exes:
        run = os.path.join(base, f"run-{os.getpid()}-{it}-{os.path.basename(e)}"); out = os.path.join(run, "out"); os.makedirs(out)
        port += 1
        relay = subprocess.Popen([e, "--pass", "p", "relay", "--host", "127.0.0.1", "--port", str(port), "--tls-cert", C + r"\relay.pem", "--tls-key", C + r"\relay.key",
                                  "--source-join-limit", "100000", "--room-join-limit", "100000", "--max-conns-per-source", "0"], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        try:
            time.sleep(0.7)
            env = dict(os.environ, CROC_SECRET=f"{random.randrange(1000,9999)}-win-{random.randrange(10**9)}-bench", USERPROFILE=run)
            com = ["--relay", f"127.0.0.1:{port}", "--pass", "p", "--ca-cert", C + r"\ca.pem"]
            e2 = lambda k: dict(env, CROC_BENCH_TIMING=os.path.join(run, k + ".jsonl"))
            R = subprocess.Popen([e] + com + ["--yes", "--overwrite", "--out", out], cwd=run, env=e2("rcv"), stdin=subprocess.DEVNULL, stdout=open(run + r"\rcv.log", "wb"), stderr=subprocess.STDOUT)
            time.sleep(1.0)
            t = time.perf_counter()
            S = subprocess.Popen([e] + com + ["send", src], cwd=run, env=e2("snd"), stdin=subprocess.DEVNULL, stdout=open(run + r"\snd.log", "wb"), stderr=subprocess.STDOUT)
            S.wait(600); R.wait(600); dt = time.perf_counter() - t
            got = tree(os.path.join(out, "data"))
            ok = S.returncode == 0 and R.returncode == 0 and got == want
            print(f"{os.path.basename(e):16s} run {it}: {dt:7.2f} s {'ok' if ok else 'FAILED ' + str((S.returncode, R.returncode, len(got)))}", flush=True)
            if ok: res[e].append(dt)
            else: print(open(run + r"\rcv.log", errors="replace").read()[-800:])
        finally:
            relay.terminate(); relay.wait()
        shutil.rmtree(run, ignore_errors=True)
for e in exes:
    if res[e]: print(f"{os.path.basename(e):16s} {spec}: median {st.median(res[e]):.2f} s  [{min(res[e]):.2f}-{max(res[e]):.2f}] n={len(res[e])}")
