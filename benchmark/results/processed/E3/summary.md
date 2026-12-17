# E3 — Packet loss on leg 2

*Sinh tự động bởi `benchmark/analysis/analyze.py` lúc 2026-12-17T13:45:58+00:00 từ batch 20261217-120119. Không sửa tay: chạy lại `make analyze`.*

Trung vị kèm khoảng tin cậy 95% bootstrap của trung vị (10 000 lần lấy mẫu lại). Lượt khởi động và lượt đo CPU profile không tính. Lượt lỗi được đếm nhưng không vào thống kê. Lượt bị máy chủ làm xáo trộn (đồng hồ, cấu hình ghi đĩa, nguồn điện) không tính vào cột thành công/đo và được liệt kê dưới bảng.

**Ghi chú cấu hình**

- Scope: 20 MiB instead of 100 MiB. Loss-limited TCP at 5% and RTT 100 ms reaches about 0.3 MB/s (Mathis), so a 100 MiB run would take about 6 minutes; goodput is a steady-state rate, so the smaller file changes run time, not the comparison.

## Từng ô (điểm × hệ thống)

| Điểm | Hệ thống | thành công/đo | Tổng (ms) | CI95 | CV | Setup T0→T3 (ms) | CI95 | Goodput dữ liệu (Mbit/s) | CI95 | CPU tổng (CPU-s/GiB) | RSS nhận (MiB) | chờ chunk P95 (ms) |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| default | baseline | 10/10 | 1 995 | [1 995; 1 996] | 0.0% | 134.0 | [133.5; 134.3] | 95.2 | [95.2; 95.2] | 20.47 | 34.8 | 3.49 |
| default | quic | 10/10 | 1 956 | [1 955; 1 957] | 0.1% | 94.8 | [94.1; 95.8] | 94.7 | [94.7; 94.7] | 73.02 | 34.8 | 7.15 |
| loss_pct=0.1 | baseline | 10/10 | 2 219 | [2 108; 2 261] | 4.6% | 134.0 | [132.9; 135.0] | 84.5 | [82.7; 89.6] | 20.57 | 34.8 | 7.68 |
| loss_pct=0.1 | quic | 10/10 | 2 764 | [2 608; 3 041] | 11.1% | 94.8 | [94.4; 95.5] | 65.1 | [58.7; 69.4] | 75.78 | 34.8 | 12.44 |
| loss_pct=0.5 | baseline | 10/10 | 3 485 | [3 225; 3 881] | 10.5% | 134.1 | [133.4; 135.1] | 51.7 | [46.0; 56.1] | 21.21 | 34.8 | 17.20 |
| loss_pct=0.5 | quic | 10/10 | 6 464 | [6 135; 6 608] | 5.9% | 95.2 | [94.0; 95.6] | 26.7 | [26.1; 28.2] | 83.51 | 34.8 | 30.10 |
| loss_pct=1 | baseline | 10/10 | 4 852 | [4 443; 5 553] | 11.7% | 133.9 | [132.6; 135.0] | 36.3 | [31.6; 39.8] | 22.70 | 34.8 | 20.63 |
| loss_pct=1 | quic | 10/10 | 9 382 | [9 058; 9 619] | 4.0% | 94.4 | [93.6; 95.3] | 18.2 | [17.8; 18.9] | 89.66 | 34.8 | 42.83 |
| loss_pct=2 | baseline | 10/10 | 8 578 | [7 011; 9 048] | 13.8% | 133.9 | [133.3; 134.9] | 20.5 | [19.6; 24.8] | 24.75 | 34.8 | 36.23 |
| loss_pct=2 | quic | 10/10 | 14 027 | [13 239; 14 280] | 5.6% | 95.0 | [94.0; 95.8] | 12.1 | [11.9; 12.9] | 95.18 | 34.8 | 61.50 |
| loss_pct=5 | baseline | 10/10 | 14 287 | [12 618; 16 359] | 19.5% | 134.9 | [134.2; 240.1] | 11.9 | [11.1; 13.8] | 29.13 | 34.8 | 59.70 |
| loss_pct=5 | quic | 10/10 | 23 069 | [22 825; 23 696] | 2.4% | 95.1 | [93.4; 95.7] | 7.3 | [7.1; 7.4] | 107.76 | 34.8 | 105.40 |
| rtt100-loss0 | baseline | 10/10 | 3 231 | [3 168; 3 247] | 2.3% | 575.6 | [575.2; 576.0] | 76.4 | [75.8; 78.8] | 21.77 | 34.8 | 3.89 |
| rtt100-loss0 | quic | 10/10 | 2 698 | [2 698; 2 700] | 0.1% | 376.1 | [375.6; 376.7] | 87.8 | [87.8; 87.8] | 75.01 | 34.8 | 7.48 |
| rtt100-loss1 | baseline | 10/10 | 18 919 | [15 960; 20 978] | 15.3% | 575.8 | [574.9; 576.6] | 9.5 | [8.4; 11.2] | 28.44 | 34.8 | 87.36 |
| rtt100-loss1 | quic | 10/10 | 44 113 | [42 673; 47 901] | 6.2% | 375.5 | [375.0; 376.3] | 3.9 | [3.6; 4.0] | 134.02 | 34.8 | 218.75 |
| rtt100-loss5 | baseline | 10/10 | 59 638 | [49 947; 67 244] | 23.1% | 577.1 | [575.6; 588.5] | 2.9 | [2.6; 3.5] | 47.69 | 34.8 | 250.71 |
| rtt100-loss5 | quic | 10/10 | 109 846 | [107 593; 110 971] | 1.8% | 376.0 | [374.5; 405.7] | 1.5 | [1.5; 1.6] | 174.69 | 34.8 | 456.76 |

