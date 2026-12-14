#!/usr/bin/env python3
"""Generate the benchmark datasets of one or more experiments ahead of time.

    python3 benchmark/datasets/make_datasets.py E1 E3           # into $BENCH_WORK/data
    python3 benchmark/datasets/make_datasets.py --out DIR E1    # elsewhere
    python3 benchmark/datasets/make_datasets.py --dry-run       # sizes only, all experiments

Optional: bench.py creates any missing dataset itself before the first run
of a batch. Datasets are not stored in the repository. Every file is
AES-256-CTR keystream keyed by "<seed>:<workload>:<file>" (the experiment's
seed from benchmark/configs/<EXP>.json), so the same command always writes
the same bytes, and the bytes are incompressible. Each dataset gets a
manifest with every file's size and SHA-256 (files up to 2 GiB), in the
layout and format bench.ensure_dataset reads: generated into
$BENCH_WORK/data, a dataset is reused by the harness instead of rebuilt.

Workload syntax (bench.workload_files): "100MiB" (one file), "100x1MiB"
(N files of one size), "mixed:N:MIN:MAX" (N log-uniform sizes),
"tree:DEPTH:FANOUT:FILES:SIZE" (a directory tree). Needs openssl.
"""
import argparse
import glob
import json
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(os.path.dirname(HERE), "harness"))
import bench  # noqa: E402  (same generator and layout as the harness)

DIGEST_LIMIT = 2 * 1024 * bench.MiB  # bench.ensure_dataset hashes files up to 2 GiB


def datasets(cfg):
    """[(workload, seed)] of an experiment, each workload once."""
    seen = {}
    for point in cfg["points"]:
        p = dict(cfg["defaults"])
        p.update(point)
        seen.setdefault(bench.dataset_name(p["workload"]), (p["workload"], cfg["seed"]))
    return list(seen.values())


def make(out, workload, seed):
    """Write one dataset unless its manifest exists; return (manifest path, created)."""
    files = bench.workload_files(workload, seed)
    base = os.path.join(out, f"seed{seed}", bench.dataset_name(workload))
    manifest_path = base + ".manifest.json"
    if os.path.exists(manifest_path):
        return manifest_path, False
    manifest = {}
    for rel, size in files:
        path = os.path.join(base, rel) if len(files) > 1 else base + ".bin"
        bench.keystream_file(path, size, f"{seed}:{workload}:{rel}")
        manifest[rel] = {"size": size, "sha256": bench.file_digest(path) if size <= DIGEST_LIMIT else None}
    with open(manifest_path, "w") as f:
        json.dump(manifest, f, indent=1, sort_keys=True)
    return manifest_path, True


def human(n):
    if n < 1024:
        return f"{n} B"
    for unit in ("KiB", "MiB"):
        n /= 1024
        if n < 1024:
            return f"{n:.1f} {unit}"
    return f"{n / 1024:.1f} GiB"


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("experiments", nargs="*", help="experiment ids (default: every benchmark/configs/E*.json)")
    parser.add_argument("--out", default=os.path.join(bench.WORK, "data"),
                        help="output directory (default: $BENCH_WORK/data, where bench.py looks)")
    parser.add_argument("--dry-run", action="store_true", help="print the datasets and their sizes, write nothing")
    args = parser.parse_args()

    exps = args.experiments or sorted(os.path.splitext(os.path.basename(p))[0]
                                      for p in glob.glob(os.path.join(bench.CONFIGS, "E*.json")))
    total = 0
    for exp in exps:
        cfg = bench.load_config(exp)
        for workload, seed in datasets(cfg):
            files = bench.workload_files(workload, seed)
            size = sum(s for _, s in files)
            total += size
            line = f"{exp:4s} seed {seed}  {workload:24s} {len(files):5d} file(s) {human(size):>10s}"
            if args.dry_run:
                print(line, flush=True)
                continue
            manifest_path, created = make(args.out, workload, seed)
            print(f"{line}  {'written' if created else 'exists '} {manifest_path}", flush=True)
    print(f"total {human(total)} (an experiment's datasets are counted once per experiment)")


if __name__ == "__main__":
    main()
