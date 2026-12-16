# LS-AC0, lượt 1: mọi viewer đều giải mã (16/12/2026, 18:21–18:45Z)

Máy EC2 ap-southeast-2 m7i-flex.large (2 vCPU, hai luồng của một nhân Xeon Platinum 8488C), Ubuntu, kernel 7.0, Go 1.27.5. Commit `18889924`.

- Lệnh: `bash benchmark/livebench/ac0.sh 3`.
- Relay chạy trên CPU 0. Streamer và cả N viewer chạy trong một tiến trình `livebench load` trên CPU 1, qua loopback.
- Mỗi viewer kiểm chữ ký và giải mã mọi khung.
- Viewer chọn cố định tầng 720p: 2 Mbit/s, 30 fps, mỗi giây 1 keyframe.
- Mỗi lượt khởi động 10 s rồi đo 60 s.

Bảng: `summary.md`. Dữ liệu thô:

- `n*-gso*-r*.json`: kết quả của `livebench`;
- `*-relay.jsonl`: CPU và RSS của relay, lấy mẫu mỗi giây;
- `host.txt`: thông tin máy.

**Đọc kết quả.**

- **50 và 100 viewer:** đo được relay. Viewer nhận ≥ 99,3 % số khung, trễ p95 ≤ 30,5 ms.
- **200 viewer:** không đo được relay. Bên tạo tải hết CPU trước. Streamer cùng CPU với 200 viewer chỉ phát được 1.272–1.479 trên 1.800 khung trong 60 s (`published_in_window` trong `n200-*.json`), trong khi relay chỉ dùng 39–46 % một CPU. Lượt 2 (`ac0-*` sau đó) dùng viewer nhẹ để sửa việc này.
