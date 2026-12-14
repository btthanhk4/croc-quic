#!/bin/bash
# Run experiments one after another, as root:
#     sudo benchmark/harness/campaign.sh E2 E3 E5 ...
# Each experiment gets its own batch under benchmark/results/raw/<EXP>/ and
# at most EXP_TIMEOUT (default 6h); the log goes to CAMPAIGN_LOG.
# Re-running the same command after an interruption continues each
# unfinished batch (bench.py --resume) and skips the finished ones.
# Under WSL keep the launching session open: the distro shuts down when its
# last session ends, and everything in it stops. On a server, start it as a
# transient service so that it does not depend on the SSH session:
#     sudo systemd-run --unit=cq-campaign --collect --setenv=BENCH_USER=ubuntu \
#         --setenv=CLEAN_DATASETS=1 /bin/bash benchmark/harness/campaign.sh E2 E3 ...
#
# The clock is held for the whole campaign (lab.py clock-hold: Ubuntu's
# systemd-timesyncd is masked, so WSL's chronyd alone keeps the kernel
# clock, and the hold waits until CLOCK_MONOTONIC runs at the raw rate) and
# given back when the script ends, however it ends short of SIGKILL. The
# page-cache writeback limits are held at the kernel defaults the same way
# (lab.py writeback-hold: the host's vm.dirty_bytes left each 2 GiB node
# about 18 MB of dirty pages, so receivers waited for the disk).
set -u
cd "$(dirname "$0")"
log=${CAMPAIGN_LOG:-/root/logs/campaign.log}
mkdir -p "$(dirname "$log")"
release() {
  python3 lab.py writeback-release >> "$log" 2>&1
  python3 lab.py clock-release >> "$log" 2>&1
  echo "=== clock and writeback released $(date -u +%FT%TZ)" >> "$log"
}
trap release EXIT
trap 'exit 143' TERM INT HUP
echo "=== clock and writeback hold $(date -u +%FT%TZ)" >> "$log"
python3 lab.py writeback-hold >> "$log" 2>&1
python3 lab.py clock-hold >> "$log" 2>&1
python3 lab.py clock >> "$log" 2>&1
# CLEAN_DATASETS=1 deletes an experiment's datasets once it ends, for a host
# with little disk (the AWS lab host: E1 alone needs 6.6 GiB of datasets plus
# 5 GiB received). They are generated again, byte for byte, if needed.
work=${BENCH_WORK:-/home/${BENCH_USER:-thanhbt}/cqbench}
for exp in "$@"; do
  echo "=== $exp start $(date -u +%FT%TZ)" >> "$log"
  timeout "${EXP_TIMEOUT:-6h}" python3 bench.py --exp "$exp" --resume >> "$log" 2>&1
  echo "=== $exp exit $? $(date -u +%FT%TZ)" >> "$log"
  if [ "${CLEAN_DATASETS:-0}" = 1 ]; then
    seed=$(python3 -c 'import json, sys; print(json.load(open(sys.argv[1]))["seed"])' "../configs/$exp.json")
    rm -rf "$work/data/seed$seed" "$work/recv"
    echo "=== $exp datasets removed ($work/data/seed$seed) $(date -u +%FT%TZ)" >> "$log"
  fi
done
python3 lab.py down >> "$log" 2>&1
echo "=== campaign done $(date -u +%FT%TZ)" >> "$log"
