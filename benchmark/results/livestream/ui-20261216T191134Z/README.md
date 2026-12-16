# Livestream qua Web UI: chạy thật trên laptop với Edge headless (LS-AC1, LS-AC4)

Hai lượt chạy ngày 17/12/2026 (giờ UTC 16/12) trên laptop Windows 11, i7-1165G7 (4 nhân), mọi thứ chạy trên một máy:

- relay croc-quic trên `127.0.0.1:19009` (UDP);
- streamer `croc live`, Studio trong một Edge headless;
- viewer 1 `croc live --code …`, Player trong Edge headless thứ hai, mở ngay từ đầu, **bật âm thanh** (`unmute=1`);
- viewer 2 vào **sau 30 s**, Player trong Edge headless thứ ba, **không bật âm thanh**.

Vì relay, streamer và viewer cùng ở một máy, các số ở đây không có độ trễ mạng thật. Kết quả nói về đường đi trong trình duyệt và trong croc (mã hóa WebCodecs, cầu WebSocket, SFU, jitter buffer, giải mã, đồng hồ phát). Kịch bản có mạng thật (RTT 120 ms, mất gói) không nằm trong thư mục này.

## Cách chạy

Kịch bản: `benchmark/livestream/ui/run_ui.sh`, tóm tắt số liệu: `benchmark/livestream/ui/analyze_ui.py`.

```bash
CROC_EXE=croc-quic.exe bash benchmark/livestream/ui/run_ui.sh <thư-mục-kết-quả> 100
python -I benchmark/livestream/ui/analyze_ui.py <thư-mục-kết-quả> > summary.json
```

Kịch bản dùng các tham số kiểm thử mà trang hiểu (`live.js`):

- `autostart` chọn nguồn đầu tiên;
- `switch=canvas@6,webcam@55,canvas@70` đổi nguồn nóng theo giây;
- `mute=80` tắt mic ở giây 80;
- `end=92` kết thúc live;
- `snapshot=…` chụp khung hình (JPEG trong thư mục).

Edge chạy với `--use-fake-device-for-media-stream`: webcam và mic là thiết bị giả của Chromium (hình thử, tiếng bíp). "Cam ảo" là canvas vẽ đồng hồ dòng phát, kèm tiếng bíp 1 kHz đúng mỗi giây.

Viewer 2 dùng một Edge đã khởi động từ đầu lượt, trang mở qua DevTools (`/json/new`). Lý do: ở lượt thử đầu, khởi động một Edge mới làm laptop khựng khoảng 2 s, và viewer 1 mất hình đúng lúc đó.

Mỗi tệp `*.jsonl` là nhật ký một tiến trình (`--metrics-file`):

- `player_metrics`: trang gửi mỗi giây;
- `go_stats`: thống kê phía Go;
- `join_start`, `joined`, `first_video_go`: mốc thời gian phía Go;
- `page_event`: sự kiện trong trang (khung đầu tiên tới, giải mã, vẽ, đổi nguồn…).

`summary.json` do `analyze_ui.py` sinh ra.

| Lượt | Thư mục | Giờ bắt đầu (UTC) | Binary (SHA-256, 16 ký tự đầu) | Nguồn của Studio |
|---|---|---|---|---|
| A | `run-a-webcam-first/` | 2026-12-16T19:11:34Z | `14e8547a87734af1` (mã hiện tại) | webcam → canvas (3,8 s) → webcam (53,0 s) → canvas (67,8 s) |
| B | `run-b-canvas-first/` | 2026-12-16T19:04:41Z | `f0581fc38db4390f` | canvas → webcam (53,9 s, **không có hình**) → canvas (67,9 s) |

Binary của lượt B cũ hơn mã hiện tại ở hai điểm, cả hai thuộc tầng 360p:

- lịch chọn khung cho tầng 360p: bản cũ chỉ ra khoảng 15 khung/s, bản mới chọn 4 trên 5 khung;
- bộ đếm `sent_low`.

Hai viewer trong cả hai lượt đều xem tầng 720p, nên các số đồng bộ dưới đây không phụ thuộc vào thay đổi này.

## Kết quả

