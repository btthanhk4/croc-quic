# E4 — Bottleneck bandwidth

*Sinh tự động bởi `benchmark/analysis/analyze.py` lúc 2026-12-15T03:09:41+00:00 từ batch 20261214-172813. Không sửa tay: chạy lại `make analyze`.*

Trung vị kèm khoảng tin cậy 95% bootstrap của trung vị (10 000 lần lấy mẫu lại). Lượt khởi động và lượt đo CPU profile không tính. Lượt lỗi được đếm nhưng không vào thống kê. Lượt bị máy chủ làm xáo trộn (đồng hồ, cấu hình ghi đĩa, nguồn điện) không tính vào cột thành công/đo và được liệt kê dưới bảng.

## Từng ô (điểm × hệ thống)

| Điểm | Hệ thống | thành công/đo | Tổng (ms) | CI95 | CV | Setup T0→T3 (ms) | CI95 | Goodput dữ liệu (Mbit/s) | CI95 | CPU tổng (CPU-s/GiB) | RSS nhận (MiB) | chờ chunk P95 (ms) |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| rate_mbit=10 | baseline | 10/10 | 88 091 | [88 088; 88 093] | 0.0% | 139.9 | [138.7; 140.3] | 9.6 | [9.6; 9.6] | 22.02 | 34.6 | 34.56 |
| rate_mbit=10 | quic | 10/10 | 88 205 | [88 203; 88 206] | 0.0% | 98.7 | [97.3; 98.9] | 9.5 | [9.5; 9.5] | 60.79 | 34.6 | 70.48 |
| rate_mbit=50 | baseline | 10/10 | 17 821 | [17 819; 17 822] | 0.0% | 137.0 | [136.3; 137.4] | 47.8 | [47.8; 47.8] | 12.03 | 34.6 | 7.63 |
| rate_mbit=50 | quic | 10/10 | 17 807 | [17 806; 17 809] | 0.0% | 95.5 | [94.6; 96.5] | 47.7 | [47.7; 47.7] | 39.62 | 34.6 | 14.02 |
| default | baseline | 10/10 | 9 044 | [9 042; 9 046] | 0.0% | 137.5 | [135.7; 138.4] | 95.4 | [95.4; 95.4] | 8.83 | 34.6 | 3.88 |
| default | quic | 10/10 | 9 014 | [9 012; 9 014] | 0.0% | 94.9 | [94.2; 95.3] | 95.2 | [95.2; 95.2] | 32.79 | 34.6 | 7.44 |
| rate_mbit=500 | baseline | 10/10 | 2 141 | [2 079; 2 272] | 7.4% | 136.8 | [136.5; 137.5] | 444.4 | [406.8; 459.5] | 5.33 | 34.6 | 1.06 |
| rate_mbit=500 | quic | 10/10 | 1 995 | [1 995; 1 996] | 0.1% | 95.4 | [94.0; 96.7] | 468.0 | [467.5; 468.3] | 27.28 | 34.6 | 1.45 |
| rate_mbit=1000 | baseline | 10/10 | 1 291 | [1 216; 1 334] | 5.6% | 136.6 | [136.3; 137.2] | 808.7 | [775.6; 868.4] | 5.01 | 34.6 | 0.69 |
| rate_mbit=1000 | quic | 10/10 | 1 539 | [1 506; 1 580] | 3.4% | 95.4 | [94.7; 95.9] | 628.0 | [609.9; 643.6] | 26.03 | 34.6 | 1.54 |

**CPU của cả máy trong lượt đo** (`host_cpu`: phần trăm thời gian CPU của mọi CPU cộng lại; iowait là lúc CPU rảnh mà còn I/O đĩa đang chờ; steal là lúc hypervisor giữ vCPU lại). Cột cuối chỉ kết luận khi mọi batch chạy với các nút dùng chung mọi CPU; khi mỗi nút có CPU riêng thì ghi —.