**CPU của cả máy trong lượt đo** (`host_cpu`: phần trăm thời gian CPU của mọi CPU cộng lại; iowait là lúc CPU rảnh mà còn I/O đĩa đang chờ; steal là lúc hypervisor giữ vCPU lại). Cột cuối chỉ kết luận khi mọi batch chạy với các nút dùng chung mọi CPU; khi mỗi nút có CPU riêng thì ghi —.

| Điểm | Hệ thống | bận, trung vị (%) | bận, lớn nhất (%) | iowait, trung vị (%) | steal, lớn nhất (%) | CPU là giới hạn (bận, trung vị ≥ 90%) |
|---|---|---|---|---|---|---|
| default | baseline | 12.1 | 13.2 | 0.0 | 0.24 | không |
| default | quic | 37.8 | 38.5 | 0.0 | 0.26 | không |
| loss_pct=0.1 | baseline | 10.8 | 12.2 | 0.0 | 0.21 | không |
| loss_pct=0.1 | quic | 27.6 | 35.0 | 0.0 | 0.19 | không |
| loss_pct=0.5 | baseline | 7.4 | 8.3 | 0.0 | 0.17 | không |
| loss_pct=0.5 | quic | 13.0 | 16.5 | 0.0 | 0.09 | không |
| loss_pct=1 | baseline | 5.2 | 6.1 | 0.0 | 0.11 | không |
| loss_pct=1 | quic | 9.1 | 10.0 | 0.0 | 0.06 | không |
| loss_pct=2 | baseline | 3.2 | 4.1 | 0.0 | 0.08 | không |
| loss_pct=2 | quic | 6.5 | 7.1 | 0.0 | 0.04 | không |
| loss_pct=5 | baseline | 2.1 | 2.7 | 0.0 | 0.04 | không |
| loss_pct=5 | quic | 4.3 | 4.6 | 0.0 | 0.04 | không |
| rtt100-loss0 | baseline | 7.4 | 8.1 | 0.0 | 0.15 | không |
| rtt100-loss0 | quic | 26.1 | 26.8 | 0.0 | 0.18 | không |
| rtt100-loss1 | baseline | 1.6 | 1.9 | 0.0 | 0.03 | không |
| rtt100-loss1 | quic | 2.7 | 2.9 | 0.0 | 0.02 | không |
| rtt100-loss5 | baseline | 0.7 | 0.8 | 0.0 | 0.01 | không |
| rtt100-loss5 | quic | 1.5 | 1.6 | 0.0 | 0.01 | không |

