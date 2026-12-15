# E2 — RTT: setup time and goodput

*Sinh tự động bởi `benchmark/analysis/analyze.py` lúc 2026-12-15T03:09:17+00:00 từ batch 20261214-153129. Không sửa tay: chạy lại `make analyze`.*

Trung vị kèm khoảng tin cậy 95% bootstrap của trung vị (10 000 lần lấy mẫu lại). Lượt khởi động và lượt đo CPU profile không tính. Lượt lỗi được đếm nhưng không vào thống kê. Lượt bị máy chủ làm xáo trộn (đồng hồ, cấu hình ghi đĩa, nguồn điện) không tính vào cột thành công/đo và được liệt kê dưới bảng.

## Từng ô (điểm × hệ thống)

| Điểm | Hệ thống | thành công/đo | Tổng (ms) | CI95 | CV | Setup T0→T3 (ms) | CI95 | Goodput dữ liệu (Mbit/s) | CI95 | CPU tổng (CPU-s/GiB) | RSS nhận (MiB) | chờ chunk P95 (ms) |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| rtt_ms=1 | baseline | 10/10 | 8 851 | [8 849; 8 852] | 0.0% | 37.1 | [35.8; 38.3] | 95.5 | [95.5; 95.5] | 6.89 | 34.6 | 5.50 |
| rtt_ms=1 | quic | 10/10 | 8 864 | [8 862; 8 865] | 0.0% | 34.9 | [33.2; 36.0] | 95.3 | [95.3; 95.4] | 35.47 | 34.6 | 7.16 |
| default | baseline | 10/10 | 9 044 | [9 042; 9 046] | 0.0% | 136.9 | [135.9; 137.4] | 95.4 | [95.4; 95.4] | 9.13 | 34.6 | 4.12 |
| default | quic | 10/10 | 9 015 | [9 014; 9 016] | 0.0% | 96.6 | [95.1; 97.1] | 95.2 | [95.2; 95.2] | 33.20 | 34.6 | 6.99 |
| rtt_ms=50 | baseline | 10/10 | 9 484 | [9 391; 9 739] | 2.4% | 299.5 | [298.9; 299.8] | 93.9 | [91.3; 94.8] | 9.35 | 34.6 | 4.27 |
| rtt_ms=50 | quic | 10/10 | 9 280 | [9 279; 9 280] | 0.0% | 199.4 | [198.7; 200.0] | 94.8 | [94.8; 94.8] | 34.44 | 34.6 | 6.98 |
| rtt_ms=100 | baseline | 10/10 | 10 442 | [9 970; 11 191] | 11.1% | 574.9 | [574.5; 575.6] | 89.4 | [82.9; 94.1] | 9.17 | 34.6 | 4.06 |
| rtt_ms=100 | quic | 10/10 | 9 753 | [9 752; 9 754] | 0.0% | 374.3 | [374.0; 376.0] | 93.7 | [93.7; 93.7] | 34.48 | 34.6 | 7.06 |
| rtt_ms=200 | baseline | 10/10 | 12 186 | [11 357; 12 656] | 9.1% | 1 125 | [1 125; 1 126] | 82.8 | [79.1; 90.4] | 10.13 | 34.6 | 3.59 |
| rtt_ms=200 | quic | 10/10 | 10 761 | [10 760; 10 762] | 0.0% | 724.7 | [724.2; 725.4] | 91.1 | [91.1; 91.1] | 35.53 | 34.6 | 7.20 |
| rtt_ms=300 | baseline | 10/10 | 13 490 | [12 337; 15 731] | 13.7% | 1 374 | [1 374; 1 374] | 78.4 | [67.0; 87.5] | 9.86 | 34.6 | 3.50 |
| rtt_ms=300 | quic | 10/10 | 11 809 | [11 808; 11 809] | 0.0% | 1 075 | [1 075; 1 075] | 88.3 | [88.3; 88.3] | 34.16 | 34.6 | 7.12 |

**CPU của cả máy trong lượt đo** (`host_cpu`: phần trăm thời gian CPU của mọi CPU cộng lại; iowait là lúc CPU rảnh mà còn I/O đĩa đang chờ; steal là lúc hypervisor giữ vCPU lại). Cột cuối chỉ kết luận khi mọi batch chạy với các nút dùng chung mọi CPU; khi mỗi nút có CPU riêng thì ghi —.

| Điểm | Hệ thống | bận, trung vị (%) | bận, lớn nhất (%) | iowait, trung vị (%) | steal, lớn nhất (%) | CPU là giới hạn (bận, trung vị ≥ 90%) |
|---|---|---|---|---|---|---|
| rtt_ms=1 | baseline | 4.6 | 6.7 | 0.5 | 0.06 | không |
| rtt_ms=1 | quic | 20.1 | 22.3 | 0.3 | 0.06 | không |
| default | baseline | 7.0 | 8.4 | 0.4 | 0.06 | không |
| default | quic | 19.0 | 21.1 | 0.3 | 0.06 | không |
| rtt_ms=50 | baseline | 7.2 | 8.5 | 0.4 | 0.05 | không |
| rtt_ms=50 | quic | 19.1 | 21.4 | 0.4 | 0.05 | không |
| rtt_ms=100 | baseline | 6.1 | 8.7 | 0.4 | 0.05 | không |
| rtt_ms=100 | quic | 17.8 | 21.1 | 0.3 | 0.05 | không |
| rtt_ms=200 | baseline | 5.9 | 6.8 | 0.5 | 0.04 | không |
| rtt_ms=200 | quic | 16.2 | 17.0 | 0.3 | 0.05 | không |
| rtt_ms=300 | baseline | 4.8 | 6.1 | 0.2 | 0.04 | không |
| rtt_ms=300 | quic | 14.2 | 15.1 | 0.3 | 0.04 | không |

