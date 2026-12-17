# Diễn tập tự động mọi chức năng của bản demo

Hai script chạy lại các cảnh trong `docs/demo.md` trên Windows: gọi `croc-quic.exe` như người dùng, bấm trang Studio và Player trong Edge không cửa sổ (qua DevTools), so SHA-256, đọc mã thoát và số khung hình mỗi giây. Kết quả nằm ở `benchmark/results/demo-rehearsal-*/`.

```powershell
pip install websocket-client
$env:CROC_DEMO_DIR = "C:\demo"        # thư mục có các tệp mẫu mà docs/demo.md liệt kê
python benchmark/rehearsal/rehearse.py <croc-quic.exe> <relay:cổng> <SHA-256 chứng chỉ> <tệp chứa mật khẩu relay> <thư mục kết quả> all
python benchmark/rehearsal/rehearse_more.py <croc-quic.exe> <relay:cổng> <SHA-256 chứng chỉ> <tệp chứa mật khẩu relay> <thư mục kết quả> all
```

- `rehearse.py`: gửi tệp, thư mục, văn bản, ngắt rồi chạy lại, từ chối, sai mã, giới hạn tốc độ, chặn UDP, relay giả, và toàn bộ livestream.
- `rehearse_more.py`: `--zip`, `--exclude`, 8 luồng, tệp trùng tên, `--confirm`, đếm socket, và `docs/demo/ngat-mang.ps1`.
- Bên gửi, bên nhận và trình duyệt cùng chạy trên một máy. Webcam và màn hình là nguồn giả của Edge. Cảnh "chặn UDP" chỉ có ý nghĩa khi relay ở máy khác.
- Log trong thư mục kết quả có thể chứa dòng lệnh kèm mật khẩu relay: không đưa log vào repo, chỉ đưa `ket-qua.json`.
