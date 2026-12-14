# E2 — RTT: setup time and goodput

*Sinh tự động bởi `benchmark/analysis/analyze.py` lúc 2026-12-14T09:52:56+00:00 từ batch 20261214-082847. Không sửa tay: chạy lại `make analyze`.*

Trung vị kèm khoảng tin cậy 95% bootstrap của trung vị (10 000 lần lấy mẫu lại). Lượt khởi động và lượt đo CPU profile không tính. Lượt lỗi được đếm nhưng không vào thống kê.

## Từng ô (điểm × hệ thống)

| Điểm | Hệ thống | thành công/đo | Tổng (ms) | CI95 | CV | Setup T0→T3 (ms) | CI95 | Goodput dữ liệu (Mbit/s) | CI95 | CPU tổng (CPU-s/GiB) | RSS nhận (MiB) | chờ chunk P95 (ms) |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| rtt_ms=1 | baseline | 10/10 | 10 023 | [9 215; 10 276] | 8.9% | 27.6 | [25.7; 37.1] | 84.5 | [82.5; 91.6] | 11.72 | 30.4 | 8.09 |
| rtt_ms=1 | quic | 10/10 | 12 588 | [11 779; 13 184] | 5.4% | 29.4 | [24.2; 34.4] | 67.1 | [64.9; 71.6] | 69.12 | 30.4 | 8.25 |
| default | baseline | 10/10 | 10 074 | [9 839; 10 367] | 5.2% | 143.3 | [136.2; 146.3] | 85.7 | [83.1; 87.8] | 19.01 | 30.4 | 8.07 |
| default | quic | 10/10 | 12 134 | [11 264; 12 526] | 6.5% | 97.0 | [95.2; 103.8] | 70.4 | [68.1; 76.0] | 56.12 | 30.4 | 8.21 |
| rtt_ms=50 | baseline | 10/10 | 10 261 | [9 852; 10 574] | 4.9% | 308.0 | [305.2; 311.3] | 86.6 | [85.0; 90.2] | 19.71 | 30.4 | 8.07 |
| rtt_ms=50 | quic | 10/10 | 11 320 | [10 962; 12 071] | 10.1% | 202.7 | [200.3; 211.9] | 77.4 | [72.2; 79.8] | 61.73 | 31.1 | 8.19 |
| rtt_ms=100 | baseline | 10/10 | 10 532 | [10 308; 11 130] | 5.2% | 583.4 | [581.5; 588.6] | 88.7 | [83.7; 90.6] | 15.53 | 30.4 | 8.06 |
| rtt_ms=100 | quic | 10/10 | 12 553 | [11 586; 13 525] | 8.7% | 386.5 | [380.7; 388.0] | 71.6 | [66.1; 78.0] | 64.80 | 30.9 | 8.22 |
| rtt_ms=200 | baseline | 10/10 | 11 610 | [11 313; 13 059] | 8.0% | 936.2 | [927.5; 940.7] | 86.2 | [76.3; 89.0] | 16.28 | 30.4 | 8.07 |
| rtt_ms=200 | quic | 10/10 | 11 764 | [11 470; 14 465] | 20.3% | 734.6 | [730.5; 742.2] | 82.5 | [65.1; 84.8] | 66.56 | 38.5 | 8.18 |
| rtt_ms=300 | baseline | 10/10 | 13 356 | [12 854; 13 953] | 5.6% | 1 384 | [1 382; 1 390] | 79.3 | [75.0; 83.4] | 19.31 | 30.4 | 8.07 |
| rtt_ms=300 | quic | 10/10 | 13 226 | [11 849; 13 501] | 7.6% | 1 085 | [1 081; 1 091] | 77.0 | [75.0; 88.1] | 67.26 | 41.5 | 8.12 |

## So sánh A → B

Δ = trung vị B − trung vị A; "lợi ích của B" theo quy ước của đặc tả (dương là B tốt hơn: Δt = (tA − tB)/tA với thời gian, Δg = (gB − gA)/gA với goodput). CI95 của Δ bằng bootstrap độc lập từng nhóm. "Khác biệt" khi CI loại trừ 0 và |Δ| ≥ 5% trung vị A. p Mann–Whitney chỉ để tham khảo.

