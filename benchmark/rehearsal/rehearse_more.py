"""The rest of the rehearsal (zip, exclude, 8 streams, rename, confirm, sockets, ngat-mang.ps1): python rehearse_more.py <exe> <relay> <fp> <passfile> <out> [them|ngat|all]"""
import signal, os, sys, time, json, base64, socket, threading, shutil, subprocess, random, urllib.parse
WHAT = sys.argv[6] if len(sys.argv) > 6 else "all"
sys.argv = sys.argv[:6]
exec(open(os.path.join(os.path.dirname(os.path.abspath(__file__)), "common.py"), encoding="utf-8").read().split("try:\n    # ----")[0])
NULL = subprocess.DEVNULL
DEMO = os.environ["CROC_DEMO_DIR"]  # folder with the demo files of docs/demo.md
RX = os.path.join(OUT, "nhan")
res = {}

def put(key, **kw):
    res[key] = kw
    log(key, json.dumps(kw, ensure_ascii=False))

def code(tag): return f"{random.randrange(1000, 9999)}-{tag}-{random.randrange(100, 999)}"

def send(name, args, c, common=None, cwd=None):
    f = open(os.path.join(OUT, name + ".log"), "w", encoding="utf-8")
    p = subprocess.Popen((common or COMMON) + ["--disable-clipboard", "send", "--code", c] + args, stdin=NULL, stdout=f, stderr=subprocess.STDOUT, cwd=cwd, creationflags=subprocess.CREATE_NEW_PROCESS_GROUP)
    procs.append(p); return p

def recv(name, c, extra=("--yes",), stdin=None, timeout=120, common=None):
    t = time.time()
    r = subprocess.run((common or COMMON) + list(extra) + ["--out", RX], env=dict(os.environ, CROC_SECRET=c), capture_output=True,
                       timeout=timeout, **({"input": stdin} if stdin is not None else {"stdin": NULL}))
    txt = (r.stdout + r.stderr).decode("utf-8", "replace")
    open(os.path.join(OUT, name + ".log"), "w", encoding="utf-8").write(txt)
    return r.returncode, time.time() - t, txt

def fresh():
    shutil.rmtree(RX, ignore_errors=True); os.makedirs(RX)

class Cut:
    """UDP forwarder between the streamer and the relay; pause() drops everything."""
    def __init__(self, relay):
        h, p = relay.rsplit(":", 1); self.up = (socket.gethostbyname(h), int(p)); self.on = True
        self.s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM); self.s.bind(("127.0.0.1", 0))
        self.s.setsockopt(socket.SOL_SOCKET, socket.SO_RCVBUF, 4 << 20); self.port = self.s.getsockname()[1]; self.m = {}
        threading.Thread(target=self.run, daemon=True).start()
    def run(self):
        while True:
            try: d, a = self.s.recvfrom(4096)
            except OSError: continue
            if a not in self.m:
                u = socket.socket(socket.AF_INET, socket.SOCK_DGRAM); u.bind(("", 0)); self.m[a] = u
                threading.Thread(target=self.back, args=(u, a), daemon=True).start()
            if self.on: self.m[a].sendto(d, self.up)
    def back(self, u, a):
        while True:
            try: d, _ = u.recvfrom(4096)
            except OSError: continue
            if self.on: self.s.sendto(d, a)

