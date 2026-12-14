# E3 — Packet loss on leg 2

*Sinh tự động bởi `benchmark/analysis/analyze.py` lúc 2026-12-14T09:53:09+00:00 từ batch 20261214-090050. Không sửa tay: chạy lại `make analyze`.*

Trung vị kèm khoảng tin cậy 95% bootstrap của trung vị (10 000 lần lấy mẫu lại). Lượt khởi động và lượt đo CPU profile không tính. Lượt lỗi được đếm nhưng không vào thống kê.

**Ghi chú cấu hình**

- Scope: 20 MiB instead of 100 MiB. Loss-limited TCP at 5% and RTT 100 ms reaches about 0.3 MB/s (Mathis), so a 100 MiB run would take about 6 minutes; goodput is a steady-state rate, so the smaller file changes run time, not the comparison.

## Từng ô (điểm × hệ thống)

| Điểm | Hệ thống | thành công/đo | Tổng (ms) | CI95 | CV | Setup T0→T3 (ms) | CI95 | Goodput dữ liệu (Mbit/s) | CI95 | CPU tổng (CPU-s/GiB) | RSS nhận (MiB) | chờ chunk P95 (ms) |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| default | baseline | 10/10 | 2 027 | [2 020; 2 389] | 9.8% | 137.7 | [136.3; 141.6] | 94.6 | [79.0; 94.8] | 23.48 | 29.2 | 4.30 |
| default | quic | 10/10 | 1 988 | [1 980; 2 102] | 7.9% | 99.8 | [95.6; 107.0] | 94.3 | [89.4; 94.4] | 60.71 | 29.2 | 7.44 |
| loss_pct=0.1 | baseline | 10/10 | 2 139 | [2 081; 2 327] | 8.9% | 145.4 | [137.9; 149.7] | 89.7 | [84.7; 92.3] | 24.37 | 29.2 | 5.99 |
| loss_pct=0.1 | quic | 10/10 | 2 017 | [1 981; 2 317] | 13.4% | 101.7 | [95.1; 111.5] | 93.2 | [82.7; 94.2] | 82.88 | 29.2 | 7.64 |
| loss_pct=0.5 | baseline | 10/10 | 3 100 | [2 702; 3 352] | 13.2% | 143.5 | [136.4; 149.0] | 59.1 | [54.4; 68.7] | 23.98 | 29.2 | 10.46 |
| loss_pct=0.5 | quic | 10/10 | 4 066 | [3 265; 4 907] | 36.6% | 98.4 | [94.9; 102.7] | 43.6 | [36.3; 57.0] | 73.54 | 29.2 | 18.20 |
| loss_pct=1 | baseline | 10/10 | 3 492 | [3 235; 4 317] | 15.4% | 141.8 | [137.3; 148.2] | 54.4 | [45.6; 56.5] | 24.52 | 29.2 | 11.95 |
| loss_pct=1 | quic | 10/10 | 5 733 | [4 735; 6 070] | 17.3% | 106.0 | [100.5; 118.1] | 30.5 | [28.7; 37.1] | 108.78 | 29.2 | 23.95 |
| loss_pct=2 | baseline | 10/10 | 5 775 | [4 880; 6 335] | 13.2% | 139.4 | [137.7; 142.4] | 31.1 | [28.8; 36.2] | 32.52 | 29.2 | 22.36 |
| loss_pct=2 | quic | 10/10 | 8 184 | [7 191; 8 428] | 9.2% | 98.3 | [93.9; 104.2] | 21.1 | [20.4; 24.1] | 117.48 | 29.2 | 34.99 |
| loss_pct=5 | baseline | 10/10 | 10 723 | [9 587; 12 013] | 13.4% | 143.0 | [138.5; 157.9] | 16.5 | [15.3; 18.6] | 35.87 | 29.2 | 42.33 |
| loss_pct=5 | quic | 10/10 | 13 375 | [13 005; 13 523] | 3.2% | 106.2 | [102.8; 138.7] | 12.8 | [12.6; 13.1] | 120.42 | 29.2 | 58.96 |
| rtt100-loss0 | baseline | 10/10 | 3 039 | [2 976; 3 212] | 5.2% | 584.6 | [583.0; 588.8] | 84.6 | [78.0; 87.3] | 29.92 | 29.2 | 4.82 |
| rtt100-loss0 | quic | 10/10 | 2 847 | [2 774; 3 097] | 31.9% | 384.5 | [379.9; 395.3] | 84.1 | [74.0; 86.9] | 71.26 | 29.2 | 7.43 |
| rtt100-loss1 | baseline | 10/10 | 14 879 | [13 657; 15 521] | 6.6% | 585.1 | [579.3; 593.9] | 12.3 | [11.6; 13.5] | 40.52 | 29.2 | 66.43 |
| rtt100-loss1 | quic | 10/10 | 28 426 | [27 119; 30 518] | 18.2% | 383.6 | [380.7; 390.1] | 6.1 | [5.6; 6.4] | 180.20 | 29.2 | 115.08 |
| rtt100-loss5 | baseline | 10/10 | 39 608 | [38 722; 43 577] | 8.5% | 596.3 | [583.9; 746.2] | 4.4 | [4.0; 4.5] | 64.01 | 29.2 | 161.75 |
| rtt100-loss5 | quic | 10/10 | 54 679 | [52 770; 57 456] | 5.3% | 387.2 | [378.7; 394.6] | 3.1 | [3.0; 3.2] | 178.57 | 29.2 | 260.10 |