**Cách đo độ lệch.** delta = TsOffsetMs của khung − đồng hồ chủ, đo đúng lúc vẽ.

- "Đạt ≤ 30 ms / khung vẽ": số khung vẽ có |delta| ≤ 30 ms, chia cho số khung đã vẽ.
- "Tính cả khung bỏ": mẫu số cộng thêm các khung bị bỏ, vì quá trễ (delta < −80 ms) hoặc vì hàng đợi vẽ đầy.

Quy tắc vẽ theo đặc tả giữ khung khi delta > +30 ms, nên khung tới sớm được vẽ ở delta gần +30 ms.

### LS-AC1: đồng bộ hình–tiếng (Hybrid Master Clock)

| Lượt | Viewer, đồng hồ | Thời gian đo | Khung vẽ | Đạt ≤ 30 ms / khung vẽ | Tính cả khung bỏ |
|---|---|---|---|---|---|
| A | 1, AudioClock (loa bật) | 75 s | 2.059 | 2.059 (100%) | 100% (0 khung bỏ) |
| A | 1, LocalSteadyClock sau khi tắt mic | 13 s | 375 | 373 (99,5%) | 99,5% |
| A | 2, LocalSteadyClock (chưa bật loa) | 57 s | 1.545 | 1.542 (99,8%) | 98,6% (19 khung bỏ) |
| B | 1, AudioClock | 61 s | 1.794 | 1.793 (99,9%) | 99,9% |
| B | 1, LocalSteadyClock sau khi tắt mic | 12 s | 358 | 357 (99,7%) | 99,4% |
| B | 2, LocalSteadyClock | 45 s | 1.278 | 1.277 (99,9%) | 99,5% |

Ngưỡng của đặc tả là ≥ 95%. Cả sáu dòng đều vượt, kể cả khi tính khung bỏ.

Khi streamer tắt mic, Player của viewer 1 tự chuyển từ AudioClock sang LocalSteadyClock (trường `clock_mode`) và vẫn vẽ 30 khung/s. Viewer 2 chưa bao giờ bật loa nên chạy LocalSteadyClock suốt.

Độ trễ từ lúc Studio đọc khung tới lúc Player vẽ (cùng đồng hồ máy, nên chưa gồm độ trễ của camera):

| Lượt | Viewer, đồng hồ | Trung vị | Lớn nhất |
|---|---|---|---|
| A | 1, AudioClock | 95,5 ms | 177 ms |
| A | 2, LocalSteadyClock | 19 ms | 111 ms |
| B | 1, AudioClock | 117 ms | 131 ms |
| B | 2, LocalSteadyClock | 19 ms | 438 ms |

Với AudioClock, hình chờ tiếng: Player phát âm thanh trễ 60 ms sau lúc gói tới, cộng độ trễ đầu ra 42 ms mà AudioContext báo.

Phía Go: 0 khung bị jitter buffer bỏ (`skipped`), 0 gói bị từ chối xác thực (`rejected`), 0 lỗi giải mã ở trang.

### LS-AC4: vào muộn (GOP cache) và đổi nguồn nóng

Viewer 2 vào sau 30 s. Mốc 0 là lúc croc bắt đầu vào phòng (`join_start`), tức sau khi trang đã sẵn sàng:

| Lượt | Vào phòng xong (`joined`) | Khung đầu tới Go (keyframe từ GOP cache) | Tới trang | Giải mã xong | **Vẽ khung đầu** |
|---|---|---|---|---|---|
| A | 33 ms | 34 ms | 57 ms | 77 ms | **79 ms** |
| B | 35 ms | 36 ms | 57 ms | 81 ms | **83 ms** |

Ngưỡng của đặc tả: < 500 ms.

Có một điều kiện cần nói rõ. Trước khi vào phòng, Player "làm nóng" bộ giải mã: mã hóa một khung đen rồi giải mã nó (`player_ready`). Bước này mất 1.838 ms và 1.968 ms ở lượt A, 2.068 ms và 1.914 ms ở lượt B. Ở một lượt thử trước khi có bước này (không lưu trong repo), lần giải mã đầu tiên tốn khoảng 600 ms: khung đầu tới trang ở 99 ms nhưng chỉ giải mã xong ở 708 ms. Như vậy, tính từ lúc mở trang tới lúc thấy hình, viewer 2 mất khoảng 2 s; phần nằm trong phòng là 79–83 ms.

