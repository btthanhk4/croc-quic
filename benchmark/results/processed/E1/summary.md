# E1 — File size

*Sinh tự động bởi `benchmark/analysis/analyze.py` lúc 2026-12-15T03:09:02+00:00 từ batch 20261214-191320. Không sửa tay: chạy lại `make analyze`.*

Trung vị kèm khoảng tin cậy 95% bootstrap của trung vị (10 000 lần lấy mẫu lại). Lượt khởi động và lượt đo CPU profile không tính. Lượt lỗi được đếm nhưng không vào thống kê. Lượt bị máy chủ làm xáo trộn (đồng hồ, cấu hình ghi đĩa, nguồn điện) không tính vào cột thành công/đo và được liệt kê dưới bảng.

**Ghi chú cấu hình**

- Scope: 500 MiB and 1 GiB run 1 warm-up + 6 runs, 5 GiB 1 + 3 (spec: 2 + 10); a full matrix would take about 4.4 h for E1 alone. Their CIs are wider; P95 is not reported.

## Từng ô (điểm × hệ thống)

| Điểm | Hệ thống | thành công/đo | Tổng (ms) | CI95 | CV | Setup T0→T3 (ms) | CI95 | Goodput dữ liệu (Mbit/s) | CI95 | CPU tổng (CPU-s/GiB) | RSS nhận (MiB) | chờ chunk P95 (ms) |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 1MiB | baseline | 10/10 | 329.4 | [327.2; 333.7] | 1.6% | 133.7 | [132.9; 134.0] | 82.6 | [79.9; 84.3] | 101.94 | 44.3 | 4.43 |
| 1MiB | quic | 10/10 | 276.3 | [275.1; 278.7] | 0.7% | 91.7 | [90.6; 93.8] | 84.6 | [84.2; 85.3] | 118.43 | 44.3 | 7.41 |
| 10MiB | baseline | 10/10 | 1 115 | [1 114; 1 116] | 0.1% | 134.0 | [133.3; 134.7] | 94.9 | [94.9; 94.9] | 18.25 | 44.3 | 3.63 |
| 10MiB | quic | 10/10 | 1 072 | [1 072; 1 073] | 0.1% | 92.8 | [92.3; 93.6] | 94.1 | [94.0; 94.1] | 40.36 | 44.3 | 6.54 |
| default | baseline | 10/10 | 9 046 | [9 044; 9 136] | 1.5% | 137.3 | [135.0; 138.1] | 95.4 | [95.4; 95.4] | 9.15 | 44.3 | 3.93 |
| default | quic | 10/10 | 9 015 | [9 014; 9 017] | 0.4% | 95.7 | [95.2; 96.4] | 95.2 | [95.2; 95.2] | 33.49 | 44.3 | 7.18 |
| 500MiB | baseline | 6/6 | 45 271 | [44 273; 45 679] | 1.5% | 134.6 | [132.7; 143.8] | 95.5 | [95.5; 95.5] | 8.26 | 44.3 | 3.31 |
| 500MiB | quic | 6/6 | 44 313 | [44 309; 45 056] | 0.9% | 101.3 | [93.1; 106.3] | 95.3 | [95.3; 95.3] | 33.08 | 44.2 | 7.11 |
| 1GiB | baseline | 6/6 | 90 467 | [90 463; 96 753] | 3.5% | 143.9 | [134.2; 147.1] | 95.5 | [95.5; 95.5] | 8.49 | 44.3 | 3.17 |
| 1GiB | quic | 6/6 | 90 633 | [90 630; 94 209] | 3.2% | 103.4 | [97.5; 104.4] | 95.3 | [95.3; 95.3] | 33.16 | 44.3 | 7.02 |
| 5GiB | baseline | 3/3 | 496 427 | [490 978; 499 133] | 0.8% | 138.3 | [134.9; 140.3] | 95.5 | [95.5; 95.5] | 8.83 | 44.3 | 3.03 |
| 5GiB | quic | 3/3 | 498 897 | [492 700; 509 865] | 1.7% | 100.3 | [95.4; 102.8] | 95.3 | [95.3; 95.3] | 34.83 | 44.3 | 6.91 |

**CPU của cả máy trong lượt đo** (`host_cpu`: phần trăm thời gian CPU của mọi CPU cộng lại; iowait là lúc CPU rảnh mà còn I/O đĩa đang chờ; steal là lúc hypervisor giữ vCPU lại). Cột cuối chỉ kết luận khi mọi batch chạy với các nút dùng chung mọi CPU; khi mỗi nút có CPU riêng thì ghi —.

