#!/usr/bin/env python3
"""Summarise LS-AC2 and LS-AC5 runs (benchmark/livebench/ac2.sh, ac5.sh).

usage: analyze_net.py ac2|ac5 RUN_DIR
Per-second records come from `livebench view`; fps is the number of frames
the viewer's jitter buffer released in the last second.
"""
import json
import os
import statistics
import sys
from datetime import datetime

kind, run = sys.argv[1], sys.argv[2]


def load(name):
    path = os.path.join(run, name)
    if not os.path.exists(path):
        return []
    return [json.loads(line) for line in open(path) if line.strip()]


def ts(record):
    return datetime.strptime(record["t"], "%Y-%m-%dT%H:%M:%S.%fZ").timestamp()


def per_viewer(records):
    out = {}
    for r in records:
        if r["event"] == "second":
            out.setdefault(r["viewer"], []).append(r)
    return out


def ac2():
    print("| Ca | Viewer | Giây đo | Tầng 360p (% giây) | Giây tới lần hạ tầng đầu | Số lần đổi tầng | FPS trung vị | FPS min | % giây đạt ≥ 28,5 fps (720p) / ≥ 22,8 fps (360p) | Trễ p50 trung vị (ms) |")
    print("|---|---|---|---|---|---|---|---|---|---|")
    for case in ("a", "b"):
        for role in ("weak", "healthy"):
            recs = load(f"{case}-{role}.jsonl")
            joined = {r["viewer"]: ts(r) for r in recs if r["event"] == "joined"}
            for viewer, seconds in sorted(per_viewer(recs).items()):
                start = joined.get(viewer, ts(seconds[0]))
                measured = [s for s in seconds if ts(s) - start >= 10]
                if not measured:
                    continue
                low = [s for s in measured if s["layer"] == 2]
                first_low = next((ts(s) - start for s in seconds if s["layer"] == 2), None)
                changes = sum(1 for a, b in zip(seconds, seconds[1:]) if a["layer"] != b["layer"])
                fps = [s["fps"] for s in measured]
                ok = [s for s in measured if s["fps"] >= (28.5 if s["layer"] == 1 else 22.8)]
                lat = [s["lat_p50_ms"] for s in measured if s["lat_p50_ms"] > 0]
                print(f"| {case} | {role} #{viewer} | {len(measured)} | {100 * len(low) / len(measured):.0f} | "
                      f"{'–' if first_low is None else f'{first_low:.0f}'} | {changes} | {statistics.median(fps):.1f} | "
                      f"{min(fps):.0f} | {100 * len(ok) / len(measured):.0f} | "
                      f"{statistics.median(lat) if lat else 0:.0f} |")


def ac5():
    for name in ("cut5", "cut12"):
        marks = {m["event"]: ts(m) for m in load(f"{name}-marks.jsonl")}
        host = load(f"{name}-host.jsonl")
        view = load(f"{name}-view.jsonl")
        if "cut" not in marks:
            continue
        cut, restore = marks["cut"], marks["restore"]
        print(f"### {name}: mạng của streamer bị cắt {restore - cut:.1f} s")
        for r in host:
            if r["event"] in ("state", "ended"):
                print(f"- streamer {r['event']} {r.get('state', '')} lúc cắt+{ts(r) - cut:.1f} s {r.get('reason', r.get('err', ''))}")
        for viewer, seconds in sorted(per_viewer(view).items()):
            after = [s for s in seconds if ts(s) > restore and s["fps"] > 0]
            stalled = [s for s in seconds if cut < ts(s) <= restore + 30 and s["fps"] == 0]
            back = ts(after[0]) - restore if after else None
            ended = [r for r in view if r["event"] == "ended" and r["viewer"] == viewer]
            print(f"- viewer #{viewer}: giây không có khung trong lúc cắt và sau đó: {len(stalled)}; "
                  f"có khung lại sau khi nối {'không' if back is None else f'≤ {back:.1f} s'}; "
                  f"FPS trung vị 10 s cuối: {statistics.median(s['fps'] for s in seconds[-10:]):.0f}; "
                  f"{'bị ngắt: ' + ended[0]['err'] if ended else 'không bị ngắt'}")
    host = load("kick-host.jsonl")
    if not host:
        return
    print("### kick, đổi mã mời, END_LIVE")
    kick = next((r for r in host if r["event"] == "kick"), None)
    end = next((r for r in host if r["event"] == "end_live"), None)
    if kick:
        print(f"- streamer kick viewer #{kick['viewer']} (lỗi: {kick['err']})")
        k_end = next((r for r in load("kick-kicked.jsonl") if r["event"] == "ended"), None)
        if k_end:
            print(f"- viewer bị kick bị ngắt sau {ts(k_end) - ts(kick):.2f} s: {k_end['err']}")
    for name, label in (("kick-rejoin-old.txt", "vào lại bằng mã cũ từ địa chỉ khác"), ("kick-newcode.txt", "viewer mới bằng mã mới")):
        path = os.path.join(run, name)
        if os.path.exists(path):
            text = open(path).read().strip().splitlines()
            print(f"- {label}: {' / '.join(line for line in text if 'livebench' in line or 'exit=' in line)}")
    stayer = per_viewer(load("kick-stayer.jsonl"))
    for viewer, seconds in stayer.items():
        if kick:
            after = [s for s in seconds if ts(s) > ts(kick) + 2 and (not end or ts(s) < ts(end))]
            if after:
                print(f"- viewer ở lại #{viewer}: FPS trung vị sau rekey {statistics.median(s['fps'] for s in after):.0f}, "
                      f"gói bị từ chối {after[-1]['rejected']}")
    if end:
        ended = [r for r in load("kick-stayer.jsonl") if r["event"] == "ended"]
        if ended:
            print(f"- END_LIVE: viewer ở lại bị đóng sau {ts(ended[0]) - ts(end):.2f} s ({ended[0]['err']})")
        h_end = next((r for r in host if r["event"] == "ended"), None)
        if h_end:
            print(f"- streamer đóng sau {ts(h_end) - ts(end):.2f} s")


ac2() if kind == "ac2" else ac5()