**Đổi nguồn nóng.**

- **Lượt A** đổi webcam → canvas → webcam → canvas. Cả hai viewer giữ kết nối và nhận `source_switched` 3 lần. Hình không bị gián đoạn: trung vị 30 khung/s khi nguồn là canvas, 20 khung/s khi nguồn là webcam giả (thiết bị chỉ cho 20 fps). Không giây nào dưới 20 khung/s, trừ giây đầu tiên của mỗi viewer, khi khung đầu tiên còn đang tới.
- **Lượt B**: Edge headless mở được webcam giả nhưng track kết thúc ngay, không có khung nào. Trang tự mở lại nguồn sau 3 s nhưng Chromium trả lỗi `Requested device not found` (sự kiện `problem` và `reopen` trong `host.jsonl`). Hình đứng từ giây 53,9 tới 67,9. Viewer vẫn giữ kết nối và hình chạy lại ngay khi Studio đổi về canvas.

Ở các lượt thử trước (không lưu trong repo), lỗi này lặp lại mỗi lần webcam giả được mở lần đầu giữa phiên, sau nguồn canvas. Khi webcam được mở ngay lúc trang khởi động thì các lần mở lại sau đó phần lớn chạy được. Chưa thử với camera thật.

### Simulcast và âm thanh ở Studio (lượt A)

- Studio gửi trung bình 50,2 khung video/s (720p + 360p). Riêng tầng 360p: 22,8 khung/s; khi nguồn là webcam giả, thiết bị chỉ cho 20 fps.
- Âm thanh: trung bình 42,6 gói Opus/s, vì 12 s cuối mic bị tắt.
- Đường âm thanh: MediaStreamTrackProcessor.
- Sai số dấu thời gian âm thanh, đo bằng tiếng bíp của cam ảo (bíp bắt đầu đúng ở mỗi giây của đồng hồ dòng phát): trung vị của 20 lần bíp gần nhất là −16,5 ms.

## Lỗi tìm thấy khi chạy và đã sửa (trước các lượt A, B)

Các con số trong bảng này lấy từ những lượt thử ngắn trong lúc phát triển, không lưu trong repo. Hai lượt A, B ở trên chạy sau khi đã sửa.

| Dấu hiệu | Nguyên nhân | Sửa |
|---|---|---|
| Với AudioClock, hầu hết khung bị bỏ vì "trễ" | dấu thời gian âm thanh lấy qua WebAudio ScriptProcessor đi sau thời điểm thu | đọc âm thanh bằng MediaStreamTrackProcessor |
| AudioClock chậm hơn hình khoảng 350 ms | bộ giải mã Opus trả lô gói đầu muộn, và đồng hồ bị neo vào gói cũ | neo theo thời điểm gói tới, neo lại khi lệch quá 80 ms |
| Sau mỗi lần đổi nguồn, tiếng tụt khoảng 1 s so với hình | AudioEncoder và AudioDecoder Opus tự đếm mẫu, bỏ qua khoảng ngắt | `reset()` + `configure()` khi dòng âm thanh bị ngắt quãng (ở cả Studio và Player) |
| Vào muộn mất 695 ms mới thấy hình | khởi động bộ giải mã H.264 ở lần giải mã đầu | làm nóng bộ giải mã trước khi vào phòng |
| Tầng 360p chỉ 15 khung/s | điều kiện chọn khung theo khoảng cách tối thiểu | lịch theo thời điểm (4/5 khung) |

## Chưa đo ở đây

- LS-AC1 với RTT 120 ms;
- LS-AC2 (simulcast tự hạ tầng);
- camera, màn hình và tệp MP4 thật;
- trình duyệt có giao diện.

Màn hình (`getDisplayMedia`) và File MP4 không thử được ở chế độ headless. Lượt thử tạo tệp WebM ngay trong trang bằng MediaRecorder ra tệp không phát được ("no supported source"), nên đã bỏ cách đó.