**Lượt bị loại vì máy chủ xóa tệp mốc thời gian** (dữ liệu đã truyền xong nhưng tệp mốc của một bên bị xóa: systemd-logind xóa tệp của user trong /dev/shm khi phiên đăng nhập cuối của user đóng; giữ trong dữ liệu thô, không tính)

- rtt_ms=50 / baseline: lượt #27 (20261214-153129, bắt đầu 2026-12-14T15:39:07.003+00:00): mốc của sender mất, của receiver mất

Có 1 lượt đo lặp lại thay cho lượt bị loại ở trên (trường `replaces` trong `runs.jsonl`); chúng được tính như lượt đo thường.

## So sánh A → B

Δ = trung vị B − trung vị A; "lợi ích của B" theo quy ước của đặc tả (dương là B tốt hơn: Δt = (tA − tB)/tA với thời gian, Δg = (gB − gA)/gA với goodput). CI95 của Δ bằng bootstrap độc lập từng nhóm. "Khác biệt" khi CI loại trừ 0 và |Δ| ≥ 5% trung vị A. p Mann–Whitney chỉ để tham khảo.

| So sánh | Chỉ số | A | B | Δ = B − A | Δ% | lợi ích của B | CI95 của Δ | Kết luận | p (MW) |
|---|---|---|---|---|---|---|---|---|---|
| rtt_ms=1: baseline → quic | t_total_ms | 8 851 | 8 864 | 13.8 | 0.2% | -0.2% | [11.4; 15.8] | không phân biệt được | 0.000183 |
| rtt_ms=1: baseline → quic | t_setup_ms | 37.1 | 34.9 | -2.2 | -6.0% | 6.0% | [-4.5; -0.4] | khác biệt: B tốt hơn | 0.00728 |
| rtt_ms=1: baseline → quic | goodput_data_mbit | 95.5 | 95.3 | -0.2 | -0.2% | -0.2% | [-0.2; -0.2] | không phân biệt được | 0.000178 |
| rtt_ms=1: baseline → quic | cpu_s_per_gib_total | 6.89 | 35.47 | 28.58 | 414.9% | -414.9% | [28.40; 29.39] | khác biệt: B kém hơn | 0.000183 |
| rtt_ms=1: baseline → quic | chunk_wait_p95_ms | 5.5 | 7.2 | 1.7 | 30.2% | -30.2% | [0.9; 2.2] | khác biệt: B kém hơn | 0.000183 |
| default: baseline → quic | t_total_ms | 9 044 | 9 015 | -29.3 | -0.3% | 0.3% | [-31.8; -27.2] | không phân biệt được | 0.000183 |
| default: baseline → quic | t_setup_ms | 136.9 | 96.6 | -40.3 | -29.5% | 29.5% | [-41.8; -38.9] | khác biệt: B tốt hơn | 0.000183 |
| default: baseline → quic | goodput_data_mbit | 95.4 | 95.2 | -0.2 | -0.2% | -0.2% | [-0.2; -0.2] | không phân biệt được | 0.000171 |
| default: baseline → quic | cpu_s_per_gib_total | 9.13 | 33.20 | 24.06 | 263.5% | -263.5% | [23.34; 24.71] | khác biệt: B kém hơn | 0.000183 |
| default: baseline → quic | chunk_wait_p95_ms | 4.1 | 7.0 | 2.9 | 69.5% | -69.5% | [2.7; 3.6] | khác biệt: B kém hơn | 0.000183 |
| rtt_ms=50: baseline → quic | t_total_ms | 9 484 | 9 280 | -204.3 | -2.2% | 2.2% | [-460.1; -111.5] | không phân biệt được | 0.000183 |
| rtt_ms=50: baseline → quic | t_setup_ms | 299.5 | 199.4 | -100.0 | -33.4% | 33.4% | [-100.9; -99.3] | khác biệt: B tốt hơn | 0.000183 |
| rtt_ms=50: baseline → quic | goodput_data_mbit | 93.9 | 94.8 | 0.8 | 0.9% | 0.9% | [-0.1; 3.5] | không phân biệt được | 0.14 |
| rtt_ms=50: baseline → quic | cpu_s_per_gib_total | 9.35 | 34.44 | 25.09 | 268.4% | -268.4% | [24.43; 25.74] | khác biệt: B kém hơn | 0.000183 |
| rtt_ms=50: baseline → quic | chunk_wait_p95_ms | 4.3 | 7.0 | 2.7 | 63.4% | -63.4% | [2.1; 3.3] | khác biệt: B kém hơn | 0.000183 |
| rtt_ms=100: baseline → quic | t_total_ms | 10 442 | 9 753 | -689.5 | -6.6% | 6.6% | [-1 438; -217.4] | khác biệt: B tốt hơn | 0.000183 |
| rtt_ms=100: baseline → quic | t_setup_ms | 574.9 | 374.3 | -200.6 | -34.9% | 34.9% | [-201.3; -198.7] | khác biệt: B tốt hơn | 0.000183 |
| rtt_ms=100: baseline → quic | goodput_data_mbit | 89.4 | 93.7 | 4.4 | 4.9% | 4.9% | [-0.3; 10.0] | không phân biệt được | 0.473 |
| rtt_ms=100: baseline → quic | cpu_s_per_gib_total | 9.17 | 34.48 | 25.31 | 275.9% | -275.9% | [24.69; 25.79] | khác biệt: B kém hơn | 0.000183 |
| rtt_ms=100: baseline → quic | chunk_wait_p95_ms | 4.1 | 7.1 | 3.0 | 73.7% | -73.7% | [2.4; 3.8] | khác biệt: B kém hơn | 0.00283 |
| rtt_ms=200: baseline → quic | t_total_ms | 12 186 | 10 761 | -1 425 | -11.7% | 11.7% | [-1 895; -595.5] | khác biệt: B tốt hơn | 0.000183 |
| rtt_ms=200: baseline → quic | t_setup_ms | 1 125 | 724.7 | -400.5 | -35.6% | 35.6% | [-401.3; -399.6] | khác biệt: B tốt hơn | 0.000183 |
| rtt_ms=200: baseline → quic | goodput_data_mbit | 82.8 | 91.1 | 8.3 | 10.0% | 10.0% | [0.7; 12.0] | khác biệt: B tốt hơn | 0.00281 |
| rtt_ms=200: baseline → quic | cpu_s_per_gib_total | 10.13 | 35.53 | 25.40 | 250.7% | -250.7% | [24.62; 26.12] | khác biệt: B kém hơn | 0.000183 |
| rtt_ms=200: baseline → quic | chunk_wait_p95_ms | 3.6 | 7.2 | 3.6 | 100.4% | -100.4% | [2.9; 4.1] | khác biệt: B kém hơn | 0.000183 |
| rtt_ms=300: baseline → quic | t_total_ms | 13 490 | 11 809 | -1 682 | -12.5% | 12.5% | [-3 922; -528.1] | khác biệt: B tốt hơn | 0.000183 |
| rtt_ms=300: baseline → quic | t_setup_ms | 1 374 | 1 075 | -299.3 | -21.8% | 21.8% | [-299.7; -299.0] | khác biệt: B tốt hơn | 0.000183 |
| rtt_ms=300: baseline → quic | goodput_data_mbit | 78.4 | 88.3 | 9.9 | 12.6% | 12.6% | [0.7; 21.3] | khác biệt: B tốt hơn | 0.00283 |
| rtt_ms=300: baseline → quic | cpu_s_per_gib_total | 9.86 | 34.16 | 24.30 | 246.4% | -246.4% | [23.53; 25.51] | khác biệt: B kém hơn | 0.000183 |
| rtt_ms=300: baseline → quic | chunk_wait_p95_ms | 3.5 | 7.1 | 3.6 | 103.3% | -103.3% | [3.2; 3.9] | khác biệt: B kém hơn | 0.000183 |

