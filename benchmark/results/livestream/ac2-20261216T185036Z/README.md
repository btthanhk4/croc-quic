# LS-AC2: viewer mạng yếu, simulcast (16/12/2026, 18:50–18:54Z)

Lệnh: `bash benchmark/livebench/ac2.sh`, commit `fbc6baeb`, trên lab 3 namespace của máy EC2 (trễ 5 ms mỗi chiều).

- **Ca a:** netem trên chặng relay → viewer yếu: `rate 600kbit loss 2% limit 18`.
- **Ca b:** `rate 200kbit loss 5% limit 10`. Trạng thái qdisc trước và sau mỗi ca ở `*-qdisc-*.txt`.
- **Streamer:** `livebench host -simulcast`, 720p 2 Mbit/s 30 fps và 360p 300 kbit/s 24 fps.
- **Viewer:** 3 viewer khỏe cùng namespace với streamer, 1 viewer yếu ở namespace bên kia; mọi viewer chọn tầng tự động.
- **Dữ liệu:** `*-weak.jsonl` và `*-healthy.jsonl` ghi mỗi giây, mỗi viewer: tầng, fps (khung jitter buffer giao trong giây đó), trễ, RTT, jitter window. Bảng tóm tắt: `summary.md`.

Lần chạy đầu bị treo vì lỗi script, xem `../aborted/`.