def files(part=0):
    fresh(); f20 = os.path.join(DEMO, "demo-20MiB.bin"); good = sha(f20)
    ts = []
    for i in range(3):
        fresh(); c = code("mot-tep"); s = send(f"f2-{i}", [f20], c); time.sleep(2)
        rc, t, _ = recv(f"f2-{i}-rx", c); s.wait(60); ts.append(round(t, 2))
        assert sha(os.path.join(RX, "demo-20MiB.bin")) == good
    put("mot_tep_20MiB", ok=rc == 0, hash="khop", giay=ts)
    fresh(); c = code("thu-muc"); s = send("folder", ["tai-lieu-mau"], c, cwd=DEMO); time.sleep(2)
    rc, t, _ = recv("folder-rx", c); s.wait(60)
    src = os.path.join(DEMO, "tai-lieu-mau"); names = [os.path.relpath(os.path.join(d, n), src) for d, _, fs in os.walk(src) for n in fs]
    put("thu_muc", ok=rc == 0 and all(sha(os.path.join(src, n)) == sha(os.path.join(RX, "tai-lieu-mau", n)) for n in names), tep=len(names), giay=round(t, 2))
    fresh(); c = code("nhieu-tep"); s = send("many", ["demo-env.ps1", "relay-lan.ps1", "Kich-ban-demo.md"], c, cwd=DEMO); time.sleep(2)
    rc, t, _ = recv("many-rx", c); s.wait(60)
    put("nhieu_tep", ok=rc == 0 and all(sha(os.path.join(DEMO, n)) == sha(os.path.join(RX, n)) for n in ("demo-env.ps1", "relay-lan.ps1", "Kich-ban-demo.md")), giay=round(t, 2))
    c = code("van-ban"); s = send("text", ["--text", "Xin chao thay tu croc-quic"], c); time.sleep(2)
    rc, t, txt = recv("text-rx", c); s.wait(60); put("van_ban", ok=rc == 0 and "Xin chao thay tu croc-quic" in txt, giay=round(t, 2))
    # refuse
    fresh(); c = code("tu-choi"); s = send("refuse", [f20], c); time.sleep(2)
    rc, t, txt = recv("refuse-rx", c, extra=(), stdin=b"n\n"); src_rc = s.wait(60)
    put("tu_choi_nhan", ok=not os.listdir(RX), ma_nhan=rc, ma_gui=src_rc, tep_ghi_ra=len(os.listdir(RX)), cuoi=txt.strip().splitlines()[-1][:160] if txt.strip() else "")
    # wrong code
    fresh(); c = code("sai-ma"); s = send("wrong", [f20], c); time.sleep(2)
    rc, t, txt = recv("wrong-rx", c[:5] + "khac-hoan-toan-9", timeout=60); time.sleep(1); g = s.poll()
    put("sai_ma", ok=rc != 0 and not os.listdir(RX), ma_nhan=rc, ma_gui=g, giay=round(t, 2), cuoi=txt.strip().splitlines()[-1][:200])
    if g is None: s.kill()
    # throttle
    fresh(); small = os.path.join(OUT, "2MiB.bin"); open(small, "wb").write(os.urandom(2 << 20)); c = code("gioi-han")
    s = send("throttle", [small], c, common=COMMON + ["--throttleUpload", "500k"]); time.sleep(2)
    rc, t, _ = recv("throttle-rx", c); s.wait(60); put("gioi_han_500k", ok=rc == 0 and sha(os.path.join(RX, "2MiB.bin")) == sha(small), giay=round(t, 2), KBps=round(2048 / t))

