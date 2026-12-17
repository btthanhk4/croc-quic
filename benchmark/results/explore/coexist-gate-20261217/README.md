# Vì sao bản cuối chiếm nhiều băng thông

Chạy ngay sau OPT3 (17/12/2026, 15:39–15:43Z) với cùng `coexist.py`, hàng đợi và tệp; bản giao (`croc-quic-r4`, SHA-256 `4cba5313…`), 5 lượt mỗi ô. Trong batch này, hệ thống `quic-reno` **không** phải bản Reno: nó là bản giao với `CROC_LOSS_GATE=0`, tức tắt thay đổi 2 ("không giảm tốc vì mất gói ngẫu nhiên").

| Hàng đợi | tắt thay đổi 2 | bản giao |
|---|---:|---:|
| 125 gói | 75 % (74–77) | 81 % (80–88) |
| 375 gói | 61 % (57–67) | 82 % (69–88) |

Phần lớn mức chiếm đến từ việc giả lập 4 luồng và các thay đổi khác; thay đổi 2 làm tăng thêm, rõ nhất khi hàng đợi dài.
