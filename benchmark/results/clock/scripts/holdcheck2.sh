#!/bin/bash
# One WSL session: undo the first experiment's hv_utils change, hold the
# clock with the host-offset criterion, compare with Windows' QPC, release.
S=/mnt/c/Users/Admin/AppData/Local/Temp/claude/s/201175683810/scratchpad
H=/mnt/c/Users/Admin/ltm-final/croc-quic/benchmark/harness
cd $H || exit 1
echo "uptime: $(uptime -s)"
P=/sys/module/hv_utils/parameters/timesync_implicit
echo "hv implicit was $(cat $P)"; echo Y > $P; echo "hv implicit now $(cat $P)"
python3 lab.py clock-hold > $S/clk/hold.json
python3 - $S/clk/hold.json <<'PY'
import json, sys
d = json.load(open(sys.argv[1]))
print("before", d["before"])
st = d.get("settle", {})
print("settled", st.get("settled"), "after", len(st.get("windows", [])), "windows")
for w in st.get("windows", []):
    print("  ", w["monotonic_over_raw"], w["realtime_minus_monotonic_ms"], w["tick"], w.get("host_offset_ms"))
print("after ", d.get("after"))
PY
rm -f $S/clk/go1 $S/clk/go2 $S/clk/wsl.out
touch $S/clk/ready
python3 $S/clkpair_wsl.py $S/clk
cat $S/clk/wsl.out
python3 lab.py clock
python3 lab.py clock-release
