#!/bin/bash
# Detached driver for the AWS lab host, run as root by systemd-run:
#   AC-6-lab and AC-8-lab, then the campaign, one experiment after another.
# The host is kept quiet while it runs: the public relay, Docker and the
# periodic system timers are stopped, and started again at the end, however
# the driver ends short of SIGKILL.
set -u
export BENCH_USER=ubuntu PYTHONDONTWRITEBYTECODE=1
R=/home/ubuntu/croc-quic
LOG=/root/logs/driver.log
EXPS=${EXPS:-E2 E5 E3 E7 E4 E8 E1 E6}
TIMERS="apt-daily.timer apt-daily-upgrade.timer fwupd-refresh.timer sysstat-collect.timer sysstat-summary.timer
        sysstat-rotate.timer motd-news.timer man-db.timer dpkg-db-backup.timer logrotate.timer
        update-notifier-download.timer"
mkdir -p /root/logs
log() { echo "=== $* $(date -u +%FT%TZ)" >> "$LOG"; }
restore() {
  systemctl start $TIMERS >> "$LOG" 2>&1
  systemctl start containerd docker.socket docker croc-quic >> "$LOG" 2>&1
  chown -R ubuntu:ubuntu "$R/benchmark/results" /home/ubuntu/cqbench 2>/dev/null
  log "timers, docker and the public relay started again; driver done"
}
trap restore EXIT
trap 'exit 143' TERM INT HUP

log "driver start ($EXPS)"
systemctl stop $TIMERS >> "$LOG" 2>&1
systemctl stop croc-quic docker.socket docker containerd >> "$LOG" 2>&1
log "stopped: timers, docker, public relay"
cd "$R"

if [ "${SKIP_ACCEPTANCE:-0}" != 1 ]; then
  log "acceptance AC-6-lab AC-8-lab start"
  timeout 3h python3 benchmark/acceptance/acceptance.py AC-6-lab AC-8-lab >> /root/logs/acceptance-ac6-ac8.log 2>&1
  log "acceptance exit $?"
  if [ -f benchmark/results/acceptance/environment.json ]; then
    mv benchmark/results/acceptance/environment.json benchmark/results/acceptance/environment-AC-6-8-lab.json
  fi
  rm -rf /home/ubuntu/cqbench/data/seed424242 /home/ubuntu/cqbench/recv-ac*
  log "acceptance datasets removed; $(df -h / | tail -1)"
fi

CLEAN_DATASETS=1 CAMPAIGN_LOG=/root/logs/campaign.log EXP_TIMEOUT=6h bash benchmark/harness/campaign.sh $EXPS
log "campaign exit $?; $(df -h / | tail -1)"