**Mất gói thật sự trong lượt đo** (bộ đếm của netem trên relay → receiver: số lần rơi trên số gói). So sánh hai hệ thống chỉ công bằng khi tỉ lệ này bằng tỉ lệ cấu hình ở cả hai; tỉ lệ thấp hơn hẳn nghĩa là netem làm rơi cả lô gói như một gói (`benchmark/harness/lab.py`, `set_offload`).

| Điểm | Hệ thống | cấu hình (%) | đo được, trung vị (%) | nhỏ nhất–lớn nhất (%) | đạt (lệch ≤ 25%) |
|---|---|---|---|---|---|
| loss_pct=0.1 | baseline | 0.1 | 0.103 | 0.041–0.178 | có |
| loss_pct=0.1 | quic | 0.1 | 0.111 | 0.060–0.134 | có |
| loss_pct=0.5 | baseline | 0.5 | 0.499 | 0.397–0.676 | có |
| loss_pct=0.5 | quic | 0.5 | 0.498 | 0.435–0.565 | có |
| loss_pct=1 | baseline | 1 | 1.054 | 0.865–1.135 | có |
| loss_pct=1 | quic | 1 | 1.015 | 0.959–1.077 | có |
| loss_pct=2 | baseline | 2 | 2.027 | 1.835–2.172 | có |
| loss_pct=2 | quic | 2 | 1.990 | 1.794–2.165 | có |
| loss_pct=5 | baseline | 5 | 5.001 | 4.702–5.422 | có |
| loss_pct=5 | quic | 5 | 5.021 | 4.596–5.277 | có |
| rtt100-loss1 | baseline | 1 | 0.980 | 0.818–1.060 | có |
| rtt100-loss1 | quic | 1 | 1.020 | 0.893–1.156 | có |
| rtt100-loss5 | baseline | 5 | 4.886 | 4.656–5.245 | có |
| rtt100-loss5 | quic | 5 | 4.955 | 4.682–5.216 | có |

## So sánh A → B

Δ = trung vị B − trung vị A; "lợi ích của B" theo quy ước của đặc tả (dương là B tốt hơn: Δt = (tA − tB)/tA với thời gian, Δg = (gB − gA)/gA với goodput). CI95 của Δ bằng bootstrap độc lập từng nhóm. "Khác biệt" khi CI loại trừ 0 và |Δ| ≥ 5% trung vị A. p Mann–Whitney chỉ để tham khảo.

