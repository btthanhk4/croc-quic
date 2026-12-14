# E6 — Chunk size (croc-quic only)

*Sinh tự động bởi `benchmark/analysis/analyze.py` lúc 2026-12-14T10:38:13+00:00 từ batch 20261214-101300. Không sửa tay: chạy lại `make analyze`.*

Trung vị kèm khoảng tin cậy 95% bootstrap của trung vị (10 000 lần lấy mẫu lại). Lượt khởi động và lượt đo CPU profile không tính. Lượt lỗi được đếm nhưng không vào thống kê.

**Ghi chú cấu hình**

- 32 KiB is croc v11's chunk size, kept as the reference point.

## Từng ô (điểm × hệ thống)

| Điểm | Hệ thống | thành công/đo | Tổng (ms) | CI95 | CV | Setup T0→T3 (ms) | CI95 | Goodput dữ liệu (Mbit/s) | CI95 | CPU tổng (CPU-s/GiB) | RSS nhận (MiB) | chờ chunk P95 (ms) |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| chunk32KiB | quic | 10/10 | 12 649 | [11 583; 12 937] | 6.0% | 107.0 | [99.3; 118.2] | 67.6 | [66.2; 73.6] | 69.75 | 28.9 | 8.80 |
| chunk64KiB | quic | 10/10 | 10 118 | [9 873; 10 675] | 19.1% | 105.5 | [99.9; 112.2] | 85.0 | [80.4; 87.1] | 64.27 | 29.0 | 13.57 |
| chunk256KiB | quic | 10/10 | 9 247 | [9 082; 10 014] | 7.3% | 103.6 | [97.8; 111.6] | 93.2 | [86.4; 94.8] | 65.29 | 28.9 | 72.84 |
| chunk1024KiB | quic | 10/10 | 9 144 | [9 068; 9 403] | 2.5% | 107.6 | [95.9; 115.3] | 94.3 | [91.7; 95.0] | 70.59 | 29.0 | 328.21 |
| chunk4096KiB | quic | 10/10 | 9 564 | [9 156; 9 878] | 8.7% | 107.8 | [102.0; 114.5] | 90.4 | [87.3; 94.2] | 68.48 | 45.5 | 1 402 |
| chunk8192KiB | quic | 10/10 | 9 393 | [9 335; 9 751] | 4.3% | 109.8 | [100.2; 117.4] | 92.1 | [88.7; 92.5] | 82.87 | 62.5 | 2 808 |

## So sánh A → B

Δ = trung vị B − trung vị A; "lợi ích của B" theo quy ước của đặc tả (dương là B tốt hơn: Δt = (tA − tB)/tA với thời gian, Δg = (gB − gA)/gA với goodput). CI95 của Δ bằng bootstrap độc lập từng nhóm. "Khác biệt" khi CI loại trừ 0 và |Δ| ≥ 5% trung vị A. p Mann–Whitney chỉ để tham khảo.

