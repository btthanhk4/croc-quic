#!/usr/bin/env python3
"""Figures for E1-E8 and OPT4-OPT6 from benchmark/results/processed/<EXP>/summary.json
(which analyze.py builds from the raw runs). Writes PNGs to
benchmark/plots/<EXP>/. Needs matplotlib.

Every point is a cell median; the whisker is the 95% bootstrap CI of that
median (the same numbers as the summary.md table next to each figure).
Colour follows the system everywhere (validated categorical slots 1-3,
all-pairs: worst CVD dE 12.6, normal-vision dE 23.0); each system also has
its own marker shape, so identity never rests on colour alone.

Usage: plots.py [EXP ...]
"""
import json
import math
import os
import re
import sys

import matplotlib

matplotlib.use("Agg")
import matplotlib.pyplot as plt  # noqa: E402
from matplotlib.ticker import FuncFormatter, NullFormatter  # noqa: E402

HERE = os.path.dirname(os.path.abspath(__file__))
BENCH = os.path.dirname(HERE)
PROCESSED = os.path.join(BENCH, "results", "processed")
PLOTS = os.path.join(BENCH, "plots")

SURFACE = "#ffffff"
INK = "#191919"
INK2 = "#666666"
GRID = "#e7e7e7"
AXIS = "#c2c2c2"

SYSTEMS = {
    "baseline": {"name": "croc v11.7.2 (TCP)", "color": "#257de0", "marker": "o"},
    "quic": {"name": "Croc-QUIC (1 kết nối × N stream)", "color": "#f47230", "marker": "s"},
    "quic-conns": {"name": "QUIC N kết nối × 1 stream", "color": "#00b894", "marker": "^"},
    # OPT2, OPT3: croc-quic before the speed changes of 17/12.
    "quic-reno": {"name": "croc-quic trước tối ưu", "color": "#00b894", "marker": "^"},
    # OPT4 to OPT9: croc-quic of E1 to E8, and after the second round.
    "quic-first": {"name": "croc-quic bản đầu", "color": "#00b894", "marker": "^"},
    "quic-prev": {"name": "croc-quic sau đợt hai", "color": "#8e6bd8", "marker": "D"},
}
ORDER = ["baseline", "quic-reno", "quic-first", "quic-prev", "quic", "quic-conns"]

plt.rcParams.update({
    "font.family": ["Segoe UI", "DejaVu Sans"],
    "font.size": 9.5,
    "axes.edgecolor": AXIS,
    "axes.labelcolor": INK2,
    "axes.titlecolor": INK,
    "axes.titlesize": 10.5,
    "axes.titleweight": "semibold",
    "axes.linewidth": 0.8,
    "xtick.color": INK2,
    "ytick.color": INK2,
    "xtick.major.size": 0,
    "ytick.major.size": 0,
    "xtick.minor.size": 0,
    "ytick.minor.size": 0,
    "legend.frameon": False,
    "legend.labelcolor": INK2,
    "figure.facecolor": SURFACE,
    "axes.facecolor": SURFACE,
    "savefig.facecolor": SURFACE,
    "figure.dpi": 150,
})

UNITS = {"KiB": 1 << 10, "MiB": 1 << 20, "GiB": 1 << 30}


def size_bytes(text):
    m = re.fullmatch(r"(\d+(?:\.\d+)?)(KiB|MiB|GiB)", text)
    return float(m.group(1)) * UNITS[m.group(2)] if m else None


def human_bytes(n):
    for unit in ("GiB", "MiB", "KiB"):
        if n >= UNITS[unit]:
            v = n / UNITS[unit]
            return f"{v:.0f} {unit}" if v == int(v) else f"{v:.1f} {unit}"
    return f"{n:.0f} B"


def load(exp):
    path = os.path.join(PROCESSED, exp, "summary.json")
    if not os.path.exists(path):
        return None
    with open(path, encoding="utf-8") as f:
        return json.load(f)