| So sánh | Chỉ số | A | B | Δ = B − A | Δ% | lợi ích của B | CI95 của Δ | Kết luận | p (MW) |
|---|---|---|---|---|---|---|---|---|---|
| default: baseline → quic | t_total_ms | 1 995 | 1 956 | -39.3 | -2.0% | 2.0% | [-40.1; -37.6] | không phân biệt được | 0.000183 |
| default: baseline → quic | t_setup_ms | 134.0 | 94.8 | -39.2 | -29.3% | 29.3% | [-40.0; -38.2] | khác biệt: B tốt hơn | 0.000183 |
| default: baseline → quic | goodput_data_mbit | 95.2 | 94.7 | -0.5 | -0.5% | -0.5% | [-0.5; -0.5] | không phân biệt được | 0.000179 |
| default: baseline → quic | cpu_s_per_gib_total | 20.47 | 73.02 | 52.54 | 256.7% | -256.7% | [51.32; 53.55] | khác biệt: B kém hơn | 0.000183 |
| default: baseline → quic | chunk_wait_p95_ms | 3.5 | 7.2 | 3.7 | 104.9% | -104.9% | [2.5; 4.2] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=0.1: baseline → quic | t_total_ms | 2 219 | 2 764 | 545.2 | 24.6% | -24.6% | [386.3; 828.2] | khác biệt: B kém hơn | 0.00171 |
| loss_pct=0.1: baseline → quic | t_setup_ms | 134.0 | 94.8 | -39.2 | -29.3% | 29.3% | [-40.3; -38.1] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=0.1: baseline → quic | goodput_data_mbit | 84.5 | 65.1 | -19.4 | -23.0% | -23.0% | [-26.6; -14.9] | khác biệt: B kém hơn | 0.00171 |
| loss_pct=0.1: baseline → quic | cpu_s_per_gib_total | 20.57 | 75.78 | 55.21 | 268.5% | -268.5% | [52.78; 56.60] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=0.1: baseline → quic | chunk_wait_p95_ms | 7.7 | 12.4 | 4.8 | 61.8% | -61.8% | [3.5; 7.2] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=0.5: baseline → quic | t_total_ms | 3 485 | 6 464 | 2 979 | 85.5% | -85.5% | [2 408; 3 304] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=0.5: baseline → quic | t_setup_ms | 134.1 | 95.2 | -38.8 | -29.0% | 29.0% | [-40.7; -38.0] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=0.5: baseline → quic | goodput_data_mbit | 51.7 | 26.7 | -24.9 | -48.3% | -48.3% | [-29.4; -18.5] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=0.5: baseline → quic | cpu_s_per_gib_total | 21.21 | 83.51 | 62.30 | 293.7% | -293.7% | [61.36; 64.06] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=0.5: baseline → quic | chunk_wait_p95_ms | 17.2 | 30.1 | 12.9 | 75.0% | -75.0% | [8.5; 15.7] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=1: baseline → quic | t_total_ms | 4 852 | 9 382 | 4 530 | 93.4% | -93.4% | [3 840; 5 023] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=1: baseline → quic | t_setup_ms | 133.9 | 94.4 | -39.5 | -29.5% | 29.5% | [-40.9; -38.1] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=1: baseline → quic | goodput_data_mbit | 36.3 | 18.2 | -18.1 | -49.8% | -49.8% | [-21.6; -13.7] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=1: baseline → quic | cpu_s_per_gib_total | 22.70 | 89.66 | 66.96 | 294.9% | -294.9% | [64.89; 68.59] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=1: baseline → quic | chunk_wait_p95_ms | 20.6 | 42.8 | 22.2 | 107.6% | -107.6% | [15.4; 32.1] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=2: baseline → quic | t_total_ms | 8 578 | 14 027 | 5 448 | 63.5% | -63.5% | [4 561; 7 027] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=2: baseline → quic | t_setup_ms | 133.9 | 95.0 | -38.9 | -29.0% | 29.0% | [-40.2; -37.9] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=2: baseline → quic | goodput_data_mbit | 20.5 | 12.1 | -8.4 | -40.8% | -40.8% | [-12.6; -7.3] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=2: baseline → quic | cpu_s_per_gib_total | 24.75 | 95.18 | 70.43 | 284.6% | -284.6% | [68.24; 73.60] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=2: baseline → quic | chunk_wait_p95_ms | 36.2 | 61.5 | 25.3 | 69.7% | -69.7% | [16.6; 32.1] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=5: baseline → quic | t_total_ms | 14 287 | 23 069 | 8 781 | 61.5% | -61.5% | [6 709; 10 436] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=5: baseline → quic | t_setup_ms | 134.9 | 95.1 | -39.8 | -29.5% | 29.5% | [-144.9; -39.0] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=5: baseline → quic | goodput_data_mbit | 11.9 | 7.3 | -4.6 | -38.5% | -38.5% | [-6.4; -3.5] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=5: baseline → quic | cpu_s_per_gib_total | 29.13 | 107.76 | 78.63 | 269.9% | -269.9% | [76.41; 80.92] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=5: baseline → quic | chunk_wait_p95_ms | 59.7 | 105.4 | 45.7 | 76.6% | -76.6% | [31.4; 78.4] | khác biệt: B kém hơn | 0.000769 |
| rtt100-loss0: baseline → quic | t_total_ms | 3 231 | 2 698 | -532.8 | -16.5% | 16.5% | [-550.1; -469.1] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss0: baseline → quic | t_setup_ms | 575.6 | 376.1 | -199.5 | -34.7% | 34.7% | [-200.2; -198.8] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss0: baseline → quic | goodput_data_mbit | 76.4 | 87.8 | 11.4 | 15.0% | 15.0% | [9.1; 12.0] | khác biệt: B tốt hơn | 0.000182 |
| rtt100-loss0: baseline → quic | cpu_s_per_gib_total | 21.77 | 75.01 | 53.24 | 244.5% | -244.5% | [52.48; 54.23] | khác biệt: B kém hơn | 0.000182 |
| rtt100-loss0: baseline → quic | chunk_wait_p95_ms | 3.9 | 7.5 | 3.6 | 92.3% | -92.3% | [1.5; 4.4] | khác biệt: B kém hơn | 0.000769 |
| rtt100-loss1: baseline → quic | t_total_ms | 18 919 | 44 113 | 25 193 | 133.2% | -133.2% | [22 467; 29 833] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss1: baseline → quic | t_setup_ms | 575.8 | 375.5 | -200.3 | -34.8% | 34.8% | [-201.3; -199.0] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss1: baseline → quic | goodput_data_mbit | 9.5 | 3.9 | -5.6 | -59.2% | -59.2% | [-7.5; -4.5] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss1: baseline → quic | cpu_s_per_gib_total | 28.44 | 134.02 | 105.57 | 371.2% | -371.2% | [101.47; 109.29] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss1: baseline → quic | chunk_wait_p95_ms | 87.4 | 218.7 | 131.4 | 150.4% | -150.4% | [110.9; 157.2] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss5: baseline → quic | t_total_ms | 59 638 | 109 846 | 50 208 | 84.2% | -84.2% | [43 364; 59 590] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss5: baseline → quic | t_setup_ms | 577.1 | 376.0 | -201.1 | -34.8% | 34.8% | [-213.1; -171.9] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss5: baseline → quic | goodput_data_mbit | 2.9 | 1.5 | -1.4 | -46.9% | -46.9% | [-1.9; -1.0] | khác biệt: B kém hơn | 0.000182 |
| rtt100-loss5: baseline → quic | cpu_s_per_gib_total | 47.69 | 174.69 | 127.00 | 266.3% | -266.3% | [121.42; 132.49] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss5: baseline → quic | chunk_wait_p95_ms | 250.7 | 456.8 | 206.0 | 82.2% | -82.2% | [161.8; 272.6] | khác biệt: B kém hơn | 0.00033 |

