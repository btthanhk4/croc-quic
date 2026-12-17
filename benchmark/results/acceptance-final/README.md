# AC-2…AC-5 và kiểm pcap theo RFC trên bản cuối (17/12/2026)

- **Bản đo:** commit `524d0213`, binary Linux SHA-256 `fc3a6a61…`, cùng mã với relay đang chạy ở Sydney và `croc-quic.exe` trong bộ demo.
- **Máy:** EC2 m7i-flex.large, ap-southeast-2; lab ba network namespace như `../acceptance/`.
- **Lệnh:** `sudo python3 benchmark/acceptance/acceptance.py AC-2 AC-3 AC-4 AC-5`, rồi `quic_pcap_check.py`.
- **Kết quả:** cả năm phép kiểm đạt (`result.json` trong từng thư mục).

Lần chạy trước đó trong cùng buổi, trên commit `63df6a9c`, **trượt AC-5**: khi UDP bị chặn, lệnh vẫn thoát mã 1 và không gửi gói TCP nào, nhưng chỉ in `context deadline exceeded`, không nêu UDP. Nguyên nhân là luồng chờ kết nối đang mở trả lỗi trần khi hết giờ. Commit `524d0213` sửa và thêm test. Dữ liệu của lần trượt bị lần chạy lại ghi đè nên không còn.

`environment.json` còn ghi "croc-quic leaves it unchanged" ở dòng thuật toán tắc nghẽn. Câu đó cũ: bản cuối có vá Reno, xem `third_party/quic-go/CROC-QUIC-PATCH.md`.

AC-1, AC-6, AC-7 và AC-8 của bản cuối: test Go trong CI (`../ci/`). Phần lab 5 GiB của AC-6 và AC-8 chưa chạy lại; kết quả ở `../acceptance/` là của bản đầu.
