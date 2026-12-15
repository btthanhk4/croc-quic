# E3 — Packet loss on leg 2

*Sinh tự động bởi `benchmark/analysis/analyze.py` lúc 2026-12-15T03:09:32+00:00 từ batch 20261214-162545. Không sửa tay: chạy lại `make analyze`.*

Trung vị kèm khoảng tin cậy 95% bootstrap của trung vị (10 000 lần lấy mẫu lại). Lượt khởi động và lượt đo CPU profile không tính. Lượt lỗi được đếm nhưng không vào thống kê. Lượt bị máy chủ làm xáo trộn (đồng hồ, cấu hình ghi đĩa, nguồn điện) không tính vào cột thành công/đo và được liệt kê dưới bảng.

**Ghi chú cấu hình**

- Scope: 20 MiB instead of 100 MiB. Loss-limited TCP at 5% and RTT 100 ms reaches about 0.3 MB/s (Mathis), so a 100 MiB run would take about 6 minutes; goodput is a steady-state rate, so the smaller file changes run time, not the comparison.

## Từng ô (điểm × hệ thống)

| Điểm | Hệ thống | thành công/đo | Tổng (ms) | CI95 | CV | Setup T0→T3 (ms) | CI95 | Goodput dữ liệu (Mbit/s) | CI95 | CPU tổng (CPU-s/GiB) | RSS nhận (MiB) | chờ chunk P95 (ms) |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| default | baseline | 10/10 | 1 997 | [1 995; 2 007] | 1.6% | 134.1 | [132.9; 134.9] | 95.2 | [94.5; 95.2] | 13.59 | 34.3 | 3.68 |
| default | quic | 10/10 | 1 956 | [1 954; 1 957] | 0.1% | 94.2 | [93.5; 94.7] | 94.7 | [94.7; 94.7] | 36.08 | 34.3 | 6.59 |
| loss_pct=0.1 | baseline | 10/10 | 2 023 | [2 000; 2 051] | 2.4% | 133.8 | [132.4; 134.5] | 93.6 | [91.9; 94.9] | 13.67 | 34.3 | 4.50 |
| loss_pct=0.1 | quic | 10/10 | 1 956 | [1 955; 1 957] | 0.1% | 93.3 | [92.9; 94.2] | 94.7 | [94.6; 94.7] | 37.30 | 34.3 | 7.14 |
| loss_pct=0.5 | baseline | 10/10 | 2 600 | [2 390; 2 778] | 8.8% | 134.0 | [133.4; 134.6] | 73.3 | [66.8; 78.4] | 14.16 | 34.3 | 9.43 |
| loss_pct=0.5 | quic | 10/10 | 2 779 | [2 279; 3 186] | 27.4% | 93.3 | [93.3; 94.1] | 64.7 | [55.9; 80.1] | 43.63 | 34.3 | 11.78 |
| loss_pct=1 | baseline | 10/10 | 3 085 | [2 815; 3 448] | 12.4% | 132.8 | [132.1; 133.6] | 58.8 | [52.1; 65.0] | 14.72 | 34.3 | 12.67 |
| loss_pct=1 | quic | 10/10 | 4 643 | [4 005; 5 294] | 17.0% | 93.7 | [93.4; 94.5] | 37.8 | [33.0; 44.3] | 51.67 | 34.3 | 22.30 |
| loss_pct=2 | baseline | 10/10 | 4 972 | [4 458; 5 379] | 14.9% | 133.5 | [132.5; 134.4] | 36.3 | [33.9; 39.7] | 16.35 | 34.3 | 20.53 |
| loss_pct=2 | quic | 10/10 | 8 475 | [7 682; 8 504] | 9.2% | 93.7 | [93.1; 94.8] | 20.2 | [20.2; 22.6] | 59.20 | 34.3 | 34.59 |
| loss_pct=5 | baseline | 10/10 | 9 877 | [9 531; 11 008] | 9.0% | 133.5 | [132.8; 134.1] | 17.4 | [15.6; 18.1] | 20.42 | 34.3 | 41.14 |
| loss_pct=5 | quic | 10/10 | 12 736 | [12 352; 13 295] | 4.4% | 93.1 | [92.8; 94.4] | 13.4 | [12.8; 13.8] | 63.62 | 34.3 | 56.16 |
| rtt100-loss0 | baseline | 10/10 | 3 217 | [3 139; 3 439] | 6.9% | 575.4 | [574.8; 575.9] | 76.9 | [69.5; 79.8] | 13.58 | 34.3 | 4.11 |
| rtt100-loss0 | quic | 10/10 | 2 696 | [2 695; 2 698] | 0.1% | 375.2 | [374.7; 376.3] | 87.9 | [87.8; 87.9] | 40.44 | 34.3 | 6.98 |
| rtt100-loss1 | baseline | 10/10 | 13 581 | [12 355; 14 323] | 9.3% | 574.7 | [574.3; 575.5] | 13.4 | [12.6; 14.8] | 19.61 | 34.3 | 64.28 |
| rtt100-loss1 | quic | 10/10 | 27 789 | [25 018; 28 269] | 9.2% | 375.9 | [374.7; 377.1] | 6.2 | [6.1; 7.0] | 91.05 | 34.3 | 133.32 |
| rtt100-loss5 | baseline | 10/10 | 42 656 | [41 741; 45 874] | 5.7% | 575.8 | [575.4; 844.3] | 4.1 | [3.8; 4.2] | 32.81 | 34.3 | 183.24 |
| rtt100-loss5 | quic | 10/10 | 54 165 | [52 608; 56 990] | 4.4% | 375.6 | [375.1; 426.1] | 3.1 | [3.0; 3.2] | 97.40 | 34.3 | 257.66 |