## Kiểm tra mô phỏng mạng trước khi đo

| Batch / điểm | RTT danh định | RTT đo (min ping) | sai số | delay/chặng | iperf3 TCP (Mbit/s) | UDP mất (iperf3) | netem rơi |
|---|---|---|---|---|---|---|---|
| 20261217-120119 / rtt100-loss1 | 100.0 | 100.141 | 0.14% | 25.0000 | 5.6 | 1.05% | 1.06% |
| 20261217-120119 / workload=20MiB, rtt_ms=20, loss_pct=1, rate_mbit=100 | 20.0 | 20.127 | 0.64% | 5.0000 | 13.6 | 0.97% | 0.97% |
| 20261217-120119 / rtt100-loss5 | 100.0 | 100.138 | 0.14% | 25.0000 | 1.0 | 5.13% | 5.18% |
| 20261217-120119 / rtt100-loss0 | 100.0 | 100.145 | 0.15% | 25.0000 | 88.4 | 0.00% | 0.00% |
| 20261217-120119 / workload=20MiB, rtt_ms=20, loss_pct=0.5, rate_mbit=100 | 20.0 | 20.107 | 0.53% | 5.0000 | 23.4 | 0.52% | 0.52% |
| 20261217-120119 / workload=20MiB, rtt_ms=20, loss_pct=5, rate_mbit=100 | 20.0 | 20.136 | 0.68% | 5.0000 | 4.2 | 5.12% | 5.13% |
| 20261217-120119 / workload=20MiB, rtt_ms=20, loss_pct=0.1, rate_mbit=100 | 20.0 | 20.107 | 0.53% | 5.0000 | 46.1 | 0.11% | 0.11% |
| 20261217-120119 / workload=20MiB, rtt_ms=20, loss_pct=0, rate_mbit=100 | 20.0 | 20.111 | 0.56% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261217-120119 / workload=20MiB, rtt_ms=20, loss_pct=2, rate_mbit=100 | 20.0 | 20.135 | 0.67% | 5.0000 | 7.0 | 1.95% | 1.95% |

