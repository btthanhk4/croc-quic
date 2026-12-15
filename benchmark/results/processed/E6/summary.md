# E6 — Chunk size (croc-quic only)

*Sinh tự động bởi `benchmark/analysis/analyze.py` lúc 2026-12-15T03:10:24+00:00 từ batch 20261214-210203. Không sửa tay: chạy lại `make analyze`.*

Trung vị kèm khoảng tin cậy 95% bootstrap của trung vị (10 000 lần lấy mẫu lại). Lượt khởi động và lượt đo CPU profile không tính. Lượt lỗi được đếm nhưng không vào thống kê. Lượt bị máy chủ làm xáo trộn (đồng hồ, cấu hình ghi đĩa, nguồn điện) không tính vào cột thành công/đo và được liệt kê dưới bảng.

**Ghi chú cấu hình**

- 32 KiB is croc v11's chunk size, kept as the reference point.

## Từng ô (điểm × hệ thống)

| Điểm | Hệ thống | thành công/đo | Tổng (ms) | CI95 | CV | Setup T0→T3 (ms) | CI95 | Goodput dữ liệu (Mbit/s) | CI95 | CPU tổng (CPU-s/GiB) | RSS nhận (MiB) | chờ chunk P95 (ms) |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| chunk32KiB | quic | 10/10 | 9 014 | [9 013; 9 015] | 0.0% | 95.1 | [94.8; 95.7] | 95.2 | [95.2; 95.2] | 32.89 | 34.7 | 6.73 |
| chunk64KiB | quic | 10/10 | 9 007 | [9 006; 9 008] | 0.0% | 94.8 | [94.4; 95.3] | 95.3 | [95.3; 95.3] | 31.35 | 34.7 | 15.34 |
| chunk256KiB | quic | 10/10 | 9 005 | [9 004; 9 005] | 0.0% | 95.6 | [95.1; 96.3] | 95.3 | [95.3; 95.3] | 31.21 | 34.7 | 74.63 |
| chunk1024KiB | quic | 10/10 | 9 005 | [9 004; 9 006] | 0.0% | 95.3 | [94.8; 95.9] | 95.3 | [95.3; 95.3] | 30.92 | 34.7 | 339.23 |
| chunk4096KiB | quic | 10/10 | 9 014 | [9 013; 9 017] | 0.0% | 95.5 | [94.8; 96.6] | 95.3 | [95.3; 95.3] | 31.14 | 39.6 | 1 386 |
| chunk8192KiB | quic | 10/10 | 9 026 | [9 023; 9 029] | 0.0% | 95.9 | [95.2; 96.5] | 95.3 | [95.3; 95.3] | 31.94 | 62.7 | 2 789 |

**CPU của cả máy trong lượt đo** (`host_cpu`: phần trăm thời gian CPU của mọi CPU cộng lại; iowait là lúc CPU rảnh mà còn I/O đĩa đang chờ; steal là lúc hypervisor giữ vCPU lại). Cột cuối chỉ kết luận khi mọi batch chạy với các nút dùng chung mọi CPU; khi mỗi nút có CPU riêng thì ghi —.

| Điểm | Hệ thống | bận, trung vị (%) | bận, lớn nhất (%) | iowait, trung vị (%) | steal, lớn nhất (%) | CPU là giới hạn (bận, trung vị ≥ 90%) |
|---|---|---|---|---|---|---|
| chunk32KiB | quic | 18.4 | 19.5 | 0.4 | 0.06 | không |
| chunk64KiB | quic | 17.7 | 18.5 | 0.3 | 0.06 | không |
| chunk256KiB | quic | 17.5 | 18.1 | 0.4 | 0.06 | không |
| chunk1024KiB | quic | 17.5 | 18.6 | 0.3 | 0.06 | không |
| chunk4096KiB | quic | 17.5 | 18.2 | 0.3 | 0.06 | không |
| chunk8192KiB | quic | 17.9 | 18.9 | 0.2 | 0.06 | không |

## So sánh A → B

Δ = trung vị B − trung vị A; "lợi ích của B" theo quy ước của đặc tả (dương là B tốt hơn: Δt = (tA − tB)/tA với thời gian, Δg = (gB − gA)/gA với goodput). CI95 của Δ bằng bootstrap độc lập từng nhóm. "Khác biệt" khi CI loại trừ 0 và |Δ| ≥ 5% trung vị A. p Mann–Whitney chỉ để tham khảo.

