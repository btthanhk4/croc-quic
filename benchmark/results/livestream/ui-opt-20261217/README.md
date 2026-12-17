# Trình duyệt trên một máy, sau tối ưu tốc độ (17/12/2026)

Lệnh: `run_ui.sh <thư mục> 100` trên laptop Windows, Edge không giao diện, kịch bản như `ui-20261216T191134Z`: viewer 1 từ đầu, viewer 2 vào sau 30 s, Studio đổi nguồn giữa chừng.

| Lượt | Mã | Ghi chú |
|---|---|---|
| run-1, run-2, run-3 | bộ đệm tiếng theo jitter, ba biến thể | **đã loại**: sau một lần máy khựng, bộ đệm phình tới 600–800 ms và Player bỏ 30 khung/s trong nhiều giây. run-3 bị dừng ở giây ~97 |
| run-4 | mã được giữ: bộ đệm tiếng cố định như cũ, cộng keyframe làm nóng nhúng sẵn và vào phòng song song | dùng cho báo cáo |

`picture_after_page_ms` (từ lúc trang bắt đầu làm nóng bộ giải mã tới khi khung đầu được vẽ) không phụ thuộc bộ đệm tiếng, nên cả bốn lượt đều dùng được cho chỉ số này. Cùng chỉ số của bản cũ tính lại từ `ui-20261216T191134Z`.
