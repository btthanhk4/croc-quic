#!/bin/bash
# Run experiments one after another, as root:
#     sudo benchmark/harness/campaign.sh E2 E3 E5 ...
# Each experiment gets its own batch under benchmark/results/raw/<EXP>/ and
# at most EXP_TIMEOUT (default 6h); the log goes to CAMPAIGN_LOG.
# Re-running the same command after an interruption continues each
# unfinished batch (bench.py --resume) and skips the finished ones.
# Under WSL keep the launching session open: the distro shuts down when its
# last session ends, and everything in it stops.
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
for exp in "$@"; do
  echo "=== $exp start $(date -u +%FT%TZ)" >> "$log"
  timeout "${EXP_TIMEOUT:-6h}" python3 bench.py --exp "$exp" --resume >> "$log" 2>&1
  echo "=== $exp exit $? $(date -u +%FT%TZ)" >> "$log"
done
python3 lab.py down >> "$log" 2>&1
echo "=== campaign done $(date -u +%FT%TZ)" >> "$log"
