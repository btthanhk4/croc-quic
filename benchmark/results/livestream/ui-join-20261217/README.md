# Từ lúc mở trang tới khi thấy hình, và thời gian vào phòng (17/12/2026)

Lệnh: `bash benchmark/livestream/ui/run_ui.sh <thư mục> 48` (Edge không giao diện, Cam ảo, simulcast, hai viewer), phân tích bằng `analyze_ui.py`. Qua Sydney thì thêm `REMOTE_RELAY`, `REMOTE_FP`, `REMOTE_PASS`. Mọi client chạy trên một laptop ở Việt Nam.

| Thư mục | Client | Relay |
|---|---|---|
| `local-{1,2}-final` | bản trước thay đổi 11 | cùng laptop |
| `local-{1,2}-r4` | `63df6a9c` | cùng laptop |
| `sydney-{1,2}-r4` | `63df6a9c` | Sydney, `63df6a9c`, RTT 181–197 ms |
| `sydney-ab-{1,3}-prev` | bản trước thay đổi 11 | như trên, chạy xen kẽ |
| `sydney-ab-{2,4}-new` | `524d0213` (bản giao) | như trên, chạy xen kẽ |
| `lan-1-new` | `524d0213` (bản giao) | cùng laptop, bật bằng `relay-lan.ps1`, qua địa chỉ LAN |

`join-protocol-sydney.txt`: 16 lượt vào phòng qua Sydney, gọi thẳng gói `livestream` trong một test Go tạm (một streamer, viewer vào lần lượt), không trình duyệt. Dùng để tách thời gian của giao thức khỏi thời gian của trình duyệt.

Trong trình duyệt, viewer đầu tiên của bản mới vào phòng sau 1,0–1,7 s, chậm hơn viewer thứ hai (0,61–0,82 s) và chậm hơn viewer đầu của bản trước (0,91–0,96 s). Đo thẳng giao thức không thấy lượt đầu chậm hơn. Nguyên nhân chưa rõ.