| So sánh | Chỉ số | A | B | Δ = B − A | Δ% | lợi ích của B | CI95 của Δ | Kết luận | p (MW) |
|---|---|---|---|---|---|---|---|---|---|
| rtt_ms=1: baseline → quic | t_total_ms | 10 023 | 12 588 | 2 566 | 25.6% | -25.6% | [1 741; 3 527] | khác biệt: B kém hơn | 0.00044 |
| rtt_ms=1: baseline → quic | t_setup_ms | 27.6 | 29.4 | 1.8 | 6.7% | -6.7% | [-9.0; 8.0] | không phân biệt được | 0.97 |
| rtt_ms=1: baseline → quic | goodput_data_mbit | 84.5 | 67.1 | -17.4 | -20.6% | -20.6% | [-25.0; -12.6] | khác biệt: B kém hơn | 0.00044 |
| rtt_ms=1: baseline → quic | cpu_s_per_gib_total | 11.72 | 69.12 | 57.40 | 489.8% | -489.8% | [50.69; 72.31] | khác biệt: B kém hơn | 0.000183 |
| rtt_ms=1: baseline → quic | chunk_wait_p95_ms | 8.1 | 8.3 | 0.2 | 2.0% | -2.0% | [0.1; 0.7] | không phân biệt được | 0.00044 |
| default: baseline → quic | t_total_ms | 10 074 | 12 134 | 2 060 | 20.4% | -20.4% | [1 182; 2 481] | khác biệt: B kém hơn | 0.000183 |
| default: baseline → quic | t_setup_ms | 143.3 | 97.0 | -46.3 | -32.3% | 32.3% | [-50.3; -36.0] | khác biệt: B tốt hơn | 0.000183 |
| default: baseline → quic | goodput_data_mbit | 85.7 | 70.4 | -15.3 | -17.8% | -17.8% | [-17.8; -9.6] | khác biệt: B kém hơn | 0.000183 |
| default: baseline → quic | cpu_s_per_gib_total | 19.01 | 56.12 | 37.11 | 195.2% | -195.2% | [29.56; 45.79] | khác biệt: B kém hơn | 0.000183 |
| default: baseline → quic | chunk_wait_p95_ms | 8.1 | 8.2 | 0.1 | 1.7% | -1.7% | [0.1; 0.3] | không phân biệt được | 0.00283 |
| rtt_ms=50: baseline → quic | t_total_ms | 10 261 | 11 320 | 1 059 | 10.3% | -10.3% | [538.7; 1 911] | khác biệt: B kém hơn | 0.000583 |
| rtt_ms=50: baseline → quic | t_setup_ms | 308.0 | 202.7 | -105.2 | -34.2% | 34.2% | [-110.1; -95.4] | khác biệt: B tốt hơn | 0.000183 |
| rtt_ms=50: baseline → quic | goodput_data_mbit | 86.6 | 77.4 | -9.2 | -10.7% | -10.7% | [-15.4; -6.3] | khác biệt: B kém hơn | 0.000583 |
| rtt_ms=50: baseline → quic | cpu_s_per_gib_total | 19.71 | 61.73 | 42.01 | 213.2% | -213.2% | [33.92; 63.90] | khác biệt: B kém hơn | 0.000183 |
| rtt_ms=50: baseline → quic | chunk_wait_p95_ms | 8.1 | 8.2 | 0.1 | 1.5% | -1.5% | [0.0; 0.2] | không phân biệt được | 0.0211 |
| rtt_ms=100: baseline → quic | t_total_ms | 10 532 | 12 553 | 2 022 | 19.2% | -19.2% | [856.0; 2 982] | khác biệt: B kém hơn | 0.00171 |
| rtt_ms=100: baseline → quic | t_setup_ms | 583.4 | 386.5 | -196.8 | -33.7% | 33.7% | [-205.2; -194.3] | khác biệt: B tốt hơn | 0.000183 |
| rtt_ms=100: baseline → quic | goodput_data_mbit | 88.7 | 71.6 | -17.1 | -19.3% | -19.3% | [-22.9; -8.4] | khác biệt: B kém hơn | 0.000769 |
| rtt_ms=100: baseline → quic | cpu_s_per_gib_total | 15.53 | 64.80 | 49.27 | 317.3% | -317.3% | [42.86; 70.62] | khác biệt: B kém hơn | 0.000183 |
| rtt_ms=100: baseline → quic | chunk_wait_p95_ms | 8.1 | 8.2 | 0.2 | 2.0% | -2.0% | [0.0; 1.8] | không phân biệt được | 0.000246 |
| rtt_ms=200: baseline → quic | t_total_ms | 11 610 | 11 764 | 154.5 | 1.3% | -1.3% | [-1 300; 2 948] | không phân biệt được | 0.473 |
| rtt_ms=200: baseline → quic | t_setup_ms | 936.2 | 734.6 | -201.6 | -21.5% | 21.5% | [-208.6; -189.7] | khác biệt: B tốt hơn | 0.000183 |
| rtt_ms=200: baseline → quic | goodput_data_mbit | 86.2 | 82.5 | -3.7 | -4.3% | -4.3% | [-21.8; 7.2] | không phân biệt được | 0.162 |
| rtt_ms=200: baseline → quic | cpu_s_per_gib_total | 16.28 | 66.56 | 50.28 | 308.8% | -308.8% | [38.64; 74.16] | khác biệt: B kém hơn | 0.000183 |
| rtt_ms=200: baseline → quic | chunk_wait_p95_ms | 8.1 | 8.2 | 0.1 | 1.4% | -1.4% | [-0.7; 0.8] | không phân biệt được | 0.064 |
| rtt_ms=300: baseline → quic | t_total_ms | 13 356 | 13 226 | -129.7 | -1.0% | 1.0% | [-1 767; 377.1] | không phân biệt được | 0.307 |
| rtt_ms=300: baseline → quic | t_setup_ms | 1 384 | 1 085 | -298.4 | -21.6% | 21.6% | [-305.6; -293.9] | khác biệt: B tốt hơn | 0.000183 |
| rtt_ms=300: baseline → quic | goodput_data_mbit | 79.3 | 77.0 | -2.3 | -2.9% | -2.9% | [-5.8; 10.6] | không phân biệt được | 0.791 |
| rtt_ms=300: baseline → quic | cpu_s_per_gib_total | 19.31 | 67.26 | 47.96 | 248.4% | -248.4% | [31.36; 60.42] | khác biệt: B kém hơn | 0.000183 |
| rtt_ms=300: baseline → quic | chunk_wait_p95_ms | 8.1 | 8.1 | 0.0 | 0.6% | -0.6% | [-0.1; 0.1] | không phân biệt được | 0.473 |

