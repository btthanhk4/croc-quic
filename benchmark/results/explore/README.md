# Đo thăm dò

Các phép đo ở đây giúp chọn hướng làm. Chúng có ít lượt hơn các thí nghiệm chính thức và không dùng cho kết luận về tốc độ trong báo cáo.

## `CCX/`: chọn bộ điều khiển tắc nghẽn (17/12/2026, máy lab EC2)

Tệp 20 MiB, 100 Mbit/s, N = 4, mất gói từng gói một trên chặng relay → receiver; 4 lượt đo sau 1 lượt khởi động. Cả ba binary đã có đường ống và vào relay trực tiếp, chỉ khác bộ điều khiển. Cấu hình: `CCX.config.json`. Tổng thời gian, trung vị, ms:

| RTT, mất gói | 4 luồng Reno (`quic-prev`) | thêm cổng mất gói ngẫu nhiên (`quic`) | BBR (`quic-alt`) |
|---|---|---|---|
| 20 ms, 0 % | 1.836 | 1.837 | 1.835 |
| 20 ms, 1 % | 2.315 | 1.840 | 1.836 |
| 20 ms, 5 % | 5.846 | 1.852 | 1.889 |
| 100 ms, 0 % | 2.177 | 2.162 | 2.160 |
| 100 ms, 1 % | 11.429 | 2.220 | 2.251 |
| 100 ms, 5 % | 28.280 | 2.380 | 2.420 |
| 290 ms, 0 % | 3.173 | 2.896 | 2.896 |
| 290 ms, 1 % | 31.933 | 3.265 | 3.281 |

BBR không nhanh hơn Reno có cổng ở điểm nào, nên croc-quic giữ Reno có cổng: sửa ít mã hơn và vẫn giảm tốc khi hàng đợi đầy.

## `windows-1000files-20261217/`: nhiều tệp nhỏ trên Windows

1.000 tệp 100 KB qua loopback của laptop, 5 lượt, bản nộp trước (`croc-handed.exe`, commit `2a783737`) so với bản cuối. `times.txt` là số đo, `win_files.py` là kịch bản, `binaries.txt` là SHA-256. Trung vị: 5,49 s [5,39–5,59] còn 2,43 s [2,27–2,65].

## `compress-20261217/`: dung lượng sau nén

Chunk 32 KiB nén bằng Huffman (croc) so với DEFLATE mức 1 (croc-quic): mã nguồn Go còn 28,1 % thay vì 62,6 %, nhật ký JSON 20,7 % thay vì 64,4 %, tệp chạy 59,9 % thay vì 74,9 %.
