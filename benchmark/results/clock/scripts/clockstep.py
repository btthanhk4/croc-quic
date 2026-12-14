"""Read-only: watch CLOCK_REALTIME - CLOCK_MONOTONIC for a while and print
every change larger than 1 ms (a clock step), with its size."""
import sys, time
dur = float(sys.argv[1]) if len(sys.argv) > 1 else 70
end = time.monotonic() + dur
prev = time.time() - time.monotonic()
start_off = prev
steps = []
while time.monotonic() < end:
    time.sleep(0.05)
    off = time.time() - time.monotonic()
    if abs(off - prev) > 0.001:
        steps.append((time.strftime('%H:%M:%S'), round((off - prev) * 1000, 3)))
        print(f"{time.strftime('%H:%M:%S')} step {(off - prev) * 1000:+.3f} ms", flush=True)
    prev = off
print(f"{len(steps)} steps in {dur:.0f} s; net drift {(prev - start_off) * 1000:+.3f} ms")