def style(ax, ygrid=True, xgrid=False):
    for side in ("top", "right"):
        ax.spines[side].set_visible(False)
    ax.grid(False)
    if ygrid:
        ax.yaxis.grid(True, color=GRID, linewidth=0.8, linestyle="-")
    if xgrid:
        ax.xaxis.grid(True, color=GRID, linewidth=0.8, linestyle="-")
    ax.set_axisbelow(True)


def stat(cell, metric):
    st = (cell.get("stats") or {}).get(metric) or {}
    if st.get("median") is None:
        return None
    ci = st.get("median_ci95") or [st["median"], st["median"]]
    return st["median"], ci[0], ci[1]


def series(summary, metric, x_of, keep=lambda c: True, scale=1.0):
    out = {}
    for cell in summary["cells"]:
        if not keep(cell):
            continue
        s = stat(cell, metric)
        x = x_of(cell)
        if s is None or x is None:
            continue
        out.setdefault(cell["system"], []).append((x, s[0] * scale, s[1] * scale, s[2] * scale))
    return {k: sorted(v) for k, v in out.items()}


def draw_lines(ax, data, systems=None):
    for system in ORDER:
        pts = data.get(system)
        if not pts or (systems and system not in systems):
            continue
        spec = SYSTEMS[system]
        xs = [p[0] for p in pts]
        ys = [p[1] for p in pts]
        ax.vlines(xs, [p[2] for p in pts], [p[3] for p in pts], color=spec["color"], linewidth=1.2, alpha=0.8)
        ax.plot(xs, ys, color=spec["color"], linewidth=2, solid_capstyle="round", solid_joinstyle="round",
                marker=spec["marker"], markersize=6, markerfacecolor=spec["color"], markeredgecolor=SURFACE,
                markeredgewidth=1.0, label=spec["name"])


def reference_line(ax, y, text):
    ax.axhline(y, color=INK2, linewidth=1.1, linestyle=(0, (6, 4)), zorder=1)
    ax.annotate(text, xy=(1.0, y), xycoords=("axes fraction", "data"), xytext=(-2, 3),
                textcoords="offset points", ha="right", va="bottom", color=INK2, fontsize=8.5)


def legend_below(fig, axes, n):
    handles, labels = [], []
    for ax in axes:
        for h, l in zip(*ax.get_legend_handles_labels()):
            if l not in labels:
                handles.append(h)
                labels.append(l)
    if len(labels) >= 2:
        fig.legend(handles, labels, loc="lower center", ncol=min(len(labels), 3), bbox_to_anchor=(0.5, 0.0),
                   handlelength=2.2, columnspacing=1.8)
    return len(labels) >= 2


def finish(fig, exp, name, title, subtitle, has_legend):
    fig.suptitle(title, x=0.01, ha="left", color=INK, fontsize=12, fontweight="semibold")
    fig.text(0.01, 0.935, subtitle, ha="left", va="top", color=INK2, fontsize=9)
    fig.tight_layout(rect=(0, 0.08 if has_legend else 0.0, 1, 0.9))
    out_dir = os.path.join(PLOTS, exp)
    os.makedirs(out_dir, exist_ok=True)
    path = os.path.join(out_dir, f"{name}.png")
    fig.savefig(path)
    plt.close(fig)
    return path


def log_x(ax, base=10, fmt=None):
    ax.set_xscale("log", base=base)
    ax.xaxis.set_minor_formatter(NullFormatter())
    if fmt:
        ax.xaxis.set_major_formatter(FuncFormatter(fmt))


def ci_note(summary):
    return (f"Điểm = trung vị, vạch = CI95 bootstrap của trung vị · batch {', '.join(summary['batches'])}")


# --------------------------------------------------------------------------