def files2():
    fresh()
    # cut and resume
    fresh(); big = os.path.join(OUT, "demo-60MiB.bin"); open(big, "wb").write(os.urandom(60 << 20)); c = code("ngat-tiep")
    s = send("cut", [big], c); time.sleep(2)
    rf = open(os.path.join(OUT, "cut-rx.log"), "w", encoding="utf-8")
    r = subprocess.Popen(COMMON + ["--yes", "--out", RX], env=dict(os.environ, CROC_SECRET=c), stdin=NULL, stdout=rf, stderr=subprocess.STDOUT); procs.append(r)
    def pct():
        import re as _re
        m = _re.findall(r"(\d+)% \|", open(os.path.join(OUT, "cut-rx.log"), encoding="utf-8", errors="replace").read()); return int(m[-1]) if m else 0
    end = time.time() + 120
    while pct() < 35 and time.time() < end: time.sleep(0.05)
    p0 = pct(); t = time.time(); s.send_signal(signal.CTRL_BREAK_EVENT); g = s.wait(30); tg = time.time() - t; rr = r.wait(60); tr = time.time() - t; time.sleep(1)
    s = send("cut2", [big], c); time.sleep(2)
    rc, t, txt = recv("cut2-rx", c, extra=("--yes",), stdin=b"y\n"); s.wait(60)
    import re as _re
    first = _re.findall(r"Resume '[^']+' \((\d+\.\d)%\)", txt)
    put("ngat_chay_lai", ok=rc == 0 and sha(os.path.join(RX, "demo-60MiB.bin")) == sha(big), ngat_o=p0, ma_gui=g, gui_thoat_s=round(tg, 1), ma_nhan=rr, nhan_dung_s=round(tr, 1), chay_tiep_tu=float(first[0]) if first else None, giay=round(t, 2))
    # blocked UDP
    h = RELAY.rsplit(":", 1)[0]; c = code("chan-udp")
    blocked = [EXE, "--relay", h + ":9011", "--relay-cert-sha256", FP, "--pass", PASSF]
    if not h.startswith(("192.", "127.")):
        rc, t, txt = recv("blocked", c, common=blocked); put("chan_udp", ok=rc == 1 and "over UDP" in txt and "does not fall back to TCP" in txt, ma=rc, giay=round(t, 2))
    rc, t, txt = recv("wrongpin", c, common=[EXE, "--relay", RELAY, "--relay-cert-sha256", "ab" * 32, "--pass", PASSF])
    put("sai_chung_chi", ok=rc == 1 and "fingerprint" in txt, ma=rc, giay=round(t, 2))
    rc, t, txt = recv("wrongpass", c, common=[EXE, "--relay", RELAY, "--relay-cert-sha256", FP, "--pass", "sai-mat-khau-relay"])
    put("sai_mat_khau_relay", ok=rc == 1, ma=rc, giay=round(t, 2), cuoi=txt.strip().splitlines()[-1][:160])

def call(page_port, method, params):
    ws = websocket.create_connection(ws_for(page_port), timeout=20, suppress_origin=True)
    try:
        ws.send(json.dumps({"id": 7, "method": method, "params": params}))
        while True:
            m = json.loads(ws.recv())
            if m.get("id") == 7: return m
    finally: ws.close()

def gesture(pp, expr):
    return call(pp, "Runtime.evaluate", {"expression": expr, "returnByValue": True, "awaitPromise": True, "userGesture": True})

def make_mp4(pp):
    """An MP4 (H.264) recorded from a canvas by the browser itself."""
    js = """(async()=>{const c=document.createElement('canvas');c.width=1280;c.height=720;const x=c.getContext('2d');let i=0;
    const d=setInterval(()=>{i++;x.fillStyle='hsl('+(i*3%360)+',60%,40%)';x.fillRect(0,0,1280,720);x.fillStyle='#fff';x.font='90px sans-serif';x.fillText('FILE VIDEO '+i,200,380)},33);
    const t=['video/mp4;codecs=avc1.42E01F','video/mp4','video/webm'].find(m=>MediaRecorder.isTypeSupported(m));
    const r=new MediaRecorder(c.captureStream(30),{mimeType:t});const b=[];r.ondataavailable=e=>b.push(e.data);r.start();await new Promise(r=>setTimeout(r,6000));
    const p=new Promise(q=>r.onstop=q);r.stop();await p;clearInterval(d);const a=new Uint8Array(await new Blob(b).arrayBuffer());let s='';for(let k=0;k<a.length;k+=32768)s+=String.fromCharCode(...a.subarray(k,k+32768));return t+'|'+btoa(s)})()"""
    v = call(pp, "Runtime.evaluate", {"expression": js, "returnByValue": True, "awaitPromise": True})["result"]["result"]["value"]
    t, b = v.split("|", 1); path = os.path.join(OUT, "mau.mp4" if "mp4" in t else "mau.webm"); open(path, "wb").write(base64.b64decode(b)); return path, t

def fps(name, k=3): return [r.get("fps") for r in go_stats(name)[-k:]]

