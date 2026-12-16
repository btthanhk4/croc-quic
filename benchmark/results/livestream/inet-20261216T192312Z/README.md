# Livestream qua Internet với relay đã triển khai (16/12/2026, 19:23–19:24Z)

Relay `croc-quic.service` trên EC2 ap-southeast-2, bản build `ec773ab0` (`../deploy-20261216T192219Z/`).

- Streamer và 3 viewer chạy trên một laptop Windows ở Việt Nam: `lb.exe host -simulcast` và `lb.exe view -viewers 3 -layer 0`.
- `lb.exe` là `benchmark/livebench` build cho Windows với tag `livebench`; ở đây mọi viewer đều là viewer đầy đủ.

`view.jsonl` ghi mỗi giây, mỗi viewer: fps, tầng, trễ p50/p95 từ lúc niêm phong khung tới lúc ra khỏi jitter buffer, RTT, jitter window, số khung bỏ, số gói bị từ chối. `host.jsonl` có số khung đã phát.