**CPU của cả máy trong lượt đo** (`host_cpu`: phần trăm thời gian CPU của mọi CPU cộng lại; iowait là lúc CPU rảnh mà còn I/O đĩa đang chờ; steal là lúc hypervisor giữ vCPU lại). Cột cuối chỉ kết luận khi mọi batch chạy với các nút dùng chung mọi CPU; khi mỗi nút có CPU riêng thì ghi —.

| Điểm | Hệ thống | bận, trung vị (%) | bận, lớn nhất (%) | iowait, trung vị (%) | steal, lớn nhất (%) | CPU là giới hạn (bận, trung vị ≥ 90%) |
|---|---|---|---|---|---|---|
| default | baseline | 8.3 | 8.8 | 0.0 | 0.24 | không |
| default | quic | 17.8 | 19.6 | 0.0 | 0.00 | không |
| loss_pct=0.1 | baseline | 8.2 | 9.8 | 0.0 | 0.23 | không |
| loss_pct=0.1 | quic | 18.6 | 19.8 | 0.0 | 0.25 | không |
| loss_pct=0.5 | baseline | 6.7 | 8.1 | 0.0 | 0.20 | không |
| loss_pct=0.5 | quic | 15.5 | 18.0 | 0.0 | 0.24 | không |
| loss_pct=1 | baseline | 5.8 | 7.1 | 0.0 | 0.14 | không |
| loss_pct=1 | quic | 10.7 | 13.6 | 0.0 | 0.15 | không |
| loss_pct=2 | baseline | 4.1 | 4.8 | 0.0 | 0.11 | không |
| loss_pct=2 | quic | 7.0 | 8.0 | 0.0 | 0.06 | không |
| loss_pct=5 | baseline | 2.3 | 2.7 | 0.0 | 0.05 | không |
| loss_pct=5 | quic | 4.9 | 5.3 | 0.0 | 0.04 | không |
| rtt100-loss0 | baseline | 5.0 | 5.2 | 0.0 | 0.14 | không |
| rtt100-loss0 | quic | 13.7 | 14.2 | 0.0 | 0.17 | không |
| rtt100-loss1 | baseline | 1.8 | 2.2 | 0.0 | 0.05 | không |
| rtt100-loss1 | quic | 3.2 | 3.7 | 0.0 | 0.04 | không |
| rtt100-loss5 | baseline | 0.9 | 0.9 | 0.0 | 0.01 | không |
| rtt100-loss5 | quic | 1.8 | 1.9 | 0.0 | 0.01 | không |

## So sánh A → B

Δ = trung vị B − trung vị A; "lợi ích của B" theo quy ước của đặc tả (dương là B tốt hơn: Δt = (tA − tB)/tA với thời gian, Δg = (gB − gA)/gA với goodput). CI95 của Δ bằng bootstrap độc lập từng nhóm. "Khác biệt" khi CI loại trừ 0 và |Δ| ≥ 5% trung vị A. p Mann–Whitney chỉ để tham khảo.