## So sánh A → B

Δ = trung vị B − trung vị A; "lợi ích của B" theo quy ước của đặc tả (dương là B tốt hơn: Δt = (tA − tB)/tA với thời gian, Δg = (gB − gA)/gA với goodput). CI95 của Δ bằng bootstrap độc lập từng nhóm. "Khác biệt" khi CI loại trừ 0 và |Δ| ≥ 5% trung vị A. p Mann–Whitney chỉ để tham khảo.

| So sánh | Chỉ số | A | B | Δ = B − A | Δ% | lợi ích của B | CI95 của Δ | Kết luận | p (MW) |
|---|---|---|---|---|---|---|---|---|---|
| default: baseline → quic | t_total_ms | 2 027 | 1 988 | -39.3 | -1.9% | 1.9% | [-401.4; 81.4] | không phân biệt được | 0.0452 |
| default: baseline → quic | t_setup_ms | 137.7 | 99.8 | -37.9 | -27.5% | 27.5% | [-42.8; -31.5] | khác biệt: B tốt hơn | 0.000183 |
| default: baseline → quic | goodput_data_mbit | 94.6 | 94.3 | -0.3 | -0.3% | -0.3% | [-5.3; 15.3] | không phân biệt được | 0.241 |
| default: baseline → quic | cpu_s_per_gib_total | 23.48 | 60.71 | 37.23 | 158.6% | -158.6% | [30.48; 58.89] | khác biệt: B kém hơn | 0.000183 |
| default: baseline → quic | chunk_wait_p95_ms | 4.3 | 7.4 | 3.1 | 73.1% | -73.1% | [1.6; 4.0] | khác biệt: B kém hơn | 0.00459 |
| loss_pct=0.1: baseline → quic | t_total_ms | 2 139 | 2 017 | -121.7 | -5.7% | 5.7% | [-322.4; 169.3] | không phân biệt được | 0.0539 |
| loss_pct=0.1: baseline → quic | t_setup_ms | 145.4 | 101.7 | -43.7 | -30.1% | 30.1% | [-51.2; -31.9] | khác biệt: B tốt hơn | 0.00283 |
| loss_pct=0.1: baseline → quic | goodput_data_mbit | 89.7 | 93.2 | 3.6 | 4.0% | 4.0% | [-6.4; 9.3] | không phân biệt được | 0.273 |
| loss_pct=0.1: baseline → quic | cpu_s_per_gib_total | 24.37 | 82.88 | 58.51 | 240.1% | -240.1% | [39.63; 78.79] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=0.1: baseline → quic | chunk_wait_p95_ms | 6.0 | 7.6 | 1.6 | 27.5% | -27.5% | [0.1; 3.8] | khác biệt: B kém hơn | 0.0211 |
| loss_pct=0.5: baseline → quic | t_total_ms | 3 100 | 4 066 | 965.5 | 31.1% | -31.1% | [195.2; 1 963] | khác biệt: B kém hơn | 0.0211 |
| loss_pct=0.5: baseline → quic | t_setup_ms | 143.5 | 98.4 | -45.1 | -31.4% | 31.4% | [-50.7; -36.9] | khác biệt: B tốt hơn | 0.00283 |
| loss_pct=0.5: baseline → quic | goodput_data_mbit | 59.1 | 43.6 | -15.5 | -26.2% | -26.2% | [-28.1; -2.5] | khác biệt: B kém hơn | 0.0173 |
| loss_pct=0.5: baseline → quic | cpu_s_per_gib_total | 23.98 | 73.54 | 49.56 | 206.7% | -206.7% | [40.27; 65.50] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=0.5: baseline → quic | chunk_wait_p95_ms | 10.5 | 18.2 | 7.7 | 74.0% | -74.0% | [2.1; 11.5] | khác biệt: B kém hơn | 0.0022 |
| loss_pct=1: baseline → quic | t_total_ms | 3 492 | 5 733 | 2 241 | 64.2% | -64.2% | [994.5; 2 718] | khác biệt: B kém hơn | 0.00131 |
| loss_pct=1: baseline → quic | t_setup_ms | 141.8 | 106.0 | -35.8 | -25.2% | 25.2% | [-44.2; -21.9] | khác biệt: B tốt hơn | 0.00283 |
| loss_pct=1: baseline → quic | goodput_data_mbit | 54.4 | 30.5 | -23.9 | -44.0% | -44.0% | [-26.7; -12.7] | khác biệt: B kém hơn | 0.00101 |
| loss_pct=1: baseline → quic | cpu_s_per_gib_total | 24.52 | 108.78 | 84.26 | 343.7% | -343.7% | [64.61; 99.46] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=1: baseline → quic | chunk_wait_p95_ms | 11.9 | 24.0 | 12.0 | 100.5% | -100.5% | [7.7; 16.4] | khác biệt: B kém hơn | 0.00044 |
| loss_pct=2: baseline → quic | t_total_ms | 5 775 | 8 184 | 2 408 | 41.7% | -41.7% | [1 319; 3 256] | khác biệt: B kém hơn | 0.00033 |
| loss_pct=2: baseline → quic | t_setup_ms | 139.4 | 98.3 | -41.1 | -29.5% | 29.5% | [-46.9; -35.1] | khác biệt: B tốt hơn | 0.0022 |
| loss_pct=2: baseline → quic | goodput_data_mbit | 31.1 | 21.1 | -10.0 | -32.3% | -32.3% | [-15.2; -6.4] | khác biệt: B kém hơn | 0.000246 |
| loss_pct=2: baseline → quic | cpu_s_per_gib_total | 32.52 | 117.48 | 84.97 | 261.3% | -261.3% | [67.31; 95.13] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=2: baseline → quic | chunk_wait_p95_ms | 22.4 | 35.0 | 12.6 | 56.5% | -56.5% | [3.7; 18.6] | khác biệt: B kém hơn | 0.00171 |
| loss_pct=5: baseline → quic | t_total_ms | 10 723 | 13 375 | 2 651 | 24.7% | -24.7% | [1 323; 3 827] | khác biệt: B kém hơn | 0.00101 |
| loss_pct=5: baseline → quic | t_setup_ms | 143.0 | 106.2 | -36.9 | -25.8% | 25.8% | [-52.3; -8.9] | khác biệt: B tốt hơn | 0.014 |
| loss_pct=5: baseline → quic | goodput_data_mbit | 16.5 | 12.8 | -3.7 | -22.5% | -22.5% | [-5.8; -2.5] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=5: baseline → quic | cpu_s_per_gib_total | 35.87 | 120.42 | 84.55 | 235.7% | -235.7% | [66.11; 102.91] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=5: baseline → quic | chunk_wait_p95_ms | 42.3 | 59.0 | 16.6 | 39.3% | -39.3% | [7.9; 23.2] | khác biệt: B kém hơn | 0.00101 |
| rtt100-loss0: baseline → quic | t_total_ms | 3 039 | 2 847 | -191.5 | -6.3% | 6.3% | [-365.4; 92.5] | không phân biệt được | 0.0539 |
| rtt100-loss0: baseline → quic | t_setup_ms | 584.6 | 384.5 | -200.1 | -34.2% | 34.2% | [-206.0; -190.0] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss0: baseline → quic | goodput_data_mbit | 84.6 | 84.1 | -0.6 | -0.7% | -0.7% | [-12.0; 5.2] | không phân biệt được | 0.571 |
| rtt100-loss0: baseline → quic | cpu_s_per_gib_total | 29.92 | 71.26 | 41.34 | 138.2% | -138.2% | [21.14; 56.17] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss0: baseline → quic | chunk_wait_p95_ms | 4.8 | 7.4 | 2.6 | 54.1% | -54.1% | [1.6; 3.3] | khác biệt: B kém hơn | 0.00283 |
| rtt100-loss1: baseline → quic | t_total_ms | 14 879 | 28 426 | 13 547 | 91.0% | -91.0% | [12 240; 16 201] | khác biệt: B kém hơn | 0.000769 |
| rtt100-loss1: baseline → quic | t_setup_ms | 585.1 | 383.6 | -201.5 | -34.4% | 34.4% | [-211.4; -190.8] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss1: baseline → quic | goodput_data_mbit | 12.3 | 6.1 | -6.2 | -50.5% | -50.5% | [-7.5; -5.4] | khác biệt: B kém hơn | 0.000583 |
| rtt100-loss1: baseline → quic | cpu_s_per_gib_total | 40.52 | 180.20 | 139.68 | 344.7% | -344.7% | [121.83; 164.74] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss1: baseline → quic | chunk_wait_p95_ms | 66.4 | 115.1 | 48.7 | 73.2% | -73.2% | [24.0; 67.6] | khác biệt: B kém hơn | 0.000246 |
| rtt100-loss5: baseline → quic | t_total_ms | 39 608 | 54 679 | 15 070 | 38.0% | -38.0% | [10 844; 18 206] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss5: baseline → quic | t_setup_ms | 596.3 | 387.2 | -209.1 | -35.1% | 35.1% | [-361.8; -194.4] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss5: baseline → quic | goodput_data_mbit | 4.4 | 3.1 | -1.2 | -28.5% | -28.5% | [-1.5; -0.9] | khác biệt: B kém hơn | 0.000182 |
| rtt100-loss5: baseline → quic | cpu_s_per_gib_total | 64.01 | 178.57 | 114.55 | 179.0% | -179.0% | [101.82; 135.59] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss5: baseline → quic | chunk_wait_p95_ms | 161.7 | 260.1 | 98.4 | 60.8% | -60.8% | [46.0; 113.2] | khác biệt: B kém hơn | 0.00033 |

