# Nhật ký tiến độ: livestream qua relay SFU

Đặc tả gốc: `DAC_TA_LIVESTREAM_QUIC_SERVER_SFU.docx` (v5.0, của nhóm; không nằm trong repo). Bản đặc tả đã tối ưu: `docs/livestream/spec.md` (chưa viết).

## Trạng thái (17/12/2026)

| Phần | Trạng thái |
|---|---|
| Gói `src/livestream`: định dạng gói, khóa, control, relay SFU (Hub), Host, Viewer, jitter buffer | đã viết, build qua; chưa có test |
| Sửa mã cũ: `codephrase` (GenerateLive/ParseLive), `pakekey` (PurposeLive), `quictransport` (LiveClientConfig/LiveRelayConfig, EnableLive), `tcp` (WithLive, rẽ nhánh `live-sfu-v2:`) | đã viết, build qua |
| Web UI (Studio/Player), `croc live`, cờ relay | đang làm (agent riêng) |
| Unit test + integration test (LS-AC3, LS-AC4, LS-AC5 bằng Go) | chưa |
| Công cụ đo tải `benchmark/livebench` (LS-AC0) | chưa |
| Triển khai EC2, chạy LS-AC0..LS-AC6 | chưa |

## Quyết định thiết kế lệch đặc tả gốc (ghi vào spec.md)

- Relay không giữ khóa: kiểm chữ ký chat và join_req được (khóa công khai), không giải mã được media.
- Tên room phía relay: `live-sfu-v2:host:<RoomID>`, `live-sfu-v2:view:<RoomID>`, thêm `live-sfu-v2:resume:<RoomID>` cho resume_room.
- Keyframe được hạn gửi 2 s thay vì 500 ms (ở 200 kbit/s một keyframe 360p mất gần 1 s).
- Nâng tầng simulcast lùi dần (10 s, gấp đôi khi lên lại thất bại, tối đa 160 s).
- AAD bọc khóa có thêm ViewerPub, để relay thay khóa trong join_req chỉ làm hỏng giải bọc.
- pong mang thêm `host_rtt_ms`, jitter window lấy RTT lớn hơn của hai chặng.