## Kiểm tra mô phỏng mạng trước khi đo

| Batch / điểm | RTT danh định | RTT đo (min ping) | sai số | delay/chặng | iperf3 TCP (Mbit/s) | UDP mất (iperf3) | netem rơi |
|---|---|---|---|---|---|---|---|
| 20261214-082847 / workload=100MiB, rtt_ms=100, loss_pct=0, rate_mbit=100 | 100.0 | 100.312 | 0.31% | 25.0000 | 87.7 | 0.27% | 0.00% |
| 20261214-082847 / workload=100MiB, rtt_ms=1, loss_pct=0, rate_mbit=100 | 1.0 | 0.988 | -1.20% | 0.2125 | 95.4 | 0.25% | 0.00% |
| 20261214-082847 / workload=100MiB, rtt_ms=50, loss_pct=0, rate_mbit=100 | 50.0 | 50.300 | 0.60% | 12.5000 | 92.6 | 0.00% | 0.00% |
| 20261214-082847 / workload=100MiB, rtt_ms=300, loss_pct=0, rate_mbit=100 | 300.0 | 300.296 | 0.10% | 75.0000 | 66.7 | 0.16% | 0.00% |
| 20261214-082847 / workload=100MiB, rtt_ms=200, loss_pct=0, rate_mbit=100 | 200.0 | 200.312 | 0.16% | 50.0000 | 77.2 | 0.22% | 0.00% |
| 20261214-082847 / workload=100MiB, rtt_ms=20, loss_pct=0, rate_mbit=100 | 20.0 | 20.254 | 1.27% | 5.0000 | 94.7 | 0.04% | 0.00% |