## Kiểm tra mô phỏng mạng trước khi đo

| Batch / điểm | RTT danh định | RTT đo (min ping) | sai số | delay/chặng | iperf3 TCP (Mbit/s) | UDP mất (iperf3) | netem rơi |
|---|---|---|---|---|---|---|---|
| 20261214-090050 / rtt100-loss1 | 100.0 | 100.268 | 0.27% | 25.0000 | 5.6 | 1.35% | 0.91% |
| 20261214-090050 / workload=20MiB, rtt_ms=20, loss_pct=1, rate_mbit=100 | 20.0 | 20.187 | 0.93% | 5.0000 | 16.4 | 1.26% | 1.05% |
| 20261214-090050 / rtt100-loss5 | 100.0 | 100.269 | 0.27% | 25.0000 | 1.7 | 5.18% | 5.05% |
| 20261214-090050 / rtt100-loss0 | 100.0 | 100.258 | 0.26% | 25.0000 | 88.0 | 0.24% | 0.00% |
| 20261214-090050 / workload=20MiB, rtt_ms=20, loss_pct=0.5, rate_mbit=100 | 20.0 | 20.307 | 1.54% | 5.0000 | 68.8 | 0.45% | 0.45% |
| 20261214-090050 / workload=20MiB, rtt_ms=20, loss_pct=5, rate_mbit=100 | 20.0 | 20.284 | 1.42% | 5.0000 | 5.9 | 5.04% | 5.05% |
| 20261214-090050 / workload=20MiB, rtt_ms=20, loss_pct=0.1, rate_mbit=100 | 20.0 | 20.290 | 1.45% | 5.0000 | 94.7 | 0.09% | 0.09% |
| 20261214-090050 / workload=20MiB, rtt_ms=20, loss_pct=0, rate_mbit=100 | 20.0 | 20.308 | 1.54% | 5.0000 | 94.4 | 0.22% | 0.00% |
| 20261214-090050 / workload=20MiB, rtt_ms=20, loss_pct=2, rate_mbit=100 | 20.0 | 20.302 | 1.51% | 5.0000 | 19.9 | 2.03% | 1.97% |