def plot_e1(s):
    paths = []
    x_of = lambda c: c.get("bytes") or size_bytes(c["point"]["workload"])
    fig, axes = plt.subplots(1, 2, figsize=(10, 4.2))
    draw_lines(axes[0], series(s, "t_total_ms", x_of, scale=1 / 1000))
    axes[0].set_title("Thời gian tổng T0→T6")
    axes[0].set_ylabel("giây (log)")
    axes[0].set_yscale("log")
    draw_lines(axes[1], series(s, "goodput_data_mbit", x_of))
    axes[1].set_title("Goodput pha dữ liệu T4→T5")
    axes[1].set_ylabel("Mbit/s")
    axes[1].set_ylim(bottom=0)
    axes[1].set_ylim(0, 112)
    reference_line(axes[1], 100, "giới hạn liên kết 100 Mbit/s")
    sizes = sorted({x_of(c) for c in s["cells"]})
    for ax in axes:
        log_x(ax, 10)
        # tick at the file sizes measured, not at powers of ten bytes
        ax.set_xticks(sizes)
        ax.set_xticklabels([human_bytes(v).replace(" ", "\n") for v in sizes])
        ax.set_xlabel("kích thước tệp (log)")
        style(ax)
    has = legend_below(fig, axes, 2)
    paths.append(finish(fig, "E1", "e1-size", "E1 · Kích thước tệp",
                        "RTT 20 ms, mất gói 0%, 100 Mbit/s, N = 4 · " + ci_note(s), has))
    return paths


def plot_e2(s):
    x_of = lambda c: c["point"]["rtt_ms"]
    fig, axes = plt.subplots(1, 3, figsize=(12, 4.2))
    draw_lines(axes[0], series(s, "t_setup_ms", x_of))
    axes[0].set_title("Thiết lập T0→T3 (tới PAKE xong)")
    axes[0].set_ylabel("ms")
    draw_lines(axes[1], series(s, "t_total_ms", x_of, scale=1 / 1000))
    axes[1].set_title("Thời gian tổng T0→T6")
    axes[1].set_ylabel("giây")
    draw_lines(axes[2], series(s, "goodput_data_mbit", x_of))
    axes[2].set_title("Goodput pha dữ liệu")
    axes[2].set_ylabel("Mbit/s")
    reference_line(axes[2], 100, "100 Mbit/s")
    for ax in axes:
        ax.set_xlabel("RTT đầu-cuối (ms)")
        ax.set_ylim(bottom=0)
        style(ax)
    has = legend_below(fig, axes, 2)
    return [finish(fig, "E2", "e2-rtt", "E2 · Độ trễ khứ hồi",
                   "100 MiB, mất gói 0%, 100 Mbit/s, N = 4 · " + ci_note(s), has)]


def categorical_x(ax, labels):
    ax.set_xticks(range(len(labels)))
    ax.set_xticklabels(labels)
    ax.set_xlim(-0.4, len(labels) - 0.6)


def plot_e3(s):
    main = [c for c in s["cells"] if c["point"]["rtt_ms"] == 20]
    far = [c for c in s["cells"] if c["point"]["rtt_ms"] == 100]
    fig, axes = plt.subplots(1, 2, figsize=(11, 4.2), gridspec_kw={"width_ratios": [2, 1]})
    for ax, cells, title in ((axes[0], main, "RTT 20 ms"), (axes[1], far, "RTT 100 ms")):
        losses = sorted({c["point"]["loss_pct"] for c in cells})
        pos = {v: i for i, v in enumerate(losses)}
        draw_lines(ax, series({"cells": cells}, "goodput_data_mbit", lambda c: pos[c["point"]["loss_pct"]]))
        categorical_x(ax, [f"{v:g}%" for v in losses])
        ax.set_title(f"Goodput theo mất gói · {title}")
        ax.set_xlabel("mất gói trên chặng relay→receiver")
        ax.set_ylabel("Mbit/s")
        ax.set_ylim(bottom=0)
        style(ax)
    has = legend_below(fig, axes, 2)
    return [finish(fig, "E3", "e3-loss", "E3 · Mất gói",
                   "20 MiB, 100 Mbit/s, N = 4 · " + ci_note(s), has)]