| Điểm | Hệ thống | bận, trung vị (%) | bận, lớn nhất (%) | iowait, trung vị (%) | steal, lớn nhất (%) | CPU là giới hạn (bận, trung vị ≥ 90%) |
|---|---|---|---|---|---|---|
| 1MiB | baseline | 11.2 | 11.9 | 0.0 | 0.00 | không |
| 1MiB | quic | 15.9 | 18.4 | 0.0 | 0.00 | không |
| 10MiB | baseline | 9.8 | 10.1 | 0.4 | 0.39 | không |
| 10MiB | quic | 17.9 | 19.5 | 0.0 | 0.43 | không |
| default | baseline | 6.9 | 8.5 | 0.4 | 0.06 | không |
| default | quic | 18.9 | 19.5 | 0.3 | 0.06 | không |
| 500MiB | baseline | 6.2 | 7.1 | 2.3 | 0.06 | không |
| 500MiB | quic | 19.0 | 19.6 | 1.1 | 0.05 | không |
| 1GiB | baseline | 6.0 | 6.5 | 1.7 | 0.05 | không |
| 1GiB | quic | 19.1 | 19.8 | 1.4 | 0.05 | không |
| 5GiB | baseline | 6.0 | 6.1 | 6.2 | 0.05 | không |
| 5GiB | quic | 18.9 | 19.5 | 6.5 | 0.04 | không |

## So sánh A → B

Δ = trung vị B − trung vị A; "lợi ích của B" theo quy ước của đặc tả (dương là B tốt hơn: Δt = (tA − tB)/tA với thời gian, Δg = (gB − gA)/gA với goodput). CI95 của Δ bằng bootstrap độc lập từng nhóm. "Khác biệt" khi CI loại trừ 0 và |Δ| ≥ 5% trung vị A. p Mann–Whitney chỉ để tham khảo.