def live():
    cut = Cut(RELAY)
    via = [EXE, "--relay", f"127.0.0.1:{cut.port}", "--relay-cert-sha256", FP, "--pass", PASSF]
    start("host", via + ["live", "--no-browser", "--simulcast", "--metrics-file", os.path.join(OUT, "host.jsonl")])
    u = wait_line("host", r"Live page: (\S+)", 20).group(1); hp = urllib.parse.urlparse(u).port
    edge("studio", u + "&autostart=canvas&simulcast=1"); c1 = wait_line("host", r"Invite code: (\S+)", 40).group(1)
    put("studio_phat", ok=True, phan_ma=len(c1.split("-"))); time.sleep(2)
    ev(hp, "window.__log=[]; new MutationObserver(()=>window.__log.push(document.getElementById('status').textContent)).observe(document.getElementById('status'),{childList:true,characterData:true,subtree:true}); true")
    v1 = viewer("viewer1", c1); until(lambda: any((r.get("fps") or 0) > 20 for r in go_stats("viewer1")), 20); time.sleep(2)
    put("player_xem", ok=min(fps("viewer1")) > 20, fps=fps("viewer1"), trang_thai=ev(v1, "document.getElementById('status').textContent"))
    gesture(v1, "document.getElementById('unmute').click(); true"); time.sleep(2); put("bat_tieng", ok="Đang bật" in (ev(v1, "document.getElementById('unmute').textContent") or ""))
    t = time.time(); ev(v1, "(()=>{const f=document.querySelector('#player .chatForm'); f.querySelector('input').value='Chao thay, viewer 1 day'; f.requestSubmit(); return true})()")
    a = until(lambda: 'viewer 1 day' in (ev(hp, "document.querySelector('#studio .messages').innerText") or ''), 10, 0.1); ta = time.time() - t
    t = time.time(); ev(hp, "(()=>{const f=document.querySelector('#studio .chatForm'); f.querySelector('input').value='Streamer chao ca lop'; f.requestSubmit(); return true})()")
    b = until(lambda: 'chao ca lop' in (ev(v1, "document.querySelector('#player .messages').innerText") or ''), 10, 0.1); put("chat", ok=bool(a and b), toi_studio_s=round(ta, 2), toi_player_s=round(time.time() - t, 2))
    ev(hp, "window.__fly=0; new MutationObserver(m=>{for(const x of m) window.__fly+=x.addedNodes.length}).observe(document.body,{childList:true,subtree:true}); true")
    ev(v1, "window.__n=0; new MutationObserver(m=>{for(const x of m) window.__n+=x.addedNodes.length}).observe(document.getElementById('flying'),{childList:true}); true")
    ev(hp, "document.querySelector('#studio .reactions button').click(); true"); time.sleep(1.5); put("cam_xuc", ok=(ev(v1, "window.__n") or 0) > 0)
    tt = {}
    for want, name in ((2, "360p"), (1, "720p"), (0, "Auto")):
        t = time.time(); ev(v1, f"(()=>{{const s=document.getElementById('layer'); s.value='{want}'; s.dispatchEvent(new Event('change')); return true}})()")
        ok = until(lambda: (go_stats("viewer1") or [{}])[-1].get("active_layer") == (want or 1), 30, 0.1); tt[name] = round(time.time() - t, 1) if ok else None
    put("chon_chat_luong", ok=all(v is not None for v in tt.values()), giay=tt)
    ev(hp, "document.getElementById('simulcast').click(); true"); time.sleep(3); off = ev(hp, "document.getElementById('hostStats').innerText"); f0 = fps("viewer1")
    ev(hp, "document.getElementById('simulcast').click(); true"); time.sleep(3); put("bat_tat_simulcast", ok="tắt" in off and min(f0) >= 15 and min(fps("viewer1")) >= 15, fps_khi_tat=f0)
    ev(hp, "document.getElementById('mic').click(); true"); time.sleep(2); m = ev(hp, "document.getElementById('mic').textContent"); f0 = fps("viewer1", 2)
    ev(hp, "document.getElementById('mic').click(); true"); put("tat_mic", ok="Bật" in m and min(f0) > 20, fps=f0); time.sleep(1)
    # sources
    path, mime = make_mp4(hp)
    def check(tag):
        time.sleep(5); return dict(fps=fps("viewer1"), nguon=ev(hp, "document.querySelector('[data-source].active')?.dataset.source || 'file'"), hinh=ev(hp, "document.getElementById('preview').videoWidth+'x'+document.getElementById('preview').videoHeight"), loi=ev(hp, "document.getElementById('status').textContent"))
    doc = call(hp, "DOM.getDocument", {}); ws = websocket.create_connection(ws_for(hp), timeout=20, suppress_origin=True)
    def w(i, meth, par):
        ws.send(json.dumps({"id": i, "method": meth, "params": par}))
        while True:
            m = json.loads(ws.recv())
            if m.get("id") == i: return m
    root = w(1, "DOM.getDocument", {})["result"]["root"]["nodeId"]; node = w(2, "DOM.querySelector", {"nodeId": root, "selector": "#fileInput"})["result"]["nodeId"]
    w(3, "DOM.setFileInputFiles", {"nodeId": node, "files": [path]}); ws.close()
    r = check("file"); r["log"] = ev(hp, "JSON.stringify(window.__log.slice(-4))"); put("nguon_file_video", ok=min(r["fps"]) > 15 and r["nguon"] == "file", loai=mime, kich_thuoc=os.path.getsize(path), **r)
    ev(hp, "window.__gdm=navigator.mediaDevices.getDisplayMedia.bind(navigator.mediaDevices); navigator.mediaDevices.getDisplayMedia=()=>Promise.reject(new DOMException('Permission denied','NotAllowedError')); document.querySelector('[data-source=screen]').click(); true"); time.sleep(5)
    r = dict(fps=fps("viewer1"), thong_bao=ev(hp, "document.getElementById('status').textContent")); ev(hp, "navigator.mediaDevices.getDisplayMedia=window.__gdm; true"); put("huy_chia_se_man_hinh", ok=min(r["fps"]) > 15 and "Không mở được" in r["thong_bao"], **r)
    gesture(hp, "document.querySelector('[data-source=screen]').click(); true"); r = check("screen"); put("nguon_man_hinh_gia", ok=min(r["fps"]) > 3, **r)
    gesture(hp, "document.querySelector('[data-source=webcam]').click(); true"); r = check("webcam"); put("nguon_webcam_gia", ok=min(r["fps"]) > 15, **r)
    gesture(hp, "document.querySelector('[data-source=canvas]').click(); true"); r = check("canvas"); put("nguon_cam_ao", ok=min(r["fps"]) > 20, **r)
    # rotate
    ev(hp, "document.getElementById('rotate').click(); true"); c2 = until(lambda: (lambda c: c if c and c != c1 and '-' in c else None)(ev(hp, "document.getElementById('invite').textContent")), 15)
    v2 = viewer("viewer2", c2); a = until(lambda: any((r.get("fps") or 0) > 20 for r in go_stats("viewer2")), 20)
    time.sleep(6); start("viewer3", COMMON + ["live", "--no-browser", "--code", c1]); u3 = wait_line("viewer3", r"Live page: (\S+)", 20).group(1); tab3 = open_tab(u3, PORTS[-1]); p3 = urllib.parse.urlparse(u3).port; st = until(lambda: (lambda t: t if t and 'room' in t else None)(ev(p3, "document.getElementById('status').textContent")), 20)
    urllib.request.urlopen(f"http://127.0.0.1:{PORTS[-1]}/json/close/{tab3['id']}").read(); time.sleep(5)
    put("doi_ma_moi", ok=bool(c2 and a and st), ma_cu=st, viewer1_fps=fps("viewer1"), bi_tu_choi=go_stats("viewer1")[-1].get("rejected"))
    # network cut of the streamer
    for sec in (5, 12):
        before = go_stats("viewer1")[-1]["received"]; cut.on = False; time.sleep(sec); n = len(go_stats("viewer1")); cut.on = True; t = time.time()
        rows = lambda: [r for r in go_stats("viewer1")[n:] if (r.get("fps") or 0) > 0]
        ok = until(lambda: rows(), 20, 0.05); dt = time.time() - t; time.sleep(8)
        put(f"streamer_dut_mang_{sec}s", ok=bool(ok) and min(fps("viewer1", 2)) > 20, co_hinh_lai_s=round(dt, 1), fps_sau=fps("viewer1"), viewer2_fps=fps("viewer2"))
    ids = ev(hp, "[...document.querySelectorAll('#viewerTable tbody tr')].map(r=>r.children[0].textContent)"); kid = min(ids, key=int); t = time.time()
    ev(hp, f"[...document.querySelectorAll('#viewerTable tbody tr')].find(r=>r.children[0].textContent==='{kid}').querySelector('button').click(); true")
    st = until(lambda: (lambda t: t if t and 'kick' in t.lower() else None)(ev(v1, "document.getElementById('status').textContent + ' | ' + document.getElementById('overlay').textContent")), 15, 0.1)
    put("kick", ok=bool(st), trang_thai=st, giay=round(time.time() - t, 2), viewer2_fps=fps("viewer2"))
    t = time.time(); ev(hp, "document.getElementById('endLive').click(); true"); st = until(lambda: (lambda t: t if t and 'kết thúc' in t else None)(ev(v2, "document.getElementById('overlay').textContent")), 15, 0.1)
    put("ket_thuc", ok=bool(st), trang_thai=st, giay=round(time.time() - t, 2))


