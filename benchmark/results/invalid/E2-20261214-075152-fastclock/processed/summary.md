# E2 — RTT: setup time and goodput

*Sinh tự động bởi `benchmark/analysis/analyze.py` lúc 2026-12-14T08:22:56+00:00 từ batch 20261214-075152. Không sửa tay: chạy lại `make analyze`.*

Trung vị kèm khoảng tin cậy 95% bootstrap của trung vị (10 000 lần lấy mẫu lại). Lượt khởi động và lượt đo CPU profile không tính. Lượt lỗi được đếm nhưng không vào thống kê.

## Từng ô (điểm × hệ thống)

| Điểm | Hệ thống | thành công/đo | Tổng (ms) | CI95 | CV | Setup T0→T3 (ms) | CI95 | Goodput dữ liệu (Mbit/s) | CI95 | CPU tổng (CPU-s/GiB) | RSS nhận (MiB) | chờ chunk P95 (ms) |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| rtt_ms=1 | baseline | 1/1 | 8 685 | — | — | 42.9 | — | 97.6 | — | 16.00 | 28.3 | 8.03 |
| rtt_ms=1 | quic | 1/1 | 15 515 | — | — | 31.1 | — | 54.4 | — | 78.33 | 28.3 | 11.80 |
| default | baseline | 0/0 | — | — | — | — | — | — | — | — | — | — |
| default | quic | 3/3 | 11 768 | [11 210; 12 303] | 4.6% | 111.4 | [107.7; 118.2] | 72.8 | [69.5; 76.5] | 71.73 | 28.3 | 8.17 |
| rtt_ms=50 | baseline | 2/2 | 10 087 | [9 854; 10 320] | 3.3% | 332.7 | [325.6; 339.7] | 88.6 | [86.5; 90.7] | 21.19 | 28.3 | 8.11 |
| rtt_ms=50 | quic | 2/2 | 11 117 | [10 392; 11 843] | 9.2% | 227.5 | [222.6; 232.3] | 79.3 | [73.9; 84.7] | 71.84 | 28.7 | 8.34 |
| rtt_ms=100 | baseline | 1/1 | 10 573 | — | — | 491.2 | — | 87.6 | — | 22.20 | 28.3 | 8.19 |
| rtt_ms=100 | quic | 1/1 | 11 589 | — | — | 392.6 | — | 78.1 | — | 74.54 | 32.1 | 8.95 |
| rtt_ms=200 | baseline | 2/2 | 10 973 | [10 782; 11 164] | 2.5% | 708.5 | [459.3; 957.7] | 90.2 | [89.5; 90.8] | 20.04 | 28.3 | 8.14 |
| rtt_ms=200 | quic | 1/1 | 10 590 | — | — | 753.4 | — | 93.6 | — | 89.91 | 43.9 | 8.20 |
| rtt_ms=300 | baseline | 2/2 | 13 374 | [13 114; 13 634] | 2.8% | 1 153 | [899.1; 1 407] | 77.9 | [74.2; 81.6] | 23.81 | 28.3 | 8.13 |
| rtt_ms=300 | quic | 2/2 | 13 303 | [13 021; 13 585] | 3.0% | 1 111 | [1 110; 1 112] | 76.9 | [74.8; 79.0] | 102.65 | 38.1 | 9.39 |

## So sánh A → B

Δ = trung vị B − trung vị A; "lợi ích của B" theo quy ước của đặc tả (dương là B tốt hơn: Δt = (tA − tB)/tA với thời gian, Δg = (gB − gA)/gA với goodput). CI95 của Δ bằng bootstrap độc lập từng nhóm. "Khác biệt" khi CI loại trừ 0 và |Δ| ≥ 5% trung vị A. p Mann–Whitney chỉ để tham khảo.

