# Tối ưu tốc độ đợt hai (17/12/2026)

Sáu thay đổi, mỗi thay đổi xử lý một chỗ chậm đã đo được, kèm số đo trước và sau trong cùng lab.

## Thay đổi

| # | Thay đổi | Chỗ còn chậm trước đó | Mã |
|---|---|---|---|
| 1 | Một kết nối QUIC giả lập 4 luồng Reno: mất gói thì cửa sổ nhân 0,925 thay vì 0,7, mỗi RTT tăng 4 gói thay vì 1 | Mất gói từ 1 %: chậm hơn croc v11 29–105 % (E3, E5), vì 4 stream chung một cửa sổ | `third_party/quic-go` (`Config.CongestionFlows`), `src/quictransport/params.go` |
| 2 | Vào relay trực tiếp qua TLS: mật khẩu relay và tên room đi trong khung đầu tiên, không chạy PAKE với relay | Thêm 1 RTT của chặng client–relay trước khi vào room | `src/tcp/direct.go` |
| 3 | Viewer vào phòng trong lúc Player làm nóng bộ giải mã; chỉ `ready_media` chờ Player | Player làm nóng xong mới bắt đầu vào phòng | `ViewerConfig.MediaReady`, `src/livestream/webui/bridge.go` |
| 4 | Player làm nóng bằng một keyframe đen 720p nhúng sẵn (3.646 byte) | Làm nóng 1,8–2,3 s, phần lớn để khởi động bộ mã hóa H.264 | `live.js` (`WARMUP_KEYFRAME`) |
| 5 | Streamer bỏ kết nối sau 3 s không nghe gì từ relay và nối lại phòng; mỗi lần quay số ngắn (1,5 s, tăng tới 5 s) | Đứt 5 s: ≤ 5,3 s mới có hình lại (bộ hẹn giờ phát lại đã lùi) | `src/livestream/host.go`, `params.go` |
| 6 | Bộ đệm tiếng của Player theo jitter của cả tiếng và hình (20 ms sau gói chậm nhất trong 2 s), đệm thừa thì bỏ 1 gói 20 ms | Bộ đệm tiếng cố định 60 ms | `live.js` (`playAudio`) |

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

(điền sau khi đo)
