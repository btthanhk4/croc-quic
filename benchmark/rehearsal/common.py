"""Shared helpers of rehearse.py and rehearse_more.py: arguments, processes, headless Edge over DevTools.

Both scripts run these lines in their own namespace, so this file is not meant to be started alone.
"""
import hashlib
import json
import os
import random
import re
import shutil
import subprocess
import sys
import time
import urllib.parse
import urllib.request

import websocket

sys.stdout.reconfigure(encoding="utf-8")
EXE, RELAY, FP, PASSF, OUT = sys.argv[1:6]
os.makedirs(OUT, exist_ok=True)
EDGE = r"C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe"
PORTS = []
COMMON = [EXE, "--relay", RELAY, "--relay-cert-sha256", FP, "--pass", PASSF]
procs = []
result = {}


def log(*a):
    line = " ".join(str(x) for x in a)
    print(time.strftime("%H:%M:%S"), line, flush=True)
    with open(os.path.join(OUT, "smoke.log"), "a", encoding="utf-8") as f:
        f.write(time.strftime("%H:%M:%S ") + line + "\n")


def start(name, args, env=None):
    f = open(os.path.join(OUT, name + ".log"), "w", encoding="utf-8")
    p = subprocess.Popen(args, stdout=f, stderr=subprocess.STDOUT, env=env,
                         creationflags=subprocess.CREATE_NEW_PROCESS_GROUP)
    procs.append(p)
    return p


def wait_line(name, pattern, timeout=30):
    path = os.path.join(OUT, name + ".log")
    end = time.time() + timeout
    while time.time() < end:
        try:
            with open(path, encoding="utf-8", errors="replace") as f:
                for line in f:
                    m = re.search(pattern, line)
                    if m:
                        return m
        except FileNotFoundError:
            pass
        time.sleep(0.2)
    return None


def cdp_targets(port):
    with urllib.request.urlopen(f"http://127.0.0.1:{port}/json") as r:
        return json.load(r)


def open_tab(url, port):
    req = urllib.request.Request(f"http://127.0.0.1:{port}/json/new?" + urllib.parse.quote(url, safe=""), method="PUT")
    with urllib.request.urlopen(req) as r:
        return json.load(r)


def edge(name, url):
    """A separate headless Edge window (its own profile and DevTools port)."""
    port = 9300 + random.randrange(600)
    PORTS.append(port)
    start("edge-" + name, [EDGE, "--headless=new", f"--user-data-dir={os.path.join(OUT, 'profile-' + name)}", "--no-first-run",
                   "--no-default-browser-check", f"--remote-debugging-port={port}", "--remote-allow-origins=*",
                   "--use-fake-ui-for-media-stream", "--use-fake-device-for-media-stream",
                   "--autoplay-policy=no-user-gesture-required", "--window-size=1600,1000", url])
    return port


def ws_for(page_port):
    for port in PORTS:
        try:
            targets = cdp_targets(port)
        except Exception:
            continue
        for t in targets:
            if t.get("type") == "page" and f"127.0.0.1:{page_port}/" in t.get("url", ""):
                return t["webSocketDebuggerUrl"]
    raise RuntimeError(f"no tab for port {page_port}")


def ev(page_port, expr):
    ws = websocket.create_connection(ws_for(page_port), timeout=10, suppress_origin=True)
    try:
        ws.send(json.dumps({"id": 1, "method": "Runtime.evaluate",
                            "params": {"expression": expr, "returnByValue": True, "awaitPromise": True}}))
        while True:
            m = json.loads(ws.recv())
            if m.get("id") == 1:
                return m.get("result", {}).get("result", {}).get("value")
    finally:
        ws.close()


def until(fn, timeout=15, step=0.5):
    end = time.time() + timeout
    v = None
    while time.time() < end:
        try:
            v = fn()
        except Exception as e:  # page may still be loading
            v = None
        if v:
            return v
        time.sleep(step)
    return v


def viewer(name, code):
    start(name, COMMON + ["live", "--no-browser", "--code", code, "--metrics-file", os.path.join(OUT, name + ".jsonl")])
    m = wait_line(name, r"Live page: (\S+)", 20)
    if not m:
        return None
    url = m.group(1)
    edge(name, url)
    return urllib.parse.urlparse(url).port


def go_stats(name):
    rows = []
    try:
        with open(os.path.join(OUT, name + ".jsonl"), encoding="utf-8") as f:
            rows = [json.loads(l) for l in f if l.strip()]
    except FileNotFoundError:
        pass
    return [r for r in rows if r.get("type") == "go_stats"]


def sha(path):
    return hashlib.sha256(open(path, "rb").read()).hexdigest()


