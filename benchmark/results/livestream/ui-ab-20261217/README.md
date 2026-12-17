# So sánh bản cũ và bản mới trong trình duyệt, chạy xen kẽ (17/12/2026, 03:43–04:03Z)

Lệnh: `run_ui.sh <thư mục> 100` trên laptop Windows, Edge không giao diện, mọi tiến trình trên một máy. Viewer 1 vào từ đầu, viewer 2 vào sau 30 s, Studio đổi nguồn giữa chừng. Mỗi lượt có `summary.json` (`analyze_ui.py`).

| Thư mục | Bản |
|---|---|
| `run-*-old` | croc-quic trước đợt tối ưu (bản đang chạy trên relay ở Sydney, SHA-256 `14e8547a…`) |
| `run-*-new-4flows` | bản tối ưu, relay còn giả lập 4 luồng cho cả viewer |
| `run-*-new` | bản cuối: kết nối livestream dùng 1 luồng (commit `2a783737`) |

| Chỉ số | cũ (4 lượt, 8 lượt xem) | mới (3 lượt, 6 lượt xem) |
|---|---|---|
| Mở trang tới khung đầu được vẽ (`picture_after_page_ms`), trung vị | 2.698 ms (2.031–3.587) | 672 ms (238–1.078) |
| Khung hiện lệch ≤ 30 ms, tính cả khung bỏ vì trễ | 96,9–99,9 % | 97,4–99,4 % |
| Khung bị bỏ ở bộ đệm, mỗi lượt xem | 0–12 | 0–21 |

Bản trung gian `new-4flows` (3 lượt, 6 lượt xem): mở trang 222–1.200 ms, khung đúng 91,7–99,2 %, bỏ 0–28 khung. Lượt thấp nhất (91,7 %, dưới ngưỡng 95 % của LS-AC1) là viewer 2 của `run-3`. Bản này không được giữ.

Số khung bị bỏ dao động theo lúc laptop khựng; hai bản đều gặp.