| So sánh | Chỉ số | A | B | Δ = B − A | Δ% | lợi ích của B | CI95 của Δ | Kết luận | p (MW) |
|---|---|---|---|---|---|---|---|---|---|
| rtt_ms=50: baseline → quic | t_total_ms | 10 087 | 11 117 | 1 030 | 10.2% | -10.2% | [71.8; 1 989] | khác biệt: B kém hơn | 0.245 |
| rtt_ms=50: baseline → quic | t_setup_ms | 332.7 | 227.5 | -105.2 | -31.6% | 31.6% | [-117.1; -93.3] | khác biệt: B tốt hơn | 0.245 |
| rtt_ms=50: baseline → quic | goodput_data_mbit | 88.6 | 79.3 | -9.3 | -10.5% | -10.5% | [-16.8; -1.8] | khác biệt: B kém hơn | 0.245 |
| rtt_ms=50: baseline → quic | cpu_s_per_gib_total | 21.19 | 71.84 | 50.65 | 239.1% | -239.1% | [48.84; 52.47] | khác biệt: B kém hơn | 0.245 |
| rtt_ms=50: baseline → quic | chunk_wait_p95_ms | 8.1 | 8.3 | 0.2 | 2.9% | -2.9% | [0.2; 0.3] | không phân biệt được | 0.245 |
| rtt_ms=300: baseline → quic | t_total_ms | 13 374 | 13 303 | -71.2 | -0.5% | 0.5% | [-612.9; 470.6] | không phân biệt được | 0.699 |
| rtt_ms=300: baseline → quic | t_setup_ms | 1 153 | 1 111 | -42.0 | -3.6% | 3.6% | [-297.4; 213.3] | không phân biệt được | 1 |
| rtt_ms=300: baseline → quic | goodput_data_mbit | 77.9 | 76.9 | -1.0 | -1.3% | -1.3% | [-6.9; 4.8] | không phân biệt được | 1 |
| rtt_ms=300: baseline → quic | cpu_s_per_gib_total | 23.81 | 102.65 | 78.84 | 331.1% | -331.1% | [58.86; 98.83] | khác biệt: B kém hơn | 0.245 |
| rtt_ms=300: baseline → quic | chunk_wait_p95_ms | 8.1 | 9.4 | 1.3 | 15.5% | -15.5% | [0.1; 2.5] | khác biệt: B kém hơn | 0.245 |

## Kiểm tra mô phỏng mạng trước khi đo

| Batch / điểm | RTT danh định | RTT đo (min ping) | sai số | delay/chặng | iperf3 TCP (Mbit/s) | UDP mất (iperf3) | netem rơi |
|---|---|---|---|---|---|---|---|
| 20261214-075152 / workload=100MiB, rtt_ms=100, loss_pct=0, rate_mbit=100 | 100.0 | 100.277 | 0.28% | 25.0000 | 87.7 | 0.45% | 0.00% |
| 20261214-075152 / workload=100MiB, rtt_ms=1, loss_pct=0, rate_mbit=100 | 1.0 | 1.003 | 0.30% | 0.2165 | 95.4 | 0.00% | 0.00% |
| 20261214-075152 / workload=100MiB, rtt_ms=50, loss_pct=0, rate_mbit=100 | 50.0 | 50.341 | 0.68% | 12.5000 | 92.6 | 0.13% | 0.00% |
| 20261214-075152 / workload=100MiB, rtt_ms=300, loss_pct=0, rate_mbit=100 | 300.0 | 300.327 | 0.11% | 74.9297 | 65.3 | 0.80% | 0.00% |
| 20261214-075152 / workload=100MiB, rtt_ms=200, loss_pct=0, rate_mbit=100 | 200.0 | 200.435 | 0.22% (bỏ 1 mẫu ping min = 0; harness ghi 100.208) | 50.0000 | 77.6 | 1.34% | 0.00% |
| 20261214-075152 / workload=100MiB, rtt_ms=20, loss_pct=0, rate_mbit=100 | 20.0 | 20.244 | 1.22% | 5.0000 | 94.8 | 0.41% | 0.00% |

