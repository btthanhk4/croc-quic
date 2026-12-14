# PILOT2 — Harness check of the E5/E6/E7/E8 code paths (not a measurement)

*Sinh tự động bởi `benchmark/analysis/analyze.py` lúc 2026-12-14T07:52:47+00:00 từ batch 20261214-074653. Không sửa tay: chạy lại `make analyze`.*

Trung vị kèm khoảng tin cậy 95% bootstrap của trung vị (10 000 lần lấy mẫu lại). Lượt khởi động và lượt đo CPU profile không tính. Lượt lỗi được đếm nhưng không vào thống kê.

## Từng ô (điểm × hệ thống)

| Điểm | Hệ thống | thành công/đo | Tổng (ms) | CI95 | CV | Setup T0→T3 (ms) | CI95 | Goodput dữ liệu (Mbit/s) | CI95 | CPU tổng (CPU-s/GiB) | RSS nhận (MiB) | chờ chunk P95 (ms) |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| N1 | baseline | 1/1 | 743.8 | — | — | 149.0 | — | 86.7 | — | 53.76 | 27.8 | 4.64 |
| N1 | quic | 1/1 | 699.3 | — | — | 123.9 | — | 91.1 | — | 100.88 | 27.7 | 4.18 |
| N8 | baseline | 1/1 | 740.1 | — | — | 156.7 | — | 90.5 | — | 62.38 | 27.8 | 6.08 |
| N8 | quic | 1/1 | 678.9 | — | — | 109.8 | — | 90.9 | — | 103.69 | 27.8 | 7.65 |
| N8 | quic-conns | 1/1 | 674.7 | — | — | 99.9 | — | 93.7 | — | 114.65 | 27.7 | 7.50 |
| N32 | quic | 1/1 | 717.5 | — | — | 135.9 | — | 88.8 | — | 140.00 | 27.8 | 12.58 |
| N32 | quic-conns | 1/1 | 704.1 | — | — | 105.5 | — | 93.3 | — | 187.72 | 27.8 | 7.12 |
| chunk1M | quic | 1/1 | 670.7 | — | — | 105.1 | — | 91.4 | — | 92.67 | 27.8 | 71.38 |
| gso-on | baseline | 1/1 | 120.5 | — | — | 30.0 | — | 663.5 | — | 38.89 | 27.7 | 0.66 |
| gso-on | quic | 1/1 | 110.1 | — | — | 29.1 | — | 754.5 | — | 48.35 | 27.7 | 0.80 |
| tree | baseline | 1/1 | 359.9 | — | — | 154.4 | — | 35.4 | — | 462.85 | 27.7 | — |
| tree | quic | 1/1 | 372.3 | — | — | 95.9 | — | 34.0 | — | 437.45 | 27.7 | — |
| mixed | baseline | 1/1 | 697.8 | — | — | 143.1 | — | 61.8 | — | 79.29 | 27.7 | — |
| mixed | quic | 1/1 | 608.5 | — | — | 102.9 | — | 65.9 | — | 128.61 | 27.7 | — |
| loss1 | baseline | 1/1 | 841.8 | — | — | 148.7 | — | 72.8 | — | 55.01 | 27.7 | 10.47 |
| loss1 | quic | 1/1 | 738.1 | — | — | 101.3 | — | 80.2 | — | 103.53 | 27.7 | 11.10 |

## So sánh A → B

Δ = trung vị B − trung vị A; "lợi ích của B" theo quy ước của đặc tả (dương là B tốt hơn: Δt = (tA − tB)/tA với thời gian, Δg = (gB − gA)/gA với goodput). CI95 của Δ bằng bootstrap độc lập từng nhóm. "Khác biệt" khi CI loại trừ 0 và |Δ| ≥ 5% trung vị A. p Mann–Whitney chỉ để tham khảo.

| So sánh | Chỉ số | A | B | Δ = B − A | Δ% | lợi ích của B | CI95 của Δ | Kết luận | p (MW) |
|---|---|---|---|---|---|---|---|---|---|

## Kiểm tra mô phỏng mạng trước khi đo

| Batch / điểm | RTT danh định | RTT đo (min ping) | sai số | delay/chặng | iperf3 TCP (Mbit/s) | UDP mất (iperf3) | netem rơi |
|---|---|---|---|---|---|---|---|
| 20261214-074653 / loss1 | 20.0 | 20.169 | 0.85% | 5.0000 | 22.0 | 1.03% | 1.03% |
| 20261214-074653 / tree | 20.0 | 20.227 | 1.14% | 5.0000 | 94.7 | 0.59% | 0.00% |
| 20261214-074653 / gso-on | 1.0 | 1.033 | 3.30% | 0.2260 | 955.4 | 0.57% | 0.00% |
| 20261214-074653 / N8 | 20.0 | 20.418 | 2.09% | 5.0000 | 94.7 | 1.28% | 0.00% |
| 20261214-074653 / mixed | 20.0 | 20.170 | 0.85% | 5.0000 | 94.7 | 0.10% | 0.00% |
| 20261214-074653 / N1 | 20.0 | 20.304 | 1.52% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261214-074653 / N32 | 20.0 | 20.414 | 2.07% | 5.0000 | 94.7 | 0.26% | 0.00% |
| 20261214-074653 / chunk1M | 20.0 | 20.273 | 1.36% | 5.0000 | 94.5 | 0.10% | 0.00% |

