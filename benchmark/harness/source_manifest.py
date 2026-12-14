#!/usr/bin/env python3
"""Record the source state that built a pair of measured binaries.

    source_manifest.py --quic-sha SHA256 --baseline-sha SHA256 --purpose TEXT
        [--baseline-repo ../croc-v11.7.2]

Writes benchmark/results/build/source-<UTC>.json: for croc-quic and the
baseline checkout, the git HEAD, `git status --porcelain`, and the SHA-256 of
every tracked or untracked (not ignored) file among the build inputs, that is
what `go build` reads: src/, main.go, profile.go, go.mod and go.sum.
The binaries come from benchmark/harness/build-binaries.sh; pass their
SHA-256 as printed by `sha256sum`.
"""
import argparse
import datetime
import hashlib
import json
import os
import subprocess
import sys

QUIC = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
INPUT_PREFIXES = ("src/", "main.go", "profile.go", "go.mod", "go.sum")


def git(repo, *args):
    return subprocess.run(["git", "-C", repo, *args], capture_output=True, text=True, check=True).stdout


def tree(repo):
    files = git(repo, "ls-files", "-co", "--exclude-standard", "-z").split("\0")
    out = {}
    for f in sorted(x for x in files if x):
        if not f.startswith(INPUT_PREFIXES):
            continue
        p = os.path.join(repo, f)
        if not os.path.isfile(p):
            continue
        with open(p, "rb") as fh:
            out[f] = hashlib.sha256(fh.read()).hexdigest()
    digest = hashlib.sha256("".join(f"{h}  {f}\n" for f, h in out.items()).encode()).hexdigest()
    return {
        "head": git(repo, "rev-parse", "HEAD").strip(),
        "status_porcelain": git(repo, "status", "--porcelain").splitlines(),
        "input_files": len(out),
        "input_tree_sha256": digest,
        "files": out,
    }


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    ap.add_argument("--quic-sha", required=True)
    ap.add_argument("--baseline-sha", required=True)
    ap.add_argument("--purpose", required=True)
    ap.add_argument("--baseline-repo", default=os.path.join(QUIC, "..", "croc-v11.7.2"))
    a = ap.parse_args(argv)
    now = datetime.datetime.now(datetime.timezone.utc)
    rec = {
        "written": now.isoformat(timespec="seconds"),
        "purpose": a.purpose,
        "binaries_sha256": {"croc-baseline": a.baseline_sha, "croc-quic": a.quic_sha},
        "croc-quic": tree(QUIC),
        "baseline": tree(os.path.abspath(a.baseline_repo)),
    }
    outdir = os.path.join(QUIC, "benchmark", "results", "build")
    os.makedirs(outdir, exist_ok=True)
    path = os.path.join(outdir, f"source-{now:%Y%m%dT%H%M%SZ}.json")
    with open(path, "w", encoding="utf-8", newline="\n") as fh:
        json.dump(rec, fh, indent=1, ensure_ascii=False)
        fh.write("\n")
    for k in ("croc-quic", "baseline"):
        print(k, rec[k]["head"][:12], rec[k]["input_files"], "files", rec[k]["input_tree_sha256"][:16])
    print(path)


if __name__ == "__main__":
    sys.exit(main())