## Kiểm tra mô phỏng mạng trước khi đo

| Batch / điểm | RTT danh định | RTT đo (min ping) | sai số | delay/chặng | iperf3 TCP (Mbit/s) | UDP mất (iperf3) | netem rơi |
|---|---|---|---|---|---|---|---|
| 20261214-153129 / workload=100MiB, rtt_ms=100, loss_pct=0, rate_mbit=100 | 100.0 | 100.135 | 0.13% | 25.0000 | 88.1 | 0.00% | 0.00% |
| 20261214-153129 / workload=100MiB, rtt_ms=1, loss_pct=0, rate_mbit=100 | 1.0 | 0.993 | -0.70% | 0.2265 | 95.4 | 0.00% | 0.00% |
| 20261214-153129 / workload=100MiB, rtt_ms=50, loss_pct=0, rate_mbit=100 | 50.0 | 50.141 | 0.28% | 12.5000 | 92.6 | 0.00% | 0.00% |
| 20261214-153129 / workload=100MiB, rtt_ms=300, loss_pct=0, rate_mbit=100 | 300.0 | 300.171 | 0.06% | 75.0000 | 66.7 | 0.00% | 0.00% |
| 20261214-153129 / workload=100MiB, rtt_ms=200, loss_pct=0, rate_mbit=100 | 200.0 | 200.125 | 0.06% | 50.0000 | 77.9 | 0.00% | 0.00% |
| 20261214-153129 / workload=100MiB, rtt_ms=20, loss_pct=0, rate_mbit=100 | 20.0 | 20.108 | 0.54% | 5.0000 | 94.7 | 0.00% | 0.00% |

