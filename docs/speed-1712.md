# Tối ưu tốc độ đợt hai (17/12/2026)

Năm thay đổi được giữ lại, mỗi thay đổi xử lý một chỗ chậm đã đo được, kèm số đo trước và sau trong cùng lab.

## Thay đổi

| # | Thay đổi | Chỗ còn chậm trước đó | Mã |
|---|---|---|---|
| 1 | Một kết nối QUIC giả lập 4 luồng Reno (chỉ khi truyền tệp; livestream dùng 1 luồng): mất gói thì cửa sổ nhân 0,925 thay vì 0,7, mỗi RTT tăng 4 gói thay vì 1 | Mất gói từ 1 %: chậm hơn croc v11 29–105 % (E3, E5), vì 4 stream chung một cửa sổ | `third_party/quic-go` (`Config.CongestionFlows`), `src/quictransport/params.go` |
| 2 | Vào relay trực tiếp qua TLS: mật khẩu relay và tên room đi trong khung đầu tiên, không chạy PAKE với relay | Thêm 1 RTT của chặng client–relay trước khi vào room | `src/tcp/direct.go` |
| 3 | Viewer vào phòng trong lúc Player làm nóng bộ giải mã; chỉ `ready_media` chờ Player | Player làm nóng xong mới bắt đầu vào phòng | `ViewerConfig.MediaReady`, `src/livestream/webui/bridge.go` |
| 4 | Player làm nóng bằng một keyframe đen 720p nhúng sẵn (3.646 byte) | Làm nóng 1,8–2,3 s, phần lớn để khởi động bộ mã hóa H.264 | `live.js` (`WARMUP_KEYFRAME`) |
| 5 | Streamer bỏ kết nối sau 3 s không nghe gì từ relay và nối lại phòng; mỗi lần quay số ngắn (1,5 s, tăng tới 5 s) | Đứt 5 s: ≤ 5,3 s mới có hình lại (bộ hẹn giờ phát lại đã lùi) | `src/livestream/host.go`, `params.go` |

Tương thích:

- relay mới vẫn nhận PAKE của client cũ;
- client mới gặp relay cũ (relay đóng luồng khi không hiểu khung đầu tiên) thì mở kết nối mới và chạy PAKE (`ErrDirectAdmissionUnsupported`);
- `CROC_CONGESTION_FLOWS=1` và `CROC_LEGACY_RELAY_HANDSHAKE=1` tắt thay đổi 1 và 2, chỉ dùng cho thí nghiệm.

## Cách đo

- **Truyền tệp:** lab và harness của E1–E8 (`benchmark/harness/bench.py`).
  - OPT1 (`benchmark/configs/OPT1.json`): mất gói như E3.
  - OPT2 (`benchmark/configs/OPT2.json`): thiết lập phiên như E2, tệp 10 MiB.
  - Mỗi ô 10 lượt đo sau 2 lượt khởi động, thứ tự xáo ngẫu nhiên.
  - Ba hệ thống trong cùng một batch:
    - `baseline`: croc v11.7.2;
    - `quic-reno`: binary mới với `CROC_CONGESTION_FLOWS=1` và `CROC_LEGACY_RELAY_HANDSHAKE=1`, tức croc-quic trước đợt này;
    - `quic`: croc-quic mới.
- **Livestream:**
  - `ac5.sh` (đứt mạng) và `ac2.sh` (viewer yếu) trên lab;
  - Studio/Player trong Edge trên laptop và qua relay ở Sydney (`run_ui.sh`, `analyze_ui.py`, chỉ số mới `picture_after_page_ms`).

## Kết quả

### Mất gói (OPT1)

252 lượt, 210 lượt đo, 0 lượt hỏng (`benchmark/results/processed/OPT1/summary.md`, biểu đồ `benchmark/plots/OPT1/opt1-loss.png`). Tệp 20 MiB, 100 Mbit/s, N = 4; trung vị.

| Điểm | Goodput `baseline` / `quic-reno` / `quic` (Mbit/s) | Tổng thời gian `quic` so với `baseline` | so với `quic-reno` |
|---|---|---|---|
| RTT 20 ms, 0 % | 94,5 / 94,7 / 94,7 | không phân biệt được | không phân biệt được |
| 0,5 % | 74,0 / 68,6 / 94,7 | −24,3 % | −26,3 % |
| 1 % | 57,9 / 35,9 / 89,0 | −34,6 % | −57,8 % |
| 2 % | 36,2 / 21,5 / 90,7 | −61,3 % | −74,9 % |
| 5 % | 15,2 / 13,1 / 45,1 | −67,6 % | −69,9 % |
| RTT 100 ms, 0 % | 77,3 / 87,9 / 87,9 | −17,7 % | không phân biệt được |
| RTT 100 ms, 1 % | 12,8 / 5,8 / 22,6 | −42,4 % | −72,6 % |

