# Sự kiện nguồn điện của máy Windows

Lab chạy trong WSL2 trên một máy xách tay. Khi máy Windows vào Modern Standby, máy ảo WSL bị dừng; khi máy chạy pin, Windows có thể hạ xung CPU. Cả hai đều làm sai số đo mà nhìn từ trong WSL thì không thấy hết (`invalid/README.md`, mục *Modern Standby và chạy pin*).

Các tệp `power-events-<từ>-<đến>.json` ở đây là bản xuất nhật ký System của Windows, nguồn Microsoft-Windows-Kernel-Power:

| Mã | Ý nghĩa | Trường thêm |
|---|---|---|
| 105 | đổi nguồn điện | `ac_online`: `true` khi cắm sạc, `false` khi chạy pin |
| 506 | vào Modern Standby | |
| 507 | ra khỏi Modern Standby | |

Giờ (`utc`) là UTC, chính xác tới mili giây. Tạo tệp bằng:

```powershell
powershell -ExecutionPolicy Bypass -File benchmark\harness\host-power-events.ps1 -Since 2026-12-14T07:00:00Z [-Until ...]
```

`analyze.py` đọc mọi tệp ở đây, ghép các sự kiện thành khoảng chạy pin (từ 105 `false` tới 105 `true` kế tiếp) và khoảng standby (từ 506 tới 507 kế tiếp), rồi loại mọi lượt nằm trong, hoặc cách chưa tới 5 s, một khoảng như vậy. Các tệp chồng thời gian lên nhau cũng không sao: sự kiện trùng chỉ được tính một lần.

## Máy lab AWS

`logind-removeipc-20261214/` ghi lại một lỗi trên máy AWS. systemd-logind xóa các tệp mốc thời gian trong /dev/shm mỗi khi một phiên SSH của user đo kết thúc. `analyze.py` không đọc thư mục này. Lượt mất mốc được nhận ra từ chính `runs.jsonl`, vì `marks_sender` hoặc `marks_receiver` rỗng.