def them():
    # zip, exclude, 8 streams
    src = os.path.join(DEMO, "tai-lieu-mau")
    fresh(); c = code("nen-zip"); s = send("zip", ["--zip", "tai-lieu-mau"], c, cwd=DEMO); time.sleep(2); rc, t, _ = recv("zip-rx", c); s.wait(60); time.sleep(1)
    got = sorted(os.path.relpath(os.path.join(d, n), RX) for d, _, fs in os.walk(RX) for n in fs); put("gui_zip", ok=rc == 0 and len(got) > 0, nhan=got, con_lai_o_nguon=[n for n in os.listdir(DEMO) if n.endswith(".zip")], giay=round(t, 2))
    fresh(); c = code("loai-tru"); s = send("excl", ["--exclude", "png", "tai-lieu-mau"], c, cwd=DEMO); time.sleep(2); rc, t, _ = recv("excl-rx", c); s.wait(60)
    got = sorted(os.path.relpath(os.path.join(d, n), RX) for d, _, fs in os.walk(RX) for n in fs); put("loai_tru", ok=rc == 0 and len(got) == 2 and not any(n.endswith("png") for n in got), nhan=got, giay=round(t, 2))
    fresh(); c = code("tam-luong"); f20 = os.path.join(DEMO, "demo-20MiB.bin"); s = send("s8", [f20], c, common=COMMON + ["--streams", "8"]); time.sleep(2); rc, t, _ = recv("s8-rx", c); s.wait(60); put("8_luong", ok=rc == 0 and sha(os.path.join(RX, "demo-20MiB.bin")) == sha(f20), giay=round(t, 2))
    # rename and overwrite
    open(os.path.join(RX, "demo-20MiB.bin"), "ab").write(b"khac"); c = code("doi-ten"); s = send("ren", [f20], c); time.sleep(2); rc, t, _ = recv("ren-rx", c, extra=("--yes", "--rename")); s.wait(60); put("rename", ok=rc == 0 and len(os.listdir(RX)) == 2, tep=sorted(os.listdir(RX)))
    # confirm: both sides compare two words
    fresh(); c = code("so-hai-tu"); f = open(os.path.join(OUT, "conf.log"), "w", encoding="utf-8"); small = os.path.join(DEMO, "tai-lieu-mau", "ghi-chu.txt")
    a = subprocess.Popen(COMMON + ["--confirm", "--disable-clipboard", "--ignore-stdin", "send", "--code", c, small], stdin=subprocess.PIPE, stdout=f, stderr=subprocess.STDOUT); procs.append(a); time.sleep(2)
    g = open(os.path.join(OUT, "conf-rx.log"), "w", encoding="utf-8"); b = subprocess.Popen(COMMON + ["--yes", "--confirm", "--ignore-stdin", "--out", RX], env=dict(os.environ, CROC_SECRET=c), stdin=subprocess.PIPE, stdout=g, stderr=subprocess.STDOUT); procs.append(b)
    time.sleep(4); before = os.listdir(RX)
    for p in (a, b):
        try: p.stdin.write(b"y\n"); p.stdin.flush()
        except OSError: pass
    ra = rb = None
    try: ra, rb = a.wait(15), b.wait(15)
    except subprocess.TimeoutExpired: pass
    put("confirm", ok=ra == 0 and rb == 0 and os.path.exists(os.path.join(RX, "ghi-chu.txt")), truoc_khi_xac_nhan=before, ma=[ra, rb])
    # no TCP socket to the relay while a file goes
    fresh(); c = code("khong-tcp"); s = send("sock", [f20], c); time.sleep(2); r = subprocess.Popen(COMMON + ["--yes", "--out", RX], env=dict(os.environ, CROC_SECRET=c), stdin=NULL, stdout=NULL, stderr=NULL); procs.append(r); time.sleep(1.2)
    ps = "$p=(Get-Process " + os.path.splitext(os.path.basename(EXE))[0] + ").Id; $t=@(Get-NetTCPConnection -OwningProcess $p -ErrorAction SilentlyContinue).Count; $u=@(Get-NetUDPEndpoint -OwningProcess $p -ErrorAction SilentlyContinue).Count; \"$($p.Count) $t $u\""
    o = subprocess.run(["powershell.exe", "-NoProfile", "-Command", ps], capture_output=True, text=True).stdout.split(); alive = r.poll() is None; s.wait(60); r.wait(60); put("khong_tcp", ok=o[1:] == ["0", "2"] and alive, tien_trinh_tcp_udp=o, con_dang_gui=alive)

