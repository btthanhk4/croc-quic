# Livestream trong trình duyệt qua relay đã triển khai (17/12/2026, 01:15–01:17Z)

Lượt này đo Studio và Player thật (Edge headless) qua relay `croc-quic.service` trên EC2 ap-southeast-2, bản build `ec773ab0` (`../deploy-20261216T192219Z/`).

## Bố trí

- Laptop Windows 11 ở Việt Nam chạy streamer `croc live` (Studio) và 2 viewer `croc live --code …` (Player), mỗi trang trong một Edge headless riêng.
- Mọi gói đi laptop → relay ở Sydney → laptop, RTT mỗi chặng khoảng 144 ms (trung vị `rtt_ms` trong `go_stats`).
- Streamer và viewer cùng một máy nên dùng chung một đồng hồ. Vì vậy độ trễ từ lúc Studio đọc khung tới lúc Player vẽ là phép đo trực tiếp, không phải phép cộng.
- Binary: `croc.exe` build Windows từ mã hiện tại, SHA-256 bắt đầu bằng `14e8547a87734af1` (cùng binary với lượt A của `../ui-20261216T191134Z/`).
- Kịch bản như `../ui-20261216T191134Z/`:
  - Studio phát canvas, simulcast, đổi sang webcam giả ở giây 55, về canvas ở giây 70, tắt mic ở giây 80, kết thúc ở giây 92;
  - viewer 1 vào từ đầu, bật âm thanh;
  - viewer 2 vào sau 30 s, không bật âm thanh.

Lệnh (mật khẩu relay đọc từ tệp tạm, xóa ngay sau lượt chạy):

```bash
CROC_EXE=croc.exe REMOTE_RELAY=<relay>:9009 REMOTE_FP=<SHA-256 chứng chỉ relay> REMOTE_PASS=<tệp mật khẩu> \
  bash benchmark/livestream/ui/run_ui.sh <thư-mục> 100
python -I benchmark/livestream/ui/analyze_ui.py <thư-mục> > summary.json
```

## Kết quả

### Độ trễ từ lúc Studio đọc khung tới lúc Player vẽ

Chưa gồm độ trễ của camera và màn hình. Chỉ tính các giây có khung được vẽ.

| Viewer, đồng hồ | Số giây | Trung vị | P95 | Nhỏ nhất – lớn nhất |
|---|---|---|---|---|
| 1, AudioClock (loa bật) | 58 | 251,5 ms | 287 ms | 216 – 341 ms |
| 1, LocalSteadyClock (sau khi tắt mic) | 13 | 171 ms | (dưới 30 mẫu) | 161 – 181 ms |
| 2, LocalSteadyClock | 41 | 171 ms | 190 ms | 160 – 376 ms |

- Giá trị lớn nhất của mỗi viewer (341 và 376 ms) rơi vào giây đầu tiên sau khi vào phòng. Bỏ giây đó thì lớn nhất là 288 ms và 207 ms.
- Ở lượt trên một máy (`../ui-20261216T191134Z/`), phần trình duyệt có trung vị 19 ms với LocalSteadyClock và 95,5 ms với AudioClock. Phần mạng qua Sydney đo ở tầng Go có p50 khoảng 148 ms (`../inet-20261216T192312Z/`). Phép cộng trước đây ước lượng khoảng 170 ms và 245 ms; lượt này đo trực tiếp được 171 ms và 251,5 ms.
- Với AudioClock, độ trễ tăng từ khoảng 225 ms lên khoảng 282 ms ở giây 31 sau khi viewer 1 vào, đúng lúc viewer 2 khởi động Edge trên cùng laptop. Sau đó không giảm lại. Nguyên nhân chưa xác định; một khả năng là bộ đệm phát âm thanh dài thêm khi laptop khựng.

### LS-AC1: đồng bộ hình–tiếng

| Viewer, đồng hồ | Khung vẽ | \|delta\| ≤ 30 ms / khung vẽ | Tính cả khung bỏ |
|---|---|---|---|
| 1, AudioClock | 1.678 | 1.666 (99,3 %) | 99,0 % (5 khung bỏ) |
| 1, LocalSteadyClock | 378 | 376 (99,5 %) | 99,5 % |
| 2, LocalSteadyClock | 1.166 | 1.153 (98,9 %) | 96,8 % (25 khung bỏ) |

Ngưỡng của đặc tả là ≥ 95 %. Cả ba dòng đạt qua RTT 144 ms.

### LS-AC4: vào phòng qua Internet

Mốc 0 là lúc croc bắt đầu vào phòng (`join_start`).

| Viewer | Vào phòng xong (`joined`) | Khung đầu tới Go | Vẽ khung đầu | Vẽ khung đầu, tính từ `joined` |
|---|---|---|---|---|
| 1 (vào từ đầu) | 816 ms | 972 ms | 1.003 ms | 187 ms |
| 2 (vào sau 30 s) | 807 ms | 961 ms | 993 ms | 186 ms |

- Vào phòng mất khoảng 810 ms, gần 5,6 RTT. Thời gian này gồm bắt tay QUIC, bắt tay với relay và trao khóa PAKE với streamer qua relay. Streamer cũng ở xa relay, nên mỗi lượt đi về giữa viewer và streamer đi qua hai chặng. Lượt này chưa tách thời gian của từng bước.
- Sau khi vào phòng, khung đầu tiên từ GOP cache được vẽ sau 186–187 ms, tức khoảng 1 RTT để khung tới Go (154 ms) cộng khoảng 30 ms giải mã và vẽ.
- Tiêu chí < 500 ms của LS-AC4 đã đạt trên một máy (79–83 ms tính từ `join_start`). Qua đường RTT 144 ms, tính từ `join_start` thì mất khoảng 1 s, phần lớn là thời gian bắt tay.

### Đổi nguồn nóng

- Studio đổi canvas → webcam giả ở giây 55,1. Webcam giả không cho khung nào: trang ghi sự kiện `problem` và `reopen` (`host.jsonl`), `sent_video` đứng ở 2.856 từ giây 54 tới giây 69.
- Đây là lỗi đã gặp ở lượt B của `../ui-20261216T191134Z/`: Edge headless không mở được webcam giả lần đầu giữa phiên, sau nguồn canvas.
- Cả hai viewer giữ kết nối suốt khoảng đứng hình. Hình chạy lại 30 khung/s ngay khi Studio đổi về canvas ở giây 69,1.
- Đây là lý do `go_fps.seconds_below_20 = 16` trong `summary.json`. Ngoài khoảng này, cả hai viewer nhận trung vị 30 khung/s, tầng 720p.

### Phía Go

- 0 khung bị jitter buffer bỏ (`skipped`), 0 gói bị từ chối xác thực (`rejected`), 0 lỗi giải mã ở trang.
- Jitter window tự giãn lên khoảng 258 ms. Đây là hạn chờ khung thiếu, không phải độ trễ phát; trong lượt này không lần nào phải bỏ khung vì hết hạn.

## Tệp

- `host.jsonl`, `viewer1.jsonl`, `viewer2.jsonl`: nhật ký từng tiến trình (định dạng như `../ui-20261216T191134Z/README.md`).
- `*.log`: đầu ra của croc và Edge. Chỉ có địa chỉ `127.0.0.1` của trang cục bộ; mã mời đã hết hiệu lực khi phiên kết thúc.
- `*-snapshot-*.jpg`: ảnh khung hình. Ảnh của Studio ở giây 65 đen, vì đó là lúc webcam giả không cho khung.
- `summary.json`: đầu ra của `analyze_ui.py`.
