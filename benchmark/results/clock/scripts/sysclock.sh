#!/bin/sh
# Read-only look at time sync in the WSL system distro.
echo "== processes"; ps -eo pid,comm,args 2>/dev/null | grep -iE 'chrony|ntp|time' | grep -v grep
echo "== chrony configs"
for f in /etc/chrony.conf /etc/chrony/chrony.conf /etc/chrony.d/*; do
  [ -f "$f" ] && { echo "-- $f"; grep -vE '^(#|$)' "$f"; }
done
echo "== chronyc"; chronyc -n tracking 2>&1 | head -14; chronyc -n sources 2>&1 | head -8