| So sánh | Chỉ số | A | B | Δ = B − A | Δ% | lợi ích của B | CI95 của Δ | Kết luận | p (MW) |
|---|---|---|---|---|---|---|---|---|---|
| default: baseline → quic | t_total_ms | 1 997 | 1 956 | -40.8 | -2.0% | 2.0% | [-50.9; -39.0] | không phân biệt được | 0.000183 |
| default: baseline → quic | t_setup_ms | 134.1 | 94.2 | -39.9 | -29.8% | 29.8% | [-40.8; -38.4] | khác biệt: B tốt hơn | 0.000183 |
| default: baseline → quic | goodput_data_mbit | 95.2 | 94.7 | -0.4 | -0.5% | -0.5% | [-0.5; 0.2] | không phân biệt được | 0.104 |
| default: baseline → quic | cpu_s_per_gib_total | 13.59 | 36.08 | 22.49 | 165.5% | -165.5% | [21.39; 23.50] | khác biệt: B kém hơn | 0.000183 |
| default: baseline → quic | chunk_wait_p95_ms | 3.7 | 6.6 | 2.9 | 78.9% | -78.9% | [2.3; 4.2] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=0.1: baseline → quic | t_total_ms | 2 023 | 1 956 | -67.2 | -3.3% | 3.3% | [-101.6; -43.0] | không phân biệt được | 0.000183 |
| loss_pct=0.1: baseline → quic | t_setup_ms | 133.8 | 93.3 | -40.5 | -30.2% | 30.2% | [-41.2; -38.6] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=0.1: baseline → quic | goodput_data_mbit | 93.6 | 94.7 | 1.1 | 1.1% | 1.1% | [-0.2; 2.8] | không phân biệt được | 0.14 |
| loss_pct=0.1: baseline → quic | cpu_s_per_gib_total | 13.67 | 37.30 | 23.62 | 172.8% | -172.8% | [22.89; 24.91] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=0.1: baseline → quic | chunk_wait_p95_ms | 4.5 | 7.1 | 2.6 | 58.6% | -58.6% | [1.6; 3.4] | khác biệt: B kém hơn | 0.000583 |
| loss_pct=0.5: baseline → quic | t_total_ms | 2 600 | 2 779 | 179.2 | 6.9% | -6.9% | [-414.5; 673.5] | không phân biệt được | 0.571 |
| loss_pct=0.5: baseline → quic | t_setup_ms | 134.0 | 93.3 | -40.6 | -30.3% | 30.3% | [-41.1; -39.7] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=0.5: baseline → quic | goodput_data_mbit | 73.3 | 64.7 | -8.6 | -11.7% | -11.7% | [-19.5; 10.1] | không phân biệt được | 0.473 |
| loss_pct=0.5: baseline → quic | cpu_s_per_gib_total | 14.16 | 43.63 | 29.47 | 208.1% | -208.1% | [25.80; 31.63] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=0.5: baseline → quic | chunk_wait_p95_ms | 9.4 | 11.8 | 2.3 | 24.9% | -24.9% | [-1.8; 6.7] | không phân biệt được | 0.089 |
| loss_pct=1: baseline → quic | t_total_ms | 3 085 | 4 643 | 1 558 | 50.5% | -50.5% | [862.2; 2 123] | khác biệt: B kém hơn | 0.000769 |
| loss_pct=1: baseline → quic | t_setup_ms | 132.8 | 93.7 | -39.1 | -29.4% | 29.4% | [-39.9; -38.2] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=1: baseline → quic | goodput_data_mbit | 58.8 | 37.8 | -21.0 | -35.7% | -35.7% | [-28.1; -11.8] | khác biệt: B kém hơn | 0.000583 |
| loss_pct=1: baseline → quic | cpu_s_per_gib_total | 14.72 | 51.67 | 36.95 | 251.0% | -251.0% | [32.36; 38.77] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=1: baseline → quic | chunk_wait_p95_ms | 12.7 | 22.3 | 9.6 | 76.0% | -76.0% | [6.2; 12.9] | khác biệt: B kém hơn | 0.00044 |
| loss_pct=2: baseline → quic | t_total_ms | 4 972 | 8 475 | 3 503 | 70.5% | -70.5% | [2 574; 4 017] | khác biệt: B kém hơn | 0.000246 |
| loss_pct=2: baseline → quic | t_setup_ms | 133.5 | 93.7 | -39.7 | -29.8% | 29.8% | [-40.9; -38.3] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=2: baseline → quic | goodput_data_mbit | 36.3 | 20.2 | -16.1 | -44.3% | -44.3% | [-19.5; -12.9] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=2: baseline → quic | cpu_s_per_gib_total | 16.35 | 59.20 | 42.85 | 262.0% | -262.0% | [40.61; 45.42] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=2: baseline → quic | chunk_wait_p95_ms | 20.5 | 34.6 | 14.1 | 68.5% | -68.5% | [10.9; 16.3] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=5: baseline → quic | t_total_ms | 9 877 | 12 736 | 2 859 | 28.9% | -28.9% | [1 612; 3 418] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=5: baseline → quic | t_setup_ms | 133.5 | 93.1 | -40.4 | -30.2% | 30.2% | [-40.9; -39.1] | khác biệt: B tốt hơn | 0.00283 |
| loss_pct=5: baseline → quic | goodput_data_mbit | 17.4 | 13.4 | -4.0 | -23.2% | -23.2% | [-4.7; -2.0] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=5: baseline → quic | cpu_s_per_gib_total | 20.42 | 63.62 | 43.21 | 211.6% | -211.6% | [41.43; 44.66] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=5: baseline → quic | chunk_wait_p95_ms | 41.1 | 56.2 | 15.0 | 36.5% | -36.5% | [4.9; 18.8] | khác biệt: B kém hơn | 0.0022 |
| rtt100-loss0: baseline → quic | t_total_ms | 3 217 | 2 696 | -521.1 | -16.2% | 16.2% | [-764.9; -443.6] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss0: baseline → quic | t_setup_ms | 575.4 | 375.2 | -200.2 | -34.8% | 34.8% | [-200.8; -199.0] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss0: baseline → quic | goodput_data_mbit | 76.9 | 87.9 | 10.9 | 14.2% | 14.2% | [8.3; 18.3] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss0: baseline → quic | cpu_s_per_gib_total | 13.58 | 40.44 | 26.86 | 197.9% | -197.9% | [25.20; 27.56] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss0: baseline → quic | chunk_wait_p95_ms | 4.1 | 7.0 | 2.9 | 70.0% | -70.0% | [1.9; 3.4] | khác biệt: B kém hơn | 0.00283 |
| rtt100-loss1: baseline → quic | t_total_ms | 13 581 | 27 789 | 14 207 | 104.6% | -104.6% | [12 068; 15 451] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss1: baseline → quic | t_setup_ms | 574.7 | 375.9 | -198.8 | -34.6% | 34.6% | [-200.1; -197.7] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss1: baseline → quic | goodput_data_mbit | 13.4 | 6.2 | -7.1 | -53.4% | -53.4% | [-8.6; -6.3] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss1: baseline → quic | cpu_s_per_gib_total | 19.61 | 91.05 | 71.44 | 364.3% | -364.3% | [64.45; 74.75] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss1: baseline → quic | chunk_wait_p95_ms | 64.3 | 133.3 | 69.0 | 107.4% | -107.4% | [39.2; 88.9] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss5: baseline → quic | t_total_ms | 42 656 | 54 165 | 11 509 | 27.0% | -27.0% | [8 294; 14 334] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss5: baseline → quic | t_setup_ms | 575.8 | 375.6 | -200.2 | -34.8% | 34.8% | [-469.0; -150.0] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss5: baseline → quic | goodput_data_mbit | 4.1 | 3.1 | -0.9 | -22.8% | -22.8% | [-1.1; -0.6] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss5: baseline → quic | cpu_s_per_gib_total | 32.81 | 97.40 | 64.59 | 196.9% | -196.9% | [62.37; 67.30] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss5: baseline → quic | chunk_wait_p95_ms | 183.2 | 257.7 | 74.4 | 40.6% | -40.6% | [21.5; 98.6] | khác biệt: B kém hơn | 0.000246 |