def plot_e4(s):
    x_of = lambda c: c["point"]["rate_mbit"]
    fig, axes = plt.subplots(1, 2, figsize=(10, 4.2))
    data = series(s, "goodput_data_mbit", x_of)
    rates = sorted({c["point"]["rate_mbit"] for c in s["cells"]})
    axes[0].plot(rates, rates, color=INK2, linewidth=1.1, linestyle=(0, (6, 4)), zorder=1)
    if rates:
        mid = math.sqrt(rates[0] * rates[-1])
        axes[0].annotate("goodput = tốc độ liên kết", xy=(mid, mid), xytext=(-8, 8),
                         textcoords="offset points", ha="right", va="bottom", color=INK2, fontsize=8.5)
    draw_lines(axes[0], data)
    axes[0].set_title("Goodput pha dữ liệu")
    axes[0].set_ylabel("Mbit/s (log)")
    axes[0].set_yscale("log")
    draw_lines(axes[1], series(s, "cpu_s_per_gib_total", x_of))
    axes[1].set_title("CPU cả ba nút trên mỗi GiB")
    axes[1].set_ylabel("CPU-giây / GiB")
    axes[1].set_ylim(bottom=0)
    for ax in axes:
        log_x(ax, 10, lambda v, _: f"{v:g}")
        ax.set_xlabel("băng thông nút cổ chai (Mbit/s, log)")
        style(ax)
    has = legend_below(fig, axes, 2)
    return [finish(fig, "E4", "e4-bandwidth", "E4 · Băng thông",
                   "100 MiB, RTT 20 ms, mất gói 0%, N = 4 · " + ci_note(s), has)]


def plot_e5(s):
    fig, axes = plt.subplots(1, 2, figsize=(11, 4.2), sharey=True)
    for ax, loss in zip(axes, (0, 1)):
        cells = [c for c in s["cells"] if c["point"]["loss_pct"] == loss]
        draw_lines(ax, series({"cells": cells}, "goodput_data_mbit", lambda c: c["point"]["parallel"]))
        log_x(ax, 2, lambda v, _: f"{v:g}")
        ax.set_title(f"Goodput theo N · mất gói {loss}%")
        ax.set_xlabel("N (kết nối TCP / stream QUIC / kết nối QUIC), log₂")
        ax.set_ylabel("Mbit/s")
        ax.set_ylim(bottom=0)
        style(ax)
    has = legend_below(fig, axes, 3)
    return [finish(fig, "E5", "e5-parallel", "E5 · Song song",
                   "20 MiB, RTT 20 ms, 100 Mbit/s · croc v11 tối đa 8 kênh dữ liệu · " + ci_note(s), has)]


def plot_e6(s):
    x_of = lambda c: c["point"]["chunk_size"]
    fig, axes = plt.subplots(1, 3, figsize=(12, 4.0))
    for ax, metric, title, unit, scale in (
            (axes[0], "goodput_data_mbit", "Goodput pha dữ liệu", "Mbit/s", 1.0),
            (axes[1], "cpu_s_per_gib_total", "CPU cả ba nút trên mỗi GiB", "CPU-giây / GiB", 1.0),
            (axes[2], "peak_rss_mib_receiver", "RSS đỉnh của receiver", "MiB", 1.0)):
        draw_lines(ax, series(s, metric, x_of, scale=scale))
        log_x(ax, 2, lambda v, _: human_bytes(v).replace(" ", " "))
        ax.set_title(title)
        ax.set_ylabel(unit)
        ax.set_xlabel("kích thước chunk (log₂)")
        ax.set_ylim(bottom=0)
        style(ax)
    return [finish(fig, "E6", "e6-chunk", "E6 · Kích thước chunk (chỉ Croc-QUIC)",
                   "100 MiB, RTT 20 ms, mất gói 0%, 100 Mbit/s, N = 4 · 32 KiB là chunk của croc v11 · "
                   + ci_note(s), False)]