| So sánh | Chỉ số | A | B | Δ = B − A | Δ% | lợi ích của B | CI95 của Δ | Kết luận | p (MW) |
|---|---|---|---|---|---|---|---|---|---|
| quic: chunk32KiB → chunk64KiB | t_total_ms | 9 014 | 9 007 | -7.0 | -0.1% | 0.1% | [-8.2; -5.7] | không phân biệt được | 0.000183 |
| quic: chunk32KiB → chunk64KiB | t_setup_ms | 95.1 | 94.8 | -0.3 | -0.3% | 0.3% | [-0.9; 0.3] | không phân biệt được | 0.226 |
| quic: chunk32KiB → chunk64KiB | goodput_data_mbit | 95.2 | 95.3 | 0.1 | 0.1% | 0.1% | [0.1; 0.1] | không phân biệt được | 0.00018 |
| quic: chunk32KiB → chunk64KiB | cpu_s_per_gib_total | 32.89 | 31.35 | -1.54 | -4.7% | 4.7% | [-1.80; -0.65] | không phân biệt được | 0.000583 |
| quic: chunk32KiB → chunk64KiB | chunk_wait_p95_ms | 6.7 | 15.3 | 8.6 | 127.8% | -127.8% | [6.7; 9.6] | khác biệt: B kém hơn | 0.000183 |
| quic: chunk32KiB → chunk256KiB | t_total_ms | 9 014 | 9 005 | -9.5 | -0.1% | 0.1% | [-10.5; -8.5] | không phân biệt được | 0.000183 |
| quic: chunk32KiB → chunk256KiB | t_setup_ms | 95.1 | 95.6 | 0.6 | 0.6% | -0.6% | [-0.2; 1.2] | không phân biệt được | 0.121 |
| quic: chunk32KiB → chunk256KiB | goodput_data_mbit | 95.2 | 95.3 | 0.1 | 0.1% | 0.1% | [0.1; 0.1] | không phân biệt được | 0.00018 |
| quic: chunk32KiB → chunk256KiB | cpu_s_per_gib_total | 32.89 | 31.21 | -1.68 | -5.1% | 5.1% | [-2.44; -0.76] | khác biệt: B tốt hơn | 0.00044 |
| quic: chunk32KiB → chunk256KiB | chunk_wait_p95_ms | 6.7 | 74.6 | 67.9 | 1 008% | -1 008% | [65.4; 69.5] | khác biệt: B kém hơn | 0.000183 |
| quic: chunk32KiB → chunk1024KiB | t_total_ms | 9 014 | 9 005 | -9.2 | -0.1% | 0.1% | [-9.9; -8.1] | không phân biệt được | 0.000183 |
| quic: chunk32KiB → chunk1024KiB | t_setup_ms | 95.1 | 95.3 | 0.2 | 0.2% | -0.2% | [-0.4; 0.8] | không phân biệt được | 0.545 |
| quic: chunk32KiB → chunk1024KiB | goodput_data_mbit | 95.2 | 95.3 | 0.1 | 0.1% | 0.1% | [0.1; 0.1] | không phân biệt được | 0.000179 |
| quic: chunk32KiB → chunk1024KiB | cpu_s_per_gib_total | 32.89 | 30.92 | -1.96 | -6.0% | 6.0% | [-2.21; -0.93] | khác biệt: B tốt hơn | 0.000583 |
| quic: chunk32KiB → chunk1024KiB | chunk_wait_p95_ms | 6.7 | 339.2 | 332.5 | 4 939% | -4 939% | [325.4; 333.2] | khác biệt: B kém hơn | 0.000183 |
| quic: chunk32KiB → chunk4096KiB | t_total_ms | 9 014 | 9 014 | -0.6 | -0.0% | 0.0% | [-1.5; 2.8] | không phân biệt được | 0.623 |
| quic: chunk32KiB → chunk4096KiB | t_setup_ms | 95.1 | 95.5 | 0.4 | 0.4% | -0.4% | [-0.5; 1.5] | không phân biệt được | 0.385 |
| quic: chunk32KiB → chunk4096KiB | goodput_data_mbit | 95.2 | 95.3 | 0.1 | 0.1% | 0.1% | [0.1; 0.1] | không phân biệt được | 0.00018 |
| quic: chunk32KiB → chunk4096KiB | cpu_s_per_gib_total | 32.89 | 31.14 | -1.75 | -5.3% | 5.3% | [-2.29; -1.11] | khác biệt: B tốt hơn | 0.000183 |
| quic: chunk32KiB → chunk4096KiB | chunk_wait_p95_ms | 6.7 | 1 386 | 1 380 | 20 493% | -20 493% | [1 373; 1 384] | khác biệt: B kém hơn | 0.000183 |
| quic: chunk32KiB → chunk8192KiB | t_total_ms | 9 014 | 9 026 | 11.4 | 0.1% | -0.1% | [8.3; 15.3] | không phân biệt được | 0.000183 |
| quic: chunk32KiB → chunk8192KiB | t_setup_ms | 95.1 | 95.9 | 0.8 | 0.9% | -0.9% | [0.0; 1.6] | không phân biệt được | 0.0312 |
| quic: chunk32KiB → chunk8192KiB | goodput_data_mbit | 95.2 | 95.3 | 0.1 | 0.1% | 0.1% | [0.1; 0.1] | không phân biệt được | 0.000181 |
| quic: chunk32KiB → chunk8192KiB | cpu_s_per_gib_total | 32.89 | 31.94 | -0.95 | -2.9% | 2.9% | [-1.45; -0.02] | không phân biệt được | 0.0376 |
| quic: chunk32KiB → chunk8192KiB | chunk_wait_p95_ms | 6.7 | 2 789 | 2 782 | 41 322% | -41 322% | [2 774; 2 787] | khác biệt: B kém hơn | 0.000183 |

## Kiểm tra mô phỏng mạng trước khi đo

| Batch / điểm | RTT danh định | RTT đo (min ping) | sai số | delay/chặng | iperf3 TCP (Mbit/s) | UDP mất (iperf3) | netem rơi |
|---|---|---|---|---|---|---|---|
| 20261214-210203 / chunk32KiB | 20.0 | 20.108 | 0.54% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261214-210203 / chunk1024KiB | 20.0 | 20.095 | 0.47% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261214-210203 / chunk256KiB | 20.0 | 20.128 | 0.64% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261214-210203 / chunk8192KiB | 20.0 | 20.114 | 0.57% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261214-210203 / chunk64KiB | 20.0 | 20.114 | 0.57% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261214-210203 / chunk4096KiB | 20.0 | 20.114 | 0.57% | 5.0000 | 94.7 | 0.00% | 0.00% |