| Điểm | Hệ thống | bận, trung vị (%) | bận, lớn nhất (%) | iowait, trung vị (%) | steal, lớn nhất (%) | CPU là giới hạn (bận, trung vị ≥ 90%) |
|---|---|---|---|---|---|---|
| rate_mbit=10 | baseline | 1.4 | 1.4 | 0.1 | 0.03 | không |
| rate_mbit=10 | quic | 3.4 | 3.6 | 0.1 | 0.03 | không |
| rate_mbit=50 | baseline | 4.6 | 5.2 | 0.1 | 0.06 | không |
| rate_mbit=50 | quic | 11.1 | 12.0 | 0.1 | 0.06 | không |
| default | baseline | 6.8 | 7.5 | 0.4 | 0.06 | không |
| default | quic | 18.5 | 19.1 | 0.3 | 0.06 | không |
| rate_mbit=500 | baseline | 15.3 | 16.9 | 0.0 | 0.22 | không |
| rate_mbit=500 | quic | 67.2 | 69.6 | 0.0 | 0.24 | không |
| rate_mbit=1000 | baseline | 23.0 | 25.0 | 0.0 | 0.36 | không |
| rate_mbit=1000 | quic | 78.8 | 80.1 | 0.0 | 0.00 | không |

## So sánh A → B

Δ = trung vị B − trung vị A; "lợi ích của B" theo quy ước của đặc tả (dương là B tốt hơn: Δt = (tA − tB)/tA với thời gian, Δg = (gB − gA)/gA với goodput). CI95 của Δ bằng bootstrap độc lập từng nhóm. "Khác biệt" khi CI loại trừ 0 và |Δ| ≥ 5% trung vị A. p Mann–Whitney chỉ để tham khảo.