def ngat():
    ps1 = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", "docs", "demo", "ngat-mang.ps1")
    f = open(os.path.join(OUT, "ngat.log"), "w", encoding="utf-8")
    q = subprocess.Popen(["powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", ps1, "-Serve", RELAY, "-Port", "9109", "-Seconds", "5"], stdin=subprocess.PIPE, stdout=f, stderr=subprocess.STDOUT); procs.append(q); time.sleep(5)
    start("host", [EXE, "--relay", "127.0.0.1:9109", "--relay-cert-sha256", FP, "--pass", PASSF] + ["live", "--no-browser", "--simulcast", "--metrics-file", os.path.join(OUT, "host.jsonl")])
    u = wait_line("host", r"Live page: (\S+)", 20).group(1); hp = urllib.parse.urlparse(u).port
    edge("studio", u + "&autostart=canvas&simulcast=1"); c1 = wait_line("host", r"Invite code: (\S+)", 40).group(1)
    v1 = viewer("viewer1", c1); until(lambda: any((r.get("fps") or 0) > 20 for r in go_stats("viewer1")), 20); time.sleep(4); f0 = fps("viewer1")
    for k in range(2):
        n0 = len(go_stats("viewer1")); q.stdin.write(b"\n"); q.stdin.flush(); time.sleep(5); n = len(go_stats("viewer1")); t = time.time()
        mid = [r.get("fps") for r in go_stats("viewer1")[n0:n]]; shown = ev(v1, "document.getElementById('status').textContent + ' | ' + document.getElementById('overlay').textContent")
        ok = until(lambda: [r for r in go_stats("viewer1")[n:] if (r.get("fps") or 0) > 0], 20, 0.05); dt = time.time() - t; time.sleep(6)
        put(f"script_ngat_mang_{k+1}", ok=bool(ok) and min(fps("viewer1", 2)) > 20, truoc=f0, trong_luc_ngat=mid, player_hien=shown, co_hinh_lai_s=round(dt, 1), sau=fps("viewer1"))

try:
    if WHAT in ("them", "all"): them()
    if WHAT in ("ngat", "all"): ngat()
finally:
    for p in procs:
        if p.poll() is None: subprocess.run(["taskkill", "/T", "/F", "/PID", str(p.pid)], capture_output=True)
    json.dump(res, open(os.path.join(OUT, "ket-qua.json"), "w", encoding="utf-8"), ensure_ascii=False, indent=1)
    bad = [k for k, v in res.items() if not v.get("ok")]; print("TONG", len(res), "KHONG DAT", bad)
