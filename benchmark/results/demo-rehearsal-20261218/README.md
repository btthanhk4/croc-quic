# Diễn tập mọi chức năng của bản demo (18/12/2026, giờ Việt Nam)

- **Cách chạy:** `benchmark/rehearsal/` (hai script), theo các cảnh trong `docs/demo.md`. Bên gửi, bên nhận và trình duyệt Edge cùng ở một laptop Windows.
- **Relay:** ở Sydney (EC2 ap-southeast-2, RTT khoảng 190 ms), hoặc trên chính laptop, qua địa chỉ LAN của máy.
- **Bản chạy:** commit `f714d89c`, `croc-quic.exe` SHA-256 `aed03d2f…`, relay cùng bản.

| Tệp | Nội dung | Kết quả |
|---|---|---|
| `sydney.json` | truyền tệp và livestream | 28/29; webcam giả không có hình |
| `sydney-live-2.json` | livestream, lượt hai | 18/18 |
| `sydney-them.json` | `--zip`, `--exclude`, 8 luồng, trùng tên, `--confirm`, socket, `ngat-mang.ps1` | 8/8 |
| `lan.json` | như `sydney.json`, bỏ ca chặn UDP | 28/28 |
| `lan-them.json` | như `sydney-them.json`, bỏ `ngat-mang.ps1` | 5/6; xem `khong_tcp` ở dưới |
| `truoc-9d02fb31-sydney.json` | bản trước hai lần sửa trang livestream | 29/29 |
| `truoc-f64c9460-sydney.json` | bản trước một lần sửa; relay đang bận đo AC-8 | 25/29; bốn ca tụt khung hình |

**Ba chỗ không đạt, đã xem lại:**

- **Webcam giả ở `sydney.json`:** Edge báo `Requested device not found`, và danh sách thiết bị của trình duyệt không còn webcam nào. Thiết bị giả biến mất trong trình duyệt, không phải lỗi của trang. Lượt hai có hình bình thường, 19–21 khung/s.
- **`khong_tcp` ở `lan-them.json`:** trong LAN, tệp 20 MiB đi xong sau 0,4 s, trước khi script kịp đếm socket. Lượt qua Sydney đếm được: 2 tiến trình, 0 kết nối TCP, 2 socket UDP.
- **Bốn ca ở `truoc-f64c9460-sydney.json`:** máy relay 2 vCPU lúc đó đang gửi 5 GiB cho phép đo AC-8. Chạy lại khi máy rảnh thì đạt (hai tệp `sydney*`).

**Đứt mạng, thời gian có hình lại sau khi mạng nối, bốn lượt qua Sydney:** đứt 5 s: 1,8, 1,9, 1,7, 2,3 s. Đứt 12 s: 2,9, 3,0, 7,2, 2,9 s; chưa tìm nguyên nhân của lượt 7,2 s.

**Chưa thử:** camera thật, màn hình thật, và một máy thứ hai thật trong LAN.

Log của từng ca không đưa vào đây vì có dòng lệnh kèm mật khẩu relay.
