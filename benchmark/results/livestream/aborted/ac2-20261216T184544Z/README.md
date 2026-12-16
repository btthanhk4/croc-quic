# Lần chạy LS-AC2 bị bỏ (16/12/2026, 18:45Z)

`ac2.sh` ở commit `76cb4b14` kết thúc mỗi ca bằng một lệnh `wait` không đối số. Lệnh này chờ cả relay, cũng là tiến trình nền của script, nên script treo sau ca (a). Ca (a) chạy đủ 100 s, dữ liệu của nó nằm ở đây. Ca (b) chưa chạy.

Script đã sửa ở `fbc6baeb` (chỉ `wait` các tiến trình đo), và cả hai ca được chạy lại trong `ac2-*` cùng thư mục cha. Số liệu báo cáo lấy từ lần chạy lại. Thư mục này chỉ giữ làm bằng chứng.
