"""Read-only clock comparison, WSL side: wait for go1, read the clocks,
wait for go2, read again, print the elapsed times. Gives up after 5 min."""
import os, sys, time
d = sys.argv[1]
fd = os.open("/dev/ptp_hyperv", os.O_RDONLY)
PTP = ((~fd) << 3) | 3
def read():
    return (time.clock_gettime(time.CLOCK_MONOTONIC), time.clock_gettime(time.CLOCK_MONOTONIC_RAW),
            time.clock_gettime(PTP), time.time())
def wait(name):
    end = time.monotonic() + 300
    while not os.path.exists(os.path.join(d, name)):
        if time.monotonic() > end:
            sys.exit("timeout waiting for " + name)
        time.sleep(0.0005)
    return read()
a = wait("go1")
b = wait("go2")
names = ("monotonic", "monotonic_raw", "ptp", "realtime")
with open(os.path.join(d, "wsl.out"), "w") as f:
    for n, x, y in zip(names, a, b):
        f.write(f"{n} {y - x:.6f}\n")
