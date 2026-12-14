"""Read-only: print adjtimex tick/freq and host-realtime offset every few
seconds, to see whether something keeps changing the clock discipline."""
import ctypes, ctypes.util, os, sys, time
libc = ctypes.CDLL(ctypes.util.find_library("c"), use_errno=True)
fd = os.open("/dev/ptp_hyperv", os.O_RDONLY)
PTP = ((~fd) << 3) | 3
def tx():
    buf = ctypes.create_string_buffer(256)
    libc.adjtimex(buf)
    r = buf.raw
    g = lambda o: int.from_bytes(r[o:o+8], "little", signed=True)
    return g(88), g(16) / 65536.0, int.from_bytes(r[40:44], "little")
dur, step = float(sys.argv[1]), float(sys.argv[2])
end = time.monotonic() + dur
prev = None
m0, p0 = time.clock_gettime(time.CLOCK_MONOTONIC), time.clock_gettime(PTP)
while True:
    tick, freq, status = tx()
    m, p = time.clock_gettime(time.CLOCK_MONOTONIC), time.clock_gettime(PTP)
    rate = (m - m0) / (p - p0) - 1 if p > p0 else 0.0
    line = f"{time.strftime('%H:%M:%S')} tick={tick} freq={freq:+.3f}ppm status=0x{status:x} host-real={p - time.time():+.3f}s mono_rate_since_start={rate*100:+.4f}%"
    print(line, flush=True)
    if time.monotonic() >= end:
        break
    time.sleep(step)