def dot_rows(ax, s, metric, rows, row_of, scale=1.0):
    """Cleveland dot plot: one row per category, one dot per system."""
    offsets = {"baseline": -0.12, "quic-first": 0.0, "quic": 0.12, "quic-conns": 0.0}
    for system in ORDER:
        spec = SYSTEMS[system]
        ys, xs, lo, hi = [], [], [], []
        for cell in s["cells"]:
            if cell["system"] != system or system not in offsets:
                continue
            r = row_of(cell)
            st = stat(cell, metric)
            if r not in rows or st is None:
                continue
            y = rows.index(r) + offsets[system]
            ys.append(y)
            xs.append(st[0] * scale)
            lo.append(st[1] * scale)
            hi.append(st[2] * scale)
        if not ys:
            continue
        ax.hlines(ys, lo, hi, color=spec["color"], linewidth=1.2, alpha=0.8)
        ax.plot(xs, ys, linestyle="none", marker=spec["marker"], markersize=7, markerfacecolor=spec["color"],
                markeredgecolor=SURFACE, markeredgewidth=1.0, label=spec["name"])
    ax.set_yticks(range(len(rows)))
    ax.set_yticklabels(rows)
    ax.set_ylim(len(rows) - 0.5, -0.5)
    ax.set_xlim(left=0)
    style(ax, ygrid=False, xgrid=True)


def plot_e7(s):
    rows = ["gso-on", "gso-off"]
    row_of = lambda c: c["label"]
    fig, axes = plt.subplots(1, 4, figsize=(13, 3.4), sharey=True)
    for ax, metric, title in ((axes[0], "cpu_s_per_gib_sender", "CPU sender"),
                              (axes[1], "cpu_s_per_gib_relay", "CPU relay"),
                              (axes[2], "cpu_s_per_gib_receiver", "CPU receiver"),
                              (axes[3], "goodput_data_mbit", "Goodput pha dữ liệu")):
        dot_rows(ax, s, metric, rows, row_of)
        ax.set_title(title)
        ax.set_xlabel("Mbit/s" if metric.startswith("goodput") else "CPU-giây / GiB")
    has = legend_below(fig, axes, 2)
    return [finish(fig, "E7", "e7-gso", "E7 · Mạng nhanh: chi phí CPU khi bật/tắt offload",
                   "1 GiB, RTT 1 ms, 1 Gbit/s, N = 4 · gso-on: TSO/GSO/GRO + UDP GSO của quic-go · "
                   + ci_note(s), has)]


def plot_e8(s):
    rows = []
    for cell in s["cells"]:
        if cell["label"] not in rows:
            rows.append(cell["label"])
    pretty = {r: r.replace("mixed:200:1KiB:50MiB", "200 tệp 1 KiB–50 MiB").replace(
        "tree:3:4:5:1MiB", "cây 3 tầng, 105 tệp 1 MiB").replace("x", " × ") for r in rows}
    fig, axes = plt.subplots(1, 2, figsize=(11, 3.8), sharey=True)
    dot_rows(axes[0], s, "t_total_ms", rows, lambda c: c["label"], scale=1 / 1000)
    axes[0].set_title("Thời gian tổng T0→T6")
    axes[0].set_xlabel("giây")
    dot_rows(axes[1], s, "goodput_total_mbit", rows, lambda c: c["label"])
    axes[1].set_title("Goodput toàn phiên (byte / T0→T6)")
    axes[1].set_xlabel("Mbit/s")
    axes[0].set_yticklabels([pretty[r] for r in rows])
    has = legend_below(fig, axes, 2)
    return [finish(fig, "E8", "e8-files", "E8 · Nhiều tệp",
                   "RTT 20 ms, mất gói 0%, 100 Mbit/s, N = 4, gửi tuần tự · " + ci_note(s), has)]


# The third round compares croc v11, the croc-quic of E1 to E8 and the final
# one. quic-prev, the state between the two, stays in the tables only.
ROUND3 = ("baseline", "quic-first", "quic")


def as_final(plot):
    """Names quic for what it is in the third round: the final croc-quic."""
    def wrapped(s):
        old = SYSTEMS["quic"]
        SYSTEMS["quic"] = dict(old, name="croc-quic sau tối ưu")
        try:
            return plot(s)
        finally:
            SYSTEMS["quic"] = old
    return wrapped