CPU khi mất gói giảm 23–41 % so với `quic-reno`, và vẫn gấp 2,0–3,5 lần `baseline`.

### Chia băng thông (OPT3)

48 lượt, 0 lượt hỏng (`benchmark/harness/coexist.py`, `benchmark/results/raw/OPT3/20261217-031733/summary.md`). croc tranh một nút cổ chai 100 Mbit/s, RTT 20 ms, với 4 luồng TCP; mất gói chỉ do tràn hàng đợi. Chia đều theo luồng thì croc được 50 %. Trung vị 8 lượt:

| Hàng đợi | `baseline` | `quic-reno` | `quic` |
|---|---|---|---|
| 125 gói (15 ms) | 35 % (24–43) | 40 % (36–46) | 61 % (60–74) |
| 375 gói (45 ms) | 24 % (17–34) | 19 % (15–32) | 43 % (35–62) |

Bản mới giành băng thông mạnh hơn croc v11 khoảng 1,8 lần, nằm quanh mức chia đều. Chưa tìm nguyên nhân croc v11 chỉ được 24–35 % dù cũng có 4 luồng. Muốn nhường hơn thì hạ `CongestionFlows`.

### Thiết lập phiên (OPT2)

108 lượt, 90 lượt đo, 0 lượt hỏng (`benchmark/results/processed/OPT2/summary.md`). Tệp 10 MiB, trung vị.

| RTT | `baseline` | `quic-reno` | `quic` | bớt so với `quic-reno` |
|---|---|---|---|---|
| 20 ms | 134,6 ms | 94,8 ms | 75,0 ms | 19,8 ms |
| 100 ms | 576,0 ms | 375,8 ms | 315,4 ms | 60,4 ms |
| 200 ms | 1.126 ms | 725,6 ms | 616,2 ms | 109,4 ms |

Phần bớt được khớp với một vòng client–relay (RTT/2) cộng khoảng 10 ms cố định. Phần cố định chưa đo tách.

### Livestream

| Chỉ số | trước | sau | Nguồn |
|---|---|---|---|
| Mở trang Player tới khi thấy hình, một máy, trung vị (khoảng) | 2,70 s (2,03–3,59) | 0,67 s (0,24–1,08) | `ui-ab-20261217` |
| Như trên, qua relay ở Sydney (relay còn bản cũ), 2 viewer | 3,30 và 3,53 s | 1,06 và 1,12 s | `ui-inet-opt-20261217` |
| Khung lệch hình–tiếng ≤ 30 ms, mỗi lượt xem | 96,9–99,9 % | 97,4–99,4 % | `ui-ab-20261217` |
| Đứt mạng 5 s: có hình lại sau khi nối | ≤ 5,3 s | ≤ 1,3 s | `ac5-*` |
| Đứt mạng 12 s | ≤ 1,3 s | ≤ 1,3 s | `ac5-*` |
| Viewer 600 kbit/s, mất gói 2 %: FPS | 24 | 24 | `ac2-*` |
| Viewer 200 kbit/s, mất gói 5 %: FPS | 4 | 4 | `ac2-*` |

Thư mục nằm trong `benchmark/results/livestream/`.

**Sửa sau khi đo:** lúc đầu relay giả lập 4 luồng cho cả viewer. Ở 200 kbit/s viewer chỉ còn 1 fps với độ trễ 1,5 s, so với 5 fps và 0,84 s khi dùng 1 luồng (`ac2b-flows-20261217/`, 4 lượt xen kẽ mỗi bên). Relay giờ gọi `Conn.SetCongestionFlows(1)` khi client vào phòng livestream.

## Thử nghiệm bị loại: bộ đệm tiếng co giãn theo jitter

Player phát tiếng qua bộ đệm cố định 60 ms. Ba biến thể co giãn theo gói chậm nhất trong hai giây gần đây đều làm hỏng phát: sau một lần máy khựng, đệm phình tới 600–800 ms và co lại rất chậm, hàng đợi hình tràn, Player bỏ 30 khung/s trong nhiều giây. Lượt cuối chỉ có 52,7 % khung đúng ±30 ms, so với 97–98 % khi trả về bộ đệm cố định (`benchmark/results/livestream/ui-opt-20261217/`). Đã gỡ.
