#!/bin/bash
# Find the process that calls adjtimex/clock_adjtime: enable the two syscall
# trace events for 20 s, print who called, then disable them again.
T=/sys/kernel/tracing
[ -d $T/events ] || mount -t tracefs nodev $T 2>/dev/null
which strace bpftrace perf auditctl 2>/dev/null
ls $T/events/syscalls 2>/dev/null | grep -E 'adjtime|settime' || { echo "no syscall events"; exit 0; }
echo > $T/trace
for e in sys_enter_adjtimex sys_enter_clock_adjtime sys_enter_clock_settime sys_enter_settimeofday; do
  [ -e $T/events/syscalls/$e/enable ] && echo 1 > $T/events/syscalls/$e/enable
done
echo 1 > $T/tracing_on
sleep 20
for e in sys_enter_adjtimex sys_enter_clock_adjtime sys_enter_clock_settime sys_enter_settimeofday; do
  [ -e $T/events/syscalls/$e/enable ] && echo 0 > $T/events/syscalls/$e/enable
done
grep -v '^#' $T/trace | awk '{print $1, $NF}' | sort | uniq -c | sort -rn | head -20
grep -v '^#' $T/trace | head -5
