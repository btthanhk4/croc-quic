# Nghiệm thu chạy lại trên bản cuối (17–18/12/2026)

Máy đo: EC2 m7i-flex.large, ap-southeast-2; lab ba network namespace như `../acceptance/`. Bản nộp là commit `f714d89c` (binary Linux SHA-256 `f369856c…`).

| Phép kiểm | Commit đo | Kết quả |
|---|---|---|
| AC-2, AC-3, AC-4, AC-5, kiểm pcap theo RFC | `524d0213` | đạt cả năm |
| AC-6-lab: tệp 5 GiB, ngắt ba kiểu rồi chạy lại | `9d02fb31` | đạt |
| AC-8-lab lượt 1 | `9d02fb31` | **trượt**: sender 1,228 |
| AC-8-lab lượt 2 | `f64c9460` | đạt: sender 1,101 |
| AC-8-lab lượt 3 | `f714d89c` | đạt: sender 1,063 |
| AC-8-lab lượt 4 | `f714d89c` | đạt: sender 1,138 |
| AC-1 (phần CI, không dựng lại image Docker) và test Go của AC-6, AC-7, AC-8 | `f714d89c` | đạt (`../ci/20261217-181245/`) |

Từ `524d0213` tới `f714d89c`, mã nguồn chỉ khác tệp `src/livestream/webui/assets/live.js` (trang Studio và Player). Đường truyền tệp của các bản trên vì vậy giống hệt nhau.

## AC-2 tới AC-5

Lệnh: `sudo python3 benchmark/acceptance/acceptance.py AC-2 AC-3 AC-4 AC-5`, rồi `quic_pcap_check.py`. Binary SHA-256 `fc3a6a61…`.

Lần chạy trước đó trong cùng buổi, trên commit `63df6a9c`, **trượt AC-5**: khi UDP bị chặn, lệnh vẫn thoát mã 1 và không gửi gói TCP nào, nhưng chỉ in `context deadline exceeded`, không nêu UDP. Nguyên nhân là luồng chờ kết nối đang mở trả lỗi trần khi hết giờ. Commit `524d0213` sửa và thêm test. Dữ liệu của lần trượt bị lần chạy lại ghi đè nên không còn.

## AC-6-lab

Tệp 5 GiB có SHA-256 khớp. Kill receiver: sender thoát lỗi sau 32,2 s. Kill relay: receiver và sender thoát sau 35,3 và 45,1 s. Ctrl-C ở sender: receiver thoát sau 0,10 s. Chạy lại cùng mã, relay chuyển 1,069, 1,076 và 1,067 lần số byte còn thiếu; bản đầu là 1,049 lần.

## AC-8-lab: sát ngưỡng

Tiêu chí: VmHWM (bộ nhớ đỉnh) khi gửi 5 GiB không quá 1,2 lần khi gửi 100 MiB, cho sender và receiver. Mỗi lượt gửi 100 MiB ba lần (lấy trung vị) và 5 GiB một lần.

| | Bản đầu | Lượt 1 | Lượt 2 | Lượt 3 | Lượt 4 |
|---|---|---|---|---|---|
| Sender, 5 GiB (MiB) | 19,3 | 26,7 | 23,6 | 23,0 | 24,5 |
| Sender, tỷ lệ | 1,008 | **1,228** | 1,101 | 1,063 | 1,138 |
| Receiver, tỷ lệ | 1,016 | 0,993 | 0,986 | 0,991 | 0,994 |

Bản cuối đạt 3 trong 4 lượt, và lượt trượt vượt ngưỡng ở sender khoảng 0,6 MiB. Nhiều khả năng sender dùng thêm bộ nhớ vì nó gửi liền mạch tới 8 MiB trước khi chờ xác nhận. Đo riêng trên loopback, phần bộ nhớ còn dùng (live heap) của sender giữ 6–8 MB suốt 5 GiB (bản đầu 2 MB), không tăng dần theo kích thước tệp, nên đây không phải rò rỉ. Số đo riêng này không lưu dữ liệu thô.

Đã thử ép bộ gom rác chạy dày hơn (`GOGC=50`): không ổn định hơn (sender 1,132, receiver 1,297), nên bỏ.

Relay không có ngưỡng trong AC-8: tỷ lệ của nó là 1,57–1,62, bản đầu 1,40. Số file descriptor của relay về đúng mức nghỉ ở cả bốn lượt.

## Ghi chú về `environment*.json`

- Dòng thuật toán tắc nghẽn còn ghi "croc-quic leaves it unchanged". Câu đó cũ: bản cuối có vá Reno, xem `third_party/quic-go/CROC-QUIC-PATCH.md`.
- `environment-lab.json` (máy lúc chạy lượt 3) ghi `"git": "92f9ca79-dirty"` vì đó là bản mã nguồn nằm sẵn trên máy đo. Binary được dựng ở nơi khác và chép lên; đối chiếu bằng SHA-256.
