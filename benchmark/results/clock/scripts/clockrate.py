"""Read-only: compare the rate of CLOCK_MONOTONIC (and CLOCK_MONOTONIC_RAW)
with the Hyper-V PTP clock, which the host keeps, over an interval."""
import os, sys, time
dur = float(sys.argv[1]) if len(sys.argv) > 1 else 60
fd = os.open("/dev/ptp_hyperv", os.O_RDONLY)
PTP = ((~fd) << 3) | 3
def snap():
    # Bracket the PTP read with monotonic reads to bound the sampling error.
    m1 = time.clock_gettime(time.CLOCK_MONOTONIC)
    p = time.clock_gettime(PTP)
    m2 = time.clock_gettime(time.CLOCK_MONOTONIC)
    r = time.clock_gettime(time.CLOCK_MONOTONIC_RAW)
    w = time.time()
    return (m1 + m2) / 2, p, r, w, m2 - m1
a = snap()
time.sleep(dur)
b = snap()
dm, dp, dr, dw = b[0] - a[0], b[1] - a[1], b[2] - a[2], b[3] - a[3]
print(f"interval: monotonic {dm:.6f} s, ptp(host) {dp:.6f} s, monotonic_raw {dr:.6f} s, realtime {dw:.6f} s")
print(f"monotonic/ptp = {dm/dp:.6f} ({(dm/dp-1)*100:+.4f}%), raw/ptp = {dr/dp:.6f} ({(dr/dp-1)*100:+.4f}%), realtime/ptp = {dw/dp:.6f}")
print(f"sampling brackets: {a[4]*1e6:.1f} us, {b[4]*1e6:.1f} us")