## Kiểm tra mô phỏng mạng trước khi đo

| Batch / điểm | RTT danh định | RTT đo (min ping) | sai số | delay/chặng | iperf3 TCP (Mbit/s) | UDP mất (iperf3) | netem rơi |
|---|---|---|---|---|---|---|---|
| 20261214-162545 / rtt100-loss1 | 100.0 | 100.130 | 0.13% | 25.0000 | 10.5 | 0.98% | 0.99% |
| 20261214-162545 / workload=20MiB, rtt_ms=20, loss_pct=1, rate_mbit=100 | 20.0 | 20.145 | 0.72% | 5.0000 | 30.0 | 0.99% | 0.99% |
| 20261214-162545 / rtt100-loss5 | 100.0 | 100.144 | 0.14% | 25.0000 | 0.7 | 4.82% | 4.86% |
| 20261214-162545 / rtt100-loss0 | 100.0 | 100.157 | 0.16% | 25.0000 | 88.1 | 0.00% | 0.00% |
| 20261214-162545 / workload=20MiB, rtt_ms=20, loss_pct=0.5, rate_mbit=100 | 20.0 | 20.141 | 0.70% | 5.0000 | 51.7 | 0.53% | 0.53% |
| 20261214-162545 / workload=20MiB, rtt_ms=20, loss_pct=5, rate_mbit=100 | 20.0 | 20.131 | 0.66% | 5.0000 | 4.5 | 4.97% | 4.97% |
| 20261214-162545 / workload=20MiB, rtt_ms=20, loss_pct=0.1, rate_mbit=100 | 20.0 | 20.160 | 0.80% | 5.0000 | 90.2 | 0.11% | 0.11% |
| 20261214-162545 / workload=20MiB, rtt_ms=20, loss_pct=0, rate_mbit=100 | 20.0 | 20.125 | 0.62% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261214-162545 / workload=20MiB, rtt_ms=20, loss_pct=2, rate_mbit=100 | 20.0 | 20.123 | 0.62% | 5.0000 | 12.9 | 2.03% | 2.03% |

