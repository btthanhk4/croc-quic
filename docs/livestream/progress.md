# Nhật ký tiến độ: livestream qua relay SFU

Đặc tả gốc: `DAC_TA_LIVESTREAM_QUIC_SERVER_SFU.docx` (v5.0, của nhóm; không nằm trong repo). Bản đặc tả đã tối ưu: `docs/livestream/spec.md` (v5.1). Kết quả đo: `docs/livestream/results.md`.

## Trạng thái (17/12/2026, 08:30 giờ Việt Nam)

| Phần | Trạng thái |
|---|---|
| Gói `src/livestream`: định dạng gói, khóa, control, relay SFU (Hub), Host, Viewer, jitter buffer | xong; unit test và 15 test tích hợp xanh với `-race` |
| Sửa mã cũ: `codephrase`, `pakekey`, `quictransport`, `tcp` | xong |
| Web UI (Studio/Player, WebCodecs), `croc live`, cờ relay | xong (`src/livestream/webui`, `src/cli/live.go`) |
| Công cụ đo `benchmark/livebench` + `ac0.sh`, `ac2.sh`, `ac5.sh`; `benchmark/livestream/ui/run_ui.sh` | xong |
| LS-AC0..LS-AC6 | đạt; số liệu ở `docs/livestream/results.md` |
| Triển khai relay có live lên `croc-quic.service` (EC2) | xong 16/12 19:22Z, bản cũ giữ ở `/usr/bin/croc.pre-live` |
| Studio/Player qua relay ở Sydney | đo 17/12 01:15Z: trễ từ lúc đọc khung tới lúc vẽ trung vị 171 ms (LocalSteadyClock) / 251,5 ms (AudioClock); `results.md` mục 6 |

## Đã giải quyết trong đợt tối ưu tốc độ (17/12)

- Vào phòng qua đường xa từng mất khoảng 810 ms (gần 5,6 RTT). Nay viewer gửi lời xin khóa cùng yêu cầu vào relay và relay phát hình ngay khi streamer trả lời (`spec.md` mục 3); số đo ở `results.md` mục 8.
- Đứt mạng 5 s từng hồi phục chậm hơn đứt 12 s. Nay streamer bỏ kết nối sau 3 s im lặng và nối lại phòng; số đo ở `results.md` mục 8.

## Còn mở

- Với AudioClock, độ trễ tăng khoảng 57 ms khi laptop khựng lúc mở thêm trình duyệt và không giảm lại; chưa rõ nguyên nhân.
- Camera thật và màn hình thật chưa thử. Tệp MP4, và màn hình cùng webcam giả của trình duyệt, đã thử ngày 18/12 (`benchmark/results/demo-rehearsal-20261218/`). Webcam giả có lượt bị chính Edge làm mất (`Requested device not found`).
- Nên thêm `Viewer.RequestKeyframe()` cho trang tải lại; hiện bridge giữ bản sao GOP gần nhất.

## Quyết định thiết kế lệch đặc tả gốc (ghi vào spec.md)

- Relay không giữ khóa: kiểm chữ ký chat và join_req được (khóa công khai), không giải mã được media.
- Tên room phía relay: `live-sfu-v2:host:<RoomID>`, `live-sfu-v2:view:<RoomID>`, thêm `live-sfu-v2:resume:<RoomID>` cho resume_room.
- Keyframe được hạn gửi 2 s thay vì 500 ms (ở 200 kbit/s một keyframe 360p khoảng 12 kB mất gần 0,5 s chỉ riêng thời gian truyền, chưa kể tiếng và mất gói).
- Nâng tầng simulcast lùi dần (10 s, gấp đôi khi lên lại thất bại, tối đa 160 s).
- AAD bọc khóa có thêm ViewerPub, để relay thay khóa trong join_req chỉ làm hỏng giải bọc.
- pong mang thêm `host_rtt_ms`, jitter window lấy RTT lớn hơn của hai chặng.
