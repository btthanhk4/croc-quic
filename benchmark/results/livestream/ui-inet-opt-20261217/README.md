# Client mới và client cũ qua relay ở Sydney (17/12/2026, 04:10–04:14Z)

Lệnh: `REMOTE_RELAY=… run_ui.sh <thư mục> 100`. Studio và hai Player chạy trên laptop ở Việt Nam, mọi gói đi qua relay công khai ở Sydney. **Relay lúc đó vẫn là bản trước tối ưu**, nên lượt này cũng kiểm việc client mới lùi về cách vào relay cũ.

| Chỉ số | `client-old` | `client-new` (commit `2a783737`) |
|---|---|---|
| Mở trang tới khung đầu được vẽ, viewer 1 / viewer 2 | 3.302 / 3.534 ms | 1.058 / 1.120 ms |
| Vào phòng (`join_ms`) | 766 / 743 ms | 1.057 / 940 ms |
| Trễ quay → hiện, trung vị | 222 / 170 ms | 248 / 167 ms |
| Khung bị bỏ ở bộ đệm, gói bị từ chối | 0, 0 | 0, 0 |

`join_ms` của client mới dài hơn vì relay cũ đóng luồng ở lần thử đầu, client phải mở kết nối khác. Relay mới thì không có bước này.