| So sánh | Chỉ số | A | B | Δ = B − A | Δ% | lợi ích của B | CI95 của Δ | Kết luận | p (MW) |
|---|---|---|---|---|---|---|---|---|---|
| rate_mbit=10: baseline → quic | t_total_ms | 88 091 | 88 205 | 114.5 | 0.1% | -0.1% | [111.2; 117.4] | không phân biệt được | 0.000183 |
| rate_mbit=10: baseline → quic | t_setup_ms | 139.9 | 98.7 | -41.2 | -29.5% | 29.5% | [-42.6; -40.4] | khác biệt: B tốt hơn | 0.000183 |
| rate_mbit=10: baseline → quic | goodput_data_mbit | 9.6 | 9.5 | -0.0 | -0.2% | -0.2% | [-0.0; -0.0] | không phân biệt được | 7.37e-05 |
| rate_mbit=10: baseline → quic | cpu_s_per_gib_total | 22.02 | 60.79 | 38.77 | 176.1% | -176.1% | [37.91; 40.29] | khác biệt: B kém hơn | 0.000183 |
| rate_mbit=10: baseline → quic | chunk_wait_p95_ms | 34.6 | 70.5 | 35.9 | 104.0% | -104.0% | [29.0; 43.8] | khác biệt: B kém hơn | 0.000183 |
| rate_mbit=50: baseline → quic | t_total_ms | 17 821 | 17 807 | -13.7 | -0.1% | 0.1% | [-14.6; -11.3] | không phân biệt được | 0.000183 |
| rate_mbit=50: baseline → quic | t_setup_ms | 137.0 | 95.5 | -41.5 | -30.3% | 30.3% | [-42.4; -40.4] | khác biệt: B tốt hơn | 0.000183 |
| rate_mbit=50: baseline → quic | goodput_data_mbit | 47.8 | 47.7 | -0.1 | -0.2% | -0.2% | [-0.1; -0.1] | không phân biệt được | 0.000105 |
| rate_mbit=50: baseline → quic | cpu_s_per_gib_total | 12.03 | 39.62 | 27.60 | 229.4% | -229.4% | [26.77; 28.70] | khác biệt: B kém hơn | 0.000183 |
| rate_mbit=50: baseline → quic | chunk_wait_p95_ms | 7.6 | 14.0 | 6.4 | 83.8% | -83.8% | [5.5; 7.3] | khác biệt: B kém hơn | 0.000183 |
| default: baseline → quic | t_total_ms | 9 044 | 9 014 | -29.9 | -0.3% | 0.3% | [-32.5; -28.8] | không phân biệt được | 0.000183 |
| default: baseline → quic | t_setup_ms | 137.5 | 94.9 | -42.6 | -31.0% | 31.0% | [-43.7; -40.8] | khác biệt: B tốt hơn | 0.000183 |
| default: baseline → quic | goodput_data_mbit | 95.4 | 95.2 | -0.2 | -0.2% | -0.2% | [-0.2; -0.2] | không phân biệt được | 0.000181 |
| default: baseline → quic | cpu_s_per_gib_total | 8.83 | 32.79 | 23.96 | 271.3% | -271.3% | [23.62; 24.23] | khác biệt: B kém hơn | 0.000182 |
| default: baseline → quic | chunk_wait_p95_ms | 3.9 | 7.4 | 3.6 | 91.6% | -91.6% | [2.6; 4.1] | khác biệt: B kém hơn | 0.000183 |
| rate_mbit=500: baseline → quic | t_total_ms | 2 141 | 1 995 | -146.1 | -6.8% | 6.8% | [-321.0; -84.2] | khác biệt: B tốt hơn | 0.000183 |
| rate_mbit=500: baseline → quic | t_setup_ms | 136.8 | 95.4 | -41.4 | -30.3% | 30.3% | [-43.0; -40.1] | khác biệt: B tốt hơn | 0.000183 |
| rate_mbit=500: baseline → quic | goodput_data_mbit | 444.4 | 468.0 | 23.6 | 5.3% | 5.3% | [8.2; 61.2] | khác biệt: B tốt hơn | 0.00283 |
| rate_mbit=500: baseline → quic | cpu_s_per_gib_total | 5.33 | 27.28 | 21.95 | 411.5% | -411.5% | [21.73; 22.42] | khác biệt: B kém hơn | 0.000183 |
| rate_mbit=500: baseline → quic | chunk_wait_p95_ms | 1.1 | 1.4 | 0.4 | 36.0% | -36.0% | [0.2; 0.5] | khác biệt: B kém hơn | 0.0113 |
| rate_mbit=1000: baseline → quic | t_total_ms | 1 291 | 1 539 | 247.5 | 19.2% | -19.2% | [189.2; 338.0] | khác biệt: B kém hơn | 0.000183 |
| rate_mbit=1000: baseline → quic | t_setup_ms | 136.6 | 95.4 | -41.2 | -30.2% | 30.2% | [-42.0; -40.7] | khác biệt: B tốt hơn | 0.000183 |
| rate_mbit=1000: baseline → quic | goodput_data_mbit | 808.7 | 628.0 | -180.7 | -22.3% | -22.3% | [-247.5; -141.2] | khác biệt: B kém hơn | 0.000183 |
| rate_mbit=1000: baseline → quic | cpu_s_per_gib_total | 5.01 | 26.03 | 21.02 | 419.9% | -419.9% | [20.43; 21.44] | khác biệt: B kém hơn | 0.000183 |
| rate_mbit=1000: baseline → quic | chunk_wait_p95_ms | 0.7 | 1.5 | 0.8 | 123.0% | -123.0% | [0.8; 0.9] | khác biệt: B kém hơn | 0.000183 |

## Kiểm tra mô phỏng mạng trước khi đo

| Batch / điểm | RTT danh định | RTT đo (min ping) | sai số | delay/chặng | iperf3 TCP (Mbit/s) | UDP mất (iperf3) | netem rơi |
|---|---|---|---|---|---|---|---|
| 20261214-172813 / workload=100MiB, rtt_ms=20, loss_pct=0, rate_mbit=100 | 20.0 | 20.128 | 0.64% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261214-172813 / workload=100MiB, rtt_ms=20, loss_pct=0, rate_mbit=1000 | 20.0 | 20.096 | 0.48% | 5.0000 | 937.9 | 0.13% | 0.00% |
| 20261214-172813 / workload=100MiB, rtt_ms=20, loss_pct=0, rate_mbit=50 | 20.0 | 20.125 | 0.62% | 5.0000 | 47.5 | 0.00% | 0.00% |
| 20261214-172813 / workload=100MiB, rtt_ms=20, loss_pct=0, rate_mbit=500 | 20.0 | 20.109 | 0.55% | 5.0000 | 470.3 | 0.00% | 0.00% |
| 20261214-172813 / workload=100MiB, rtt_ms=20, loss_pct=0, rate_mbit=10 | 20.0 | 20.175 | 0.87% | 5.0000 | 9.4 | 0.00% | 0.00% |