| So sánh | Chỉ số | A | B | Δ = B − A | Δ% | lợi ích của B | CI95 của Δ | Kết luận | p (MW) |
|---|---|---|---|---|---|---|---|---|---|
| 1MiB: baseline → quic | t_total_ms | 329.4 | 276.3 | -53.2 | -16.1% | 16.1% | [-56.7; -50.2] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB: baseline → quic | t_setup_ms | 133.7 | 91.7 | -42.0 | -31.4% | 31.4% | [-43.1; -39.9] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB: baseline → quic | goodput_data_mbit | 82.6 | 84.6 | 2.0 | 2.5% | 2.5% | [0.4; 4.7] | không phân biệt được | 0.0257 |
| 1MiB: baseline → quic | cpu_s_per_gib_total | 101.94 | 118.43 | 16.49 | 16.2% | -16.2% | [12.03; 31.33] | khác biệt: B kém hơn | 0.000183 |
| 1MiB: baseline → quic | chunk_wait_p95_ms | 4.4 | 7.4 | 3.0 | 67.2% | -67.2% | [1.9; 3.7] | khác biệt: B kém hơn | 0.000583 |
| 10MiB: baseline → quic | t_total_ms | 1 115 | 1 072 | -42.7 | -3.8% | 3.8% | [-43.4; -41.8] | không phân biệt được | 0.000183 |
| 10MiB: baseline → quic | t_setup_ms | 134.0 | 92.8 | -41.2 | -30.8% | 30.8% | [-42.2; -40.3] | khác biệt: B tốt hơn | 0.000183 |
| 10MiB: baseline → quic | goodput_data_mbit | 94.9 | 94.1 | -0.8 | -0.8% | -0.8% | [-0.8; -0.7] | không phân biệt được | 0.000181 |
| 10MiB: baseline → quic | cpu_s_per_gib_total | 18.25 | 40.36 | 22.11 | 121.2% | -121.2% | [20.86; 24.28] | khác biệt: B kém hơn | 0.000183 |
| 10MiB: baseline → quic | chunk_wait_p95_ms | 3.6 | 6.5 | 2.9 | 80.2% | -80.2% | [2.5; 4.1] | khác biệt: B kém hơn | 0.000183 |
| default: baseline → quic | t_total_ms | 9 046 | 9 015 | -31.0 | -0.3% | 0.3% | [-121.1; -28.3] | không phân biệt được | 0.00131 |
| default: baseline → quic | t_setup_ms | 137.3 | 95.7 | -41.6 | -30.3% | 30.3% | [-42.6; -39.2] | khác biệt: B tốt hơn | 0.000183 |
| default: baseline → quic | goodput_data_mbit | 95.4 | 95.2 | -0.2 | -0.2% | -0.2% | [-0.2; -0.2] | không phân biệt được | 0.000179 |
| default: baseline → quic | cpu_s_per_gib_total | 9.15 | 33.49 | 24.33 | 265.9% | -265.9% | [23.94; 24.54] | khác biệt: B kém hơn | 0.000183 |
| default: baseline → quic | chunk_wait_p95_ms | 3.9 | 7.2 | 3.2 | 82.6% | -82.6% | [2.7; 3.8] | khác biệt: B kém hơn | 0.000183 |
| 500MiB: baseline → quic | t_total_ms | 45 271 | 44 313 | -957.3 | -2.1% | 2.1% | [-1 362; 360.4] | không phân biệt được | 0.378 |
| 500MiB: baseline → quic | t_setup_ms | 134.6 | 101.3 | -33.3 | -24.7% | 24.7% | [-46.1; -28.4] | khác biệt: B tốt hơn | 0.00507 |
| 500MiB: baseline → quic | goodput_data_mbit | 95.5 | 95.3 | -0.2 | -0.2% | -0.2% | [-0.2; -0.2] | không phân biệt được | 0.00427 |
| 500MiB: baseline → quic | cpu_s_per_gib_total | 8.26 | 33.08 | 24.82 | 300.5% | -300.5% | [23.68; 25.48] | khác biệt: B kém hơn | 0.00507 |
| 500MiB: baseline → quic | chunk_wait_p95_ms | 3.3 | 7.1 | 3.8 | 114.6% | -114.6% | [3.4; 4.1] | khác biệt: B kém hơn | 0.00507 |
| 1GiB: baseline → quic | t_total_ms | 90 467 | 90 633 | 166.0 | 0.2% | -0.2% | [-6 119; 3 743] | không phân biệt được | 0.23 |
| 1GiB: baseline → quic | t_setup_ms | 143.9 | 103.4 | -40.5 | -28.1% | 28.1% | [-46.5; -31.0] | khác biệt: B tốt hơn | 0.00507 |
| 1GiB: baseline → quic | goodput_data_mbit | 95.5 | 95.3 | -0.2 | -0.2% | -0.2% | [-0.2; -0.2] | không phân biệt được | 0.00434 |
| 1GiB: baseline → quic | cpu_s_per_gib_total | 8.49 | 33.16 | 24.67 | 290.6% | -290.6% | [24.29; 25.68] | khác biệt: B kém hơn | 0.00507 |
| 1GiB: baseline → quic | chunk_wait_p95_ms | 3.2 | 7.0 | 3.9 | 121.5% | -121.5% | [3.6; 4.2] | khác biệt: B kém hơn | 0.00507 |
| 5GiB: baseline → quic | t_total_ms | 496 427 | 498 897 | 2 471 | 0.5% | -0.5% | [-6 433; 18 887] | không phân biệt được | 0.663 |
| 5GiB: baseline → quic | t_setup_ms | 138.3 | 100.3 | -38.0 | -27.5% | 27.5% | [-45.0; -32.1] | khác biệt: B tốt hơn | 0.0809 |
| 5GiB: baseline → quic | goodput_data_mbit | 95.5 | 95.3 | -0.2 | -0.2% | -0.2% | [-0.2; -0.2] | không phân biệt được | 0.0593 |
| 5GiB: baseline → quic | cpu_s_per_gib_total | 8.83 | 34.83 | 26.00 | 294.4% | -294.4% | [25.73; 26.61] | khác biệt: B kém hơn | 0.0809 |
| 5GiB: baseline → quic | chunk_wait_p95_ms | 3.0 | 6.9 | 3.9 | 128.1% | -128.1% | [3.8; 4.1] | khác biệt: B kém hơn | 0.0809 |

## Kiểm tra mô phỏng mạng trước khi đo

| Batch / điểm | RTT danh định | RTT đo (min ping) | sai số | delay/chặng | iperf3 TCP (Mbit/s) | UDP mất (iperf3) | netem rơi |
|---|---|---|---|---|---|---|---|
| 20261214-191320 / workload=10MiB, rtt_ms=20, loss_pct=0, rate_mbit=100 | 20.0 | 20.110 | 0.55% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261214-191320 / workload=1MiB, rtt_ms=20, loss_pct=0, rate_mbit=100 | 20.0 | 20.109 | 0.55% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261214-191320 / workload=5GiB, rtt_ms=20, loss_pct=0, rate_mbit=100 | 20.0 | 20.113 | 0.56% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261214-191320 / workload=100MiB, rtt_ms=20, loss_pct=0, rate_mbit=100 | 20.0 | 20.095 | 0.47% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261214-191320 / workload=1GiB, rtt_ms=20, loss_pct=0, rate_mbit=100 | 20.0 | 20.114 | 0.57% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261214-191320 / workload=500MiB, rtt_ms=20, loss_pct=0, rate_mbit=100 | 20.0 | 20.106 | 0.53% | 5.0000 | 94.7 | 0.00% | 0.00% |