@as_final
def plot_opt4(s):
    cells = [c for c in s["cells"] if not c["point"].get("first")]
    sizes = sorted({c["bytes"] for c in cells})
    fig, axes = plt.subplots(1, len(sizes), figsize=(12, 4.2))
    for ax, size in zip(axes, sizes):
        mine = [c for c in cells if c["bytes"] == size]
        draw_lines(ax, series({"cells": mine}, "t_total_ms", lambda c: c["point"]["rtt_ms"]), ROUND3)
        ax.set_title(f"Tệp {human_bytes(size)}")
        ax.set_xlabel("RTT đầu-cuối (ms)")
        ax.set_ylabel("ms")
        ax.set_ylim(bottom=0)
        style(ax)
    has = legend_below(fig, axes, 3)
    return [finish(fig, "OPT4", "opt4-small", "OPT4 · Tổng thời gian T0→T6 của tệp nhỏ",
                   "mất gói 0%, 100 Mbit/s, N = 4 · " + ci_note(s), has)]


@as_final
def plot_opt5(s):
    """E3's loss sweep again, with the first and the final croc-quic."""
    cells = [c for c in s["cells"] if c["point"]["rtt_ms"] == 20]
    losses = sorted({c["point"]["loss_pct"] for c in cells})
    pos = {v: i for i, v in enumerate(losses)}
    fig, axes = plt.subplots(1, 2, figsize=(11, 4.2))
    for ax, metric, scale, title, unit in (
            (axes[0], "goodput_data_mbit", 1.0, "Goodput theo mất gói", "Mbit/s"),
            (axes[1], "t_total_ms", 1e-3, "Tổng thời gian theo mất gói", "giây")):
        draw_lines(ax, series({"cells": cells}, metric, lambda c: pos[c["point"]["loss_pct"]], scale=scale), ROUND3)
        categorical_x(ax, [f"{v:g}%" for v in losses])
        ax.set_title(title)
        ax.set_xlabel("mất gói trên chặng relay→receiver")
        ax.set_ylabel(unit)
        ax.set_ylim(bottom=0)
        style(ax)
    has = legend_below(fig, axes, 3)
    return [finish(fig, "OPT5", "opt5-loss", "OPT5 · Mất gói, trước và sau tối ưu",
                   "20 MiB, RTT 20 ms, 100 Mbit/s, N = 4 · " + ci_note(s), has)]


@as_final
def plot_opt6(s):
    rows = []
    for cell in s["cells"]:
        if cell["label"] not in rows:
            rows.append(cell["label"])
    names = {"1000x4KiB": "1000 × 4 KiB", "1000x100KiB": "1000 × 100 KiB", "50x4MiB": "50 × 4 MiB",
             "mixed200": "200 tệp 1 KiB–50 MiB"}
    pretty = []
    for r in rows:
        head, _, rtt = r.rpartition("-rtt")
        pretty.append(f"{names.get(head, head)}, RTT {rtt} ms")
    fig, ax = plt.subplots(figsize=(10, 4.0))
    dot_rows(ax, s, "t_total_ms", rows, lambda c: c["label"], scale=1 / 1000)
    ax.set_title("Thời gian tổng T0→T6")
    ax.set_xlabel("giây")
    ax.set_yticklabels(pretty)
    has = legend_below(fig, [ax], 3)
    return [finish(fig, "OPT6", "opt6-files", "OPT6 · Nhiều tệp, trước và sau tối ưu",
                   "mất gói 0%, 100 Mbit/s, N = 4 · " + ci_note(s), has)]


PLOTTERS = {"E1": plot_e1, "E2": plot_e2, "E3": plot_e3, "E4": plot_e4, "E5": plot_e5, "E6": plot_e6,
            "E7": plot_e7, "E8": plot_e8, "OPT4": plot_opt4, "OPT5": plot_opt5, "OPT6": plot_opt6}


def main():
    exps = sys.argv[1:] or list(PLOTTERS)
    for exp in exps:
        if exp not in PLOTTERS:
            print(f"{exp}: no figure defined", file=sys.stderr)
            continue
        s = load(exp)
        if s is None:
            print(f"{exp}: no summary (run analyze.py first)", file=sys.stderr)
            continue
        for path in PLOTTERS[exp](s):
            print(os.path.relpath(path, BENCH))


if __name__ == "__main__":
    main()
