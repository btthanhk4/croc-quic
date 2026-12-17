"""Summarise the JSONL metrics of one croc live UI run (run_ui.sh).

usage: python -I analyze_ui.py <run dir>   (prints JSON and a text summary)
"""
import json
import os
import statistics
import sys


def load(path):
    if not os.path.exists(path):
        return []
    with open(path, encoding="utf-8") as f:
        return [json.loads(line) for line in f if line.strip()]


def viewer_summary(rows):
    out = {}
    start = next((r for r in rows if r["type"] == "join_start"), None)
    joined = next((r for r in rows if r["type"] == "joined"), None)
    first_go = next((r for r in rows if r["type"] == "first_video_go"), None)
    first_page = next((r for r in rows if r["type"] == "page_event" and r.get("event") == "first_frame"), None)
    first_chunk = next((r for r in rows if r["type"] == "page_event" and r.get("event") == "first_chunk"), None)
    first_decoded = next((r for r in rows if r["type"] == "page_event" and r.get("event") == "first_decoded"), None)
    ready = next((r for r in rows if r["type"] == "player_ready"), None)
    if ready and first_page:
        # Time to picture from the start of the Player's decoder warm-up,
        # which begins as soon as the page has connected to croc. Comparable
        # across versions: before 17/12 the join waited for the warm-up.
        out["warmup_ms"] = ready.get("warmup_ms")
        out["warmup_method"] = ready.get("warmup_method", "encoder")
        out["picture_after_page_ms"] = first_page["wall_ms"] - (ready["recv_wall_ms"] - ready.get("warmup_ms", 0))
    if start:
        t0 = start["wall_ms"]
        out["join_ms"] = joined["wall_ms"] - t0 if joined else None
        out["first_video_go_ms"] = first_go["wall_ms"] - t0 if first_go else None
        out["first_chunk_at_page_ms"] = first_chunk["wall_ms"] - t0 if first_chunk else None
        out["first_decoded_ms"] = first_decoded["wall_ms"] - t0 if first_decoded else None
        out["first_frame_drawn_ms"] = first_page["wall_ms"] - t0 if first_page else None
    pm = [r for r in rows if r["type"] == "player_metrics" and r["frames_drawn"] + r["late_skipped"] > 0]
    by_mode = {}
    for r in pm:
        m = by_mode.setdefault(r["clock_mode"], {"seconds": 0, "drawn": 0, "within30": 0, "late_skipped": 0})
        m["seconds"] += 1
        m["drawn"] += r["frames_drawn"]
        m["within30"] += r["within30"]
        m["late_skipped"] += r["late_skipped"]
    for m in by_mode.values():
        shown = m["drawn"] + m["late_skipped"]
        m["within30_of_drawn"] = round(m["within30"] / m["drawn"], 4) if m["drawn"] else None
        m["within30_of_all"] = round(m["within30"] / shown, 4) if shown else None
    out["by_clock"] = by_mode
    lat = [r["latency_ms"] for r in pm if r.get("latency_ms") is not None]
    if lat:
        out["glass_to_glass_ms"] = {"median": statistics.median(lat), "max": max(lat), "n": len(lat)}
    gaps = [r["audio_minus_local_ms"] for r in pm if r.get("audio_minus_local_ms") is not None]
    if gaps:
        out["audio_minus_local_ms_median"] = statistics.median(gaps)
    fps = [r["fps"] for r in rows if r["type"] == "go_stats"]
    if fps:
        out["go_fps"] = {"median": statistics.median(fps), "min": min(fps), "seconds_below_20": sum(f < 20 for f in fps), "n": len(fps)}
    drawn = [r["frames_drawn"] for r in pm]
    if drawn:
        out["drawn_fps"] = {"median": statistics.median(drawn), "min": min(drawn)}
    last = next((r for r in reversed(rows) if r["type"] == "go_stats"), None)
    if last:
        out["go_totals"] = {k: last[k] for k in ("received", "skipped", "rejected")}
    out["decode_errors"] = max((r["decode_errors"] for r in pm), default=0)
    out["layers"] = sorted({r["layer"] for r in pm})
    out["states"] = [r["state"] for r in rows if r["type"] == "state"]
    return out


def host_summary(rows):
    ev = [r for r in rows if r["type"] == "page_event" and r.get("event") == "studio"]
    out = {"sources": [r.get("source") for r in rows if r["type"] == "page_event" and r.get("event") == "source"],
           "switch_failed": [r for r in rows if r["type"] == "page_event" and r.get("event") == "switch_failed"],
           "states": [r["state"] for r in rows if r["type"] == "state"]}
    if len(ev) > 2:
        secs = (ev[-1]["wall_ms"] - ev[0]["wall_ms"]) / 1000
        out["video_frames_per_s"] = round((ev[-1]["sent_video"] - ev[0]["sent_video"]) / secs, 1)
        out["audio_packets_per_s"] = round((ev[-1]["sent_audio"] - ev[0]["sent_audio"]) / secs, 1)
        if "sent_low" in ev[-1]:
            out["low_layer_frames_per_s"] = round((ev[-1]["sent_low"] - ev[0].get("sent_low", 0)) / secs, 1)
        errs = [r["audio_stamp_error_ms"] for r in ev if r.get("audio_stamp_error_ms") is not None]
        if errs:
            out["audio_stamp_error_ms_last"] = errs[-1]
        out["audio_path"] = ev[-1].get("audio_path")
    return out


def main():
    d = sys.argv[1]
    result = {"host": host_summary(load(os.path.join(d, "host.jsonl")))}
    for name in ("viewer1", "viewer2"):
        rows = load(os.path.join(d, name + ".jsonl"))
        if rows:
            result[name] = viewer_summary(rows)
    print(json.dumps(result, indent=1, ensure_ascii=False))


if __name__ == "__main__":
    main()