| So sánh | Chỉ số | A | B | Δ = B − A | Δ% | lợi ích của B | CI95 của Δ | Kết luận | p (MW) |
|---|---|---|---|---|---|---|---|---|---|
| quic: chunk32KiB → chunk64KiB | t_total_ms | 12 649 | 10 118 | -2 531 | -20.0% | 20.0% | [-2 866; -1 272] | khác biệt: B tốt hơn | 0.00283 |
| quic: chunk32KiB → chunk64KiB | t_setup_ms | 107.0 | 105.5 | -1.5 | -1.4% | 1.4% | [-14.9; 10.1] | không phân biệt được | 0.85 |
| quic: chunk32KiB → chunk64KiB | goodput_data_mbit | 67.6 | 85.0 | 17.4 | 25.8% | 25.8% | [8.9; 19.8] | khác biệt: B tốt hơn | 0.00283 |
| quic: chunk32KiB → chunk64KiB | cpu_s_per_gib_total | 69.75 | 64.27 | -5.48 | -7.9% | 7.9% | [-22.11; 14.09] | không phân biệt được | 0.521 |
| quic: chunk32KiB → chunk64KiB | chunk_wait_p95_ms | 8.8 | 13.6 | 4.8 | 54.3% | -54.3% | [0.8; 7.3] | khác biệt: B kém hơn | 0.000183 |
| quic: chunk32KiB → chunk256KiB | t_total_ms | 12 649 | 9 247 | -3 402 | -26.9% | 26.9% | [-3 693; -2 180] | khác biệt: B tốt hơn | 0.000183 |
| quic: chunk32KiB → chunk256KiB | t_setup_ms | 107.0 | 103.6 | -3.3 | -3.1% | 3.1% | [-16.3; 8.4] | không phân biệt được | 0.521 |
| quic: chunk32KiB → chunk256KiB | goodput_data_mbit | 67.6 | 93.2 | 25.7 | 38.0% | 38.0% | [17.3; 27.6] | khác biệt: B tốt hơn | 0.000183 |
| quic: chunk32KiB → chunk256KiB | cpu_s_per_gib_total | 69.75 | 65.29 | -4.47 | -6.4% | 6.4% | [-27.46; 24.34] | không phân biệt được | 1 |
| quic: chunk32KiB → chunk256KiB | chunk_wait_p95_ms | 8.8 | 72.8 | 64.0 | 728.0% | -728.0% | [56.5; 68.6] | khác biệt: B kém hơn | 0.000183 |
| quic: chunk32KiB → chunk1024KiB | t_total_ms | 12 649 | 9 144 | -3 504 | -27.7% | 27.7% | [-3 754; -2 402] | khác biệt: B tốt hơn | 0.000183 |
| quic: chunk32KiB → chunk1024KiB | t_setup_ms | 107.0 | 107.6 | 0.6 | 0.6% | -0.6% | [-14.2; 11.7] | không phân biệt được | 0.85 |
| quic: chunk32KiB → chunk1024KiB | goodput_data_mbit | 67.6 | 94.3 | 26.8 | 39.6% | 39.6% | [19.8; 28.2] | khác biệt: B tốt hơn | 0.000183 |
| quic: chunk32KiB → chunk1024KiB | cpu_s_per_gib_total | 69.75 | 70.59 | 0.83 | 1.2% | -1.2% | [-17.40; 14.34] | không phân biệt được | 0.91 |
| quic: chunk32KiB → chunk1024KiB | chunk_wait_p95_ms | 8.8 | 328.2 | 319.4 | 3 631% | -3 631% | [312.4; 325.9] | khác biệt: B kém hơn | 0.000183 |
| quic: chunk32KiB → chunk4096KiB | t_total_ms | 12 649 | 9 564 | -3 084 | -24.4% | 24.4% | [-3 552; -1 973] | khác biệt: B tốt hơn | 0.000583 |
| quic: chunk32KiB → chunk4096KiB | t_setup_ms | 107.0 | 107.8 | 0.8 | 0.8% | -0.8% | [-12.5; 12.1] | không phân biệt được | 0.85 |
| quic: chunk32KiB → chunk4096KiB | goodput_data_mbit | 67.6 | 90.4 | 22.8 | 33.7% | 33.7% | [15.6; 26.7] | khác biệt: B tốt hơn | 0.000583 |
| quic: chunk32KiB → chunk4096KiB | cpu_s_per_gib_total | 69.75 | 68.48 | -1.28 | -1.8% | 1.8% | [-17.98; 17.74] | không phân biệt được | 0.91 |
| quic: chunk32KiB → chunk4096KiB | chunk_wait_p95_ms | 8.8 | 1 402 | 1 393 | 15 838% | -15 838% | [1 371; 1 517] | khác biệt: B kém hơn | 0.000183 |
| quic: chunk32KiB → chunk8192KiB | t_total_ms | 12 649 | 9 393 | -3 256 | -25.7% | 25.7% | [-3 509; -2 103] | khác biệt: B tốt hơn | 0.000183 |
| quic: chunk32KiB → chunk8192KiB | t_setup_ms | 107.0 | 109.8 | 2.8 | 2.7% | -2.7% | [-12.4; 15.7] | không phân biệt được | 0.91 |
| quic: chunk32KiB → chunk8192KiB | goodput_data_mbit | 67.6 | 92.1 | 24.5 | 36.3% | 36.3% | [17.4; 25.8] | khác biệt: B tốt hơn | 0.000183 |
| quic: chunk32KiB → chunk8192KiB | cpu_s_per_gib_total | 69.75 | 82.87 | 13.12 | 18.8% | -18.8% | [-11.55; 23.87] | không phân biệt được | 0.473 |
| quic: chunk32KiB → chunk8192KiB | chunk_wait_p95_ms | 8.8 | 2 808 | 2 799 | 31 819% | -31 819% | [2 628; 2 966] | khác biệt: B kém hơn | 0.000183 |

## Kiểm tra mô phỏng mạng trước khi đo

| Batch / điểm | RTT danh định | RTT đo (min ping) | sai số | delay/chặng | iperf3 TCP (Mbit/s) | UDP mất (iperf3) | netem rơi |
|---|---|---|---|---|---|---|---|
| 20261214-101300 / chunk32KiB | 20.0 | 20.211 | 1.05% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261214-101300 / chunk1024KiB | 20.0 | 20.275 | 1.37% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261214-101300 / chunk256KiB | 20.0 | 20.238 | 1.19% | 5.0000 | 94.7 | 0.09% | 0.00% |
| 20261214-101300 / chunk8192KiB | 20.0 | 20.252 | 1.26% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261214-101300 / chunk64KiB | 20.0 | 20.181 | 0.91% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261214-101300 / chunk4096KiB | 20.0 | 20.315 | 1.58% | 5.0000 | 94.7 | 0.00% | 0.00% |

