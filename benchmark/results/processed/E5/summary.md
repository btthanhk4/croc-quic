# E5 — Parallelism: TCP N connections vs QUIC 1 connection x N streams vs QUIC N connections x 1 stream

*Sinh tự động bởi `benchmark/analysis/analyze.py` lúc 2026-12-15T03:10:18+00:00 từ batch 20261214-160054. Không sửa tay: chạy lại `make analyze`.*

Trung vị kèm khoảng tin cậy 95% bootstrap của trung vị (10 000 lần lấy mẫu lại). Lượt khởi động và lượt đo CPU profile không tính. Lượt lỗi được đếm nhưng không vào thống kê. Lượt bị máy chủ làm xáo trộn (đồng hồ, cấu hình ghi đĩa, nguồn điện) không tính vào cột thành công/đo và được liệt kê dưới bảng.

**Ghi chú cấu hình**

- croc v11 opens at most min(relay ports - 1, 8) data channels, so its branch stops at N=8.
- Scope: 20 MiB instead of 100 MiB, for the same reason as E3 (N=1 at 1% loss).
- Chunk wait time (H4): the receiver records every chunk completion (benchtiming series chunk-done); the gaps between consecutive completions give per-run P50/P95/max, and keep_series stores each run's series (gzip, deltas) under the batch's series/ directory.

## Từng ô (điểm × hệ thống)

| Điểm | Hệ thống | thành công/đo | Tổng (ms) | CI95 | CV | Setup T0→T3 (ms) | CI95 | Goodput dữ liệu (Mbit/s) | CI95 | CPU tổng (CPU-s/GiB) | RSS nhận (MiB) | chờ chunk P95 (ms) |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| N1-loss0 | baseline | 10/10 | 2 014 | [2 013; 2 014] | 0.3% | 133.9 | [133.5; 134.7] | 94.2 | [94.1; 94.3] | 10.52 | 35.2 | 3.64 |
| N1-loss0 | quic | 10/10 | 1 957 | [1 956; 1 959] | 0.1% | 94.0 | [92.9; 95.3] | 94.6 | [94.6; 94.7] | 42.98 | 35.0 | 3.49 |
| N1-loss0 | quic-conns | 10/10 | 1 971 | [1 970; 1 972] | 0.1% | 94.0 | [93.5; 94.8] | 94.6 | [94.6; 94.6] | 43.90 | 35.2 | 3.55 |
| N2-loss0 | baseline | 10/10 | 2 006 | [2 002; 2 029] | 1.6% | 134.3 | [133.3; 135.0] | 94.7 | [93.5; 94.8] | 12.32 | 35.2 | 3.70 |
| N2-loss0 | quic | 10/10 | 1 956 | [1 955; 1 958] | 0.1% | 94.2 | [93.1; 95.5] | 94.7 | [94.7; 94.7] | 37.77 | 35.1 | 5.33 |
| N2-loss0 | quic-conns | 10/10 | 1 964 | [1 963; 1 966] | 0.1% | 93.9 | [93.0; 94.4] | 95.0 | [95.0; 95.0] | 48.34 | 35.2 | 4.90 |
| N4-loss0 | baseline | 10/10 | 1 995 | [1 994; 2 036] | 1.9% | 133.2 | [132.7; 134.4] | 95.2 | [92.6; 95.2] | 13.61 | 35.1 | 3.75 |
| N4-loss0 | quic | 10/10 | 1 956 | [1 955; 1 957] | 0.1% | 94.2 | [93.4; 94.7] | 94.7 | [94.7; 94.7] | 37.42 | 35.2 | 6.85 |
| N4-loss0 | quic-conns | 10/10 | 1 964 | [1 963; 1 966] | 0.2% | 93.4 | [92.8; 94.4] | 95.1 | [94.9; 95.2] | 52.33 | 35.0 | 6.32 |
| N8-loss0 | baseline | 10/10 | 1 990 | [1 990; 2 049] | 2.0% | 133.8 | [133.4; 134.1] | 95.5 | [92.4; 95.5] | 14.92 | 35.1 | 4.52 |
| N8-loss0 | quic | 10/10 | 1 956 | [1 955; 1 958] | 0.1% | 94.3 | [93.5; 95.1] | 94.7 | [94.7; 94.8] | 39.78 | 34.9 | 9.59 |
| N8-loss0 | quic-conns | 10/10 | 1 974 | [1 971; 1 979] | 0.3% | 93.6 | [93.0; 94.6] | 94.7 | [94.5; 94.9] | 58.12 | 35.2 | 7.09 |
| N16-loss0 | quic | 10/10 | 1 956 | [1 954; 1 958] | 0.1% | 93.8 | [93.3; 94.9] | 94.8 | [94.7; 94.8] | 42.69 | 35.1 | 19.69 |
| N16-loss0 | quic-conns | 10/10 | 1 995 | [1 989; 2 005] | 0.5% | 94.3 | [93.4; 95.8] | 94.7 | [94.0; 94.9] | 68.66 | 35.2 | 7.29 |
| N32-loss0 | quic | 10/10 | 1 958 | [1 958; 1 959] | 0.1% | 94.3 | [93.6; 94.9] | 94.7 | [94.7; 94.8] | 43.41 | 35.2 | 19.72 |
| N32-loss0 | quic-conns | 10/10 | 2 032 | [2 026; 2 038] | 0.5% | 94.0 | [93.8; 94.7] | 94.6 | [94.5; 94.6] | 74.82 | 35.2 | 7.46 |
| N1-loss1 | baseline | 10/10 | 10 018 | [8 103; 10 836] | 16.5% | 134.0 | [133.7; 134.9] | 17.1 | [15.9; 21.3] | 19.22 | 35.2 | 30.65 |
| N1-loss1 | quic | 10/10 | 5 088 | [4 677; 5 876] | 12.2% | 94.6 | [93.4; 95.3] | 34.2 | [29.5; 37.3] | 53.39 | 35.2 | 18.41 |
| N1-loss1 | quic-conns | 10/10 | 4 774 | [4 470; 5 092] | 12.1% | 93.7 | [93.0; 94.8] | 36.7 | [34.3; 39.3] | 52.03 | 35.0 | 18.02 |
| N2-loss1 | baseline | 10/10 | 5 656 | [4 705; 6 480] | 16.5% | 133.7 | [133.4; 134.2] | 30.9 | [26.9; 37.5] | 16.15 | 35.2 | 20.91 |
| N2-loss1 | quic | 10/10 | 4 982 | [4 745; 5 615] | 13.6% | 95.1 | [93.8; 95.9] | 35.1 | [30.9; 36.8] | 52.55 | 35.0 | 20.98 |
| N2-loss1 | quic-conns | 10/10 | 2 499 | [2 385; 2 718] | 7.1% | 94.6 | [93.4; 95.3] | 72.9 | [67.2; 76.9] | 48.48 | 35.2 | 9.19 |
| N4-loss1 | baseline | 10/10 | 3 520 | [3 226; 3 796] | 12.3% | 134.0 | [133.1; 134.7] | 51.0 | [47.1; 56.1] | 15.43 | 35.2 | 13.95 |
| N4-loss1 | quic | 10/10 | 5 416 | [4 653; 6 127] | 20.8% | 93.7 | [93.2; 94.2] | 32.1 | [28.2; 38.7] | 54.35 | 35.0 | 22.74 |
| N4-loss1 | quic-conns | 10/10 | 2 002 | [1 987; 2 043] | 1.8% | 94.3 | [93.6; 94.9] | 93.5 | [91.9; 93.8] | 52.35 | 35.2 | 7.03 |
| N8-loss1 | baseline | 10/10 | 2 276 | [2 201; 2 643] | 9.3% | 133.9 | [132.8; 135.3] | 82.2 | [69.6; 84.8] | 15.38 | 35.2 | 8.25 |
| N8-loss1 | quic | 10/10 | 5 548 | [4 643; 6 053] | 19.1% | 93.7 | [93.0; 94.7] | 31.4 | [28.6; 37.6] | 54.87 | 35.1 | 34.27 |
| N8-loss1 | quic-conns | 10/10 | 2 006 | [1 986; 2 080] | 3.7% | 93.5 | [93.4; 94.2] | 93.8 | [92.8; 94.4] | 57.99 | 34.9 | 8.03 |
| N16-loss1 | quic | 10/10 | 5 631 | [5 050; 6 255] | 18.8% | 94.5 | [93.7; 95.8] | 30.8 | [27.7; 34.8] | 57.97 | 35.1 | 49.28 |
| N16-loss1 | quic-conns | 10/10 | 2 044 | [2 027; 2 064] | 1.3% | 93.7 | [93.4; 94.3] | 92.4 | [91.0; 93.6] | 66.84 | 35.0 | 8.80 |
| N32-loss1 | quic | 10/10 | 5 714 | [5 178; 6 013] | 9.5% | 93.9 | [93.5; 94.9] | 30.4 | [28.9; 33.7] | 57.68 | 35.0 | 52.76 |
| N32-loss1 | quic-conns | 10/10 | 2 071 | [2 064; 2 214] | 4.7% | 93.9 | [92.9; 94.5] | 92.8 | [89.4; 93.0] | 76.11 | 35.0 | 8.92 |

**CPU của cả máy trong lượt đo** (`host_cpu`: phần trăm thời gian CPU của mọi CPU cộng lại; iowait là lúc CPU rảnh mà còn I/O đĩa đang chờ; steal là lúc hypervisor giữ vCPU lại). Cột cuối chỉ kết luận khi mọi batch chạy với các nút dùng chung mọi CPU; khi mỗi nút có CPU riêng thì ghi —.

| Điểm | Hệ thống | bận, trung vị (%) | bận, lớn nhất (%) | iowait, trung vị (%) | steal, lớn nhất (%) | CPU là giới hạn (bận, trung vị ≥ 90%) |
|---|---|---|---|---|---|---|
| N1-loss0 | baseline | 5.8 | 6.5 | 0.0 | 0.23 | không |
| N1-loss0 | quic | 21.9 | 23.7 | 0.0 | 0.25 | không |
| N1-loss0 | quic-conns | 22.0 | 24.7 | 0.0 | 0.25 | không |
| N2-loss0 | baseline | 7.4 | 8.1 | 0.0 | 0.23 | không |
| N2-loss0 | quic | 19.0 | 19.8 | 0.0 | 0.00 | không |
| N2-loss0 | quic-conns | 24.4 | 25.6 | 0.0 | 0.25 | không |
| N4-loss0 | baseline | 8.6 | 10.0 | 0.0 | 0.00 | không |
| N4-loss0 | quic | 18.8 | 19.9 | 0.0 | 0.25 | không |
| N4-loss0 | quic-conns | 26.4 | 28.6 | 0.0 | 0.25 | không |
| N8-loss0 | baseline | 9.3 | 10.4 | 0.0 | 0.23 | không |
| N8-loss0 | quic | 19.4 | 21.4 | 0.0 | 0.25 | không |
| N8-loss0 | quic-conns | 29.1 | 29.9 | 0.0 | 0.25 | không |
| N16-loss0 | quic | 21.2 | 22.9 | 0.0 | 0.25 | không |
| N16-loss0 | quic-conns | 33.5 | 35.1 | 0.0 | 0.00 | không |
| N32-loss0 | quic | 21.9 | 24.2 | 0.0 | 0.25 | không |
| N32-loss0 | quic-conns | 35.9 | 38.1 | 0.0 | 0.25 | không |
| N1-loss1 | baseline | 2.3 | 2.9 | 0.0 | 0.06 | không |
| N1-loss1 | quic | 10.8 | 11.8 | 0.0 | 0.10 | không |
| N1-loss1 | quic-conns | 10.7 | 12.7 | 0.0 | 0.12 | không |
| N2-loss1 | baseline | 3.5 | 4.7 | 0.0 | 0.08 | không |
| N2-loss1 | quic | 10.1 | 11.7 | 0.0 | 0.11 | không |
| N2-loss1 | quic-conns | 19.0 | 23.9 | 0.0 | 0.19 | không |
| N4-loss1 | baseline | 5.8 | 6.5 | 0.0 | 0.15 | không |
| N4-loss1 | quic | 9.6 | 14.7 | 0.0 | 0.10 | không |
| N4-loss1 | quic-conns | 25.6 | 28.5 | 0.0 | 0.00 | không |
| N8-loss1 | baseline | 7.8 | 10.1 | 0.0 | 0.18 | không |
| N8-loss1 | quic | 10.1 | 13.6 | 0.0 | 0.11 | không |
| N8-loss1 | quic-conns | 27.7 | 30.6 | 0.0 | 0.25 | không |
| N16-loss1 | quic | 10.3 | 17.4 | 0.0 | 0.10 | không |
| N16-loss1 | quic-conns | 31.4 | 33.8 | 0.0 | 0.25 | không |
| N32-loss1 | quic | 10.2 | 11.4 | 0.0 | 0.11 | không |
| N32-loss1 | quic-conns | 34.3 | 36.8 | 0.0 | 0.24 | không |

## So sánh A → B

Δ = trung vị B − trung vị A; "lợi ích của B" theo quy ước của đặc tả (dương là B tốt hơn: Δt = (tA − tB)/tA với thời gian, Δg = (gB − gA)/gA với goodput). CI95 của Δ bằng bootstrap độc lập từng nhóm. "Khác biệt" khi CI loại trừ 0 và |Δ| ≥ 5% trung vị A. p Mann–Whitney chỉ để tham khảo.

| So sánh | Chỉ số | A | B | Δ = B − A | Δ% | lợi ích của B | CI95 của Δ | Kết luận | p (MW) |
|---|---|---|---|---|---|---|---|---|---|
| N1-loss0: baseline → quic | t_total_ms | 2 014 | 1 957 | -56.4 | -2.8% | 2.8% | [-57.7; -53.9] | không phân biệt được | 0.000183 |
| N1-loss0: baseline → quic | t_setup_ms | 133.9 | 94.0 | -40.0 | -29.8% | 29.8% | [-41.4; -38.6] | khác biệt: B tốt hơn | 0.000183 |
| N1-loss0: baseline → quic | goodput_data_mbit | 94.2 | 94.6 | 0.4 | 0.4% | 0.4% | [0.4; 0.5] | không phân biệt được | 0.000177 |
| N1-loss0: baseline → quic | cpu_s_per_gib_total | 10.52 | 42.98 | 32.46 | 308.4% | -308.4% | [31.21; 34.19] | khác biệt: B kém hơn | 0.000183 |
| N1-loss0: baseline → quic | chunk_wait_p95_ms | 3.6 | 3.5 | -0.2 | -4.2% | 4.2% | [-0.2; -0.1] | không phân biệt được | 0.0058 |
| N2-loss0: baseline → quic | t_total_ms | 2 006 | 1 956 | -50.0 | -2.5% | 2.5% | [-72.6; -45.0] | không phân biệt được | 0.000183 |
| N2-loss0: baseline → quic | t_setup_ms | 134.3 | 94.2 | -40.2 | -29.9% | 29.9% | [-41.5; -38.2] | khác biệt: B tốt hơn | 0.000183 |
| N2-loss0: baseline → quic | goodput_data_mbit | 94.7 | 94.7 | -0.0 | -0.0% | -0.0% | [-0.1; 1.2] | không phân biệt được | 0.734 |
| N2-loss0: baseline → quic | cpu_s_per_gib_total | 12.32 | 37.77 | 25.45 | 206.5% | -206.5% | [24.44; 26.40] | khác biệt: B kém hơn | 0.000183 |
| N2-loss0: baseline → quic | chunk_wait_p95_ms | 3.7 | 5.3 | 1.6 | 44.1% | -44.1% | [1.0; 1.9] | khác biệt: B kém hơn | 0.000183 |
| N4-loss0: baseline → quic | t_total_ms | 1 995 | 1 956 | -39.4 | -2.0% | 2.0% | [-80.6; -37.7] | không phân biệt được | 0.000183 |
| N4-loss0: baseline → quic | t_setup_ms | 133.2 | 94.2 | -39.0 | -29.3% | 29.3% | [-40.7; -38.3] | khác biệt: B tốt hơn | 0.000183 |
| N4-loss0: baseline → quic | goodput_data_mbit | 95.2 | 94.7 | -0.4 | -0.4% | -0.4% | [-0.5; 2.1] | không phân biệt được | 0.471 |
| N4-loss0: baseline → quic | cpu_s_per_gib_total | 13.61 | 37.42 | 23.82 | 175.0% | -175.0% | [22.56; 25.46] | khác biệt: B kém hơn | 0.000183 |
| N4-loss0: baseline → quic | chunk_wait_p95_ms | 3.8 | 6.8 | 3.1 | 82.4% | -82.4% | [2.4; 3.6] | khác biệt: B kém hơn | 0.000183 |
| N8-loss0: baseline → quic | t_total_ms | 1 990 | 1 956 | -34.1 | -1.7% | 1.7% | [-92.0; -32.2] | không phân biệt được | 0.000183 |
| N8-loss0: baseline → quic | t_setup_ms | 133.8 | 94.3 | -39.5 | -29.5% | 29.5% | [-40.3; -38.6] | khác biệt: B tốt hơn | 0.000183 |
| N8-loss0: baseline → quic | goodput_data_mbit | 95.5 | 94.7 | -0.7 | -0.8% | -0.8% | [-0.8; 2.3] | không phân biệt được | 0.473 |
| N8-loss0: baseline → quic | cpu_s_per_gib_total | 14.92 | 39.78 | 24.86 | 166.6% | -166.6% | [23.93; 25.98] | khác biệt: B kém hơn | 0.000183 |
| N8-loss0: baseline → quic | chunk_wait_p95_ms | 4.5 | 9.6 | 5.1 | 112.1% | -112.1% | [4.1; 6.6] | khác biệt: B kém hơn | 0.000183 |
| N1-loss1: baseline → quic | t_total_ms | 10 018 | 5 088 | -4 930 | -49.2% | 49.2% | [-5 860; -3 013] | khác biệt: B tốt hơn | 0.000183 |
| N1-loss1: baseline → quic | t_setup_ms | 134.0 | 94.6 | -39.4 | -29.4% | 29.4% | [-40.7; -38.7] | khác biệt: B tốt hơn | 0.000183 |
| N1-loss1: baseline → quic | goodput_data_mbit | 17.1 | 34.2 | 17.1 | 99.6% | 99.6% | [11.7; 20.5] | khác biệt: B tốt hơn | 0.000183 |
| N1-loss1: baseline → quic | cpu_s_per_gib_total | 19.22 | 53.39 | 34.17 | 177.8% | -177.8% | [31.44; 37.72] | khác biệt: B kém hơn | 0.000183 |
| N1-loss1: baseline → quic | chunk_wait_p95_ms | 30.7 | 18.4 | -12.2 | -40.0% | 40.0% | [-14.1; -8.2] | khác biệt: B tốt hơn | 0.000183 |
| N2-loss1: baseline → quic | t_total_ms | 5 656 | 4 982 | -673.9 | -11.9% | 11.9% | [-1 517; 464.5] | không phân biệt được | 0.307 |
| N2-loss1: baseline → quic | t_setup_ms | 133.7 | 95.1 | -38.6 | -28.9% | 28.9% | [-39.9; -37.8] | khác biệt: B tốt hơn | 0.00283 |
| N2-loss1: baseline → quic | goodput_data_mbit | 30.9 | 35.1 | 4.2 | 13.5% | 13.5% | [-3.8; 8.6] | không phân biệt được | 0.307 |
| N2-loss1: baseline → quic | cpu_s_per_gib_total | 16.15 | 52.55 | 36.40 | 225.5% | -225.5% | [33.55; 41.68] | khác biệt: B kém hơn | 0.000183 |
| N2-loss1: baseline → quic | chunk_wait_p95_ms | 20.9 | 21.0 | 0.1 | 0.3% | -0.3% | [-5.8; 1.7] | không phân biệt được | 0.678 |
| N4-loss1: baseline → quic | t_total_ms | 3 520 | 5 416 | 1 896 | 53.9% | -53.9% | [1 128; 2 726] | khác biệt: B kém hơn | 0.00361 |
| N4-loss1: baseline → quic | t_setup_ms | 134.0 | 93.7 | -40.3 | -30.1% | 30.1% | [-41.1; -39.3] | khác biệt: B tốt hơn | 0.000183 |
| N4-loss1: baseline → quic | goodput_data_mbit | 51.0 | 32.1 | -19.0 | -37.2% | -37.2% | [-25.9; -12.4] | khác biệt: B kém hơn | 0.00361 |
| N4-loss1: baseline → quic | cpu_s_per_gib_total | 15.43 | 54.35 | 38.91 | 252.1% | -252.1% | [35.31; 41.74] | khác biệt: B kém hơn | 0.000183 |
| N4-loss1: baseline → quic | chunk_wait_p95_ms | 13.9 | 22.7 | 8.8 | 63.0% | -63.0% | [2.3; 11.1] | khác biệt: B kém hơn | 0.00131 |
| N8-loss1: baseline → quic | t_total_ms | 2 276 | 5 548 | 3 272 | 143.8% | -143.8% | [2 294; 3 764] | khác biệt: B kém hơn | 0.000183 |
| N8-loss1: baseline → quic | t_setup_ms | 133.9 | 93.7 | -40.3 | -30.1% | 30.1% | [-41.7; -38.6] | khác biệt: B tốt hơn | 0.000183 |
| N8-loss1: baseline → quic | goodput_data_mbit | 82.2 | 31.4 | -50.8 | -61.8% | -61.8% | [-55.0; -36.9] | khác biệt: B kém hơn | 0.000183 |
| N8-loss1: baseline → quic | cpu_s_per_gib_total | 15.38 | 54.87 | 39.49 | 256.7% | -256.7% | [37.09; 43.40] | khác biệt: B kém hơn | 0.000183 |
| N8-loss1: baseline → quic | chunk_wait_p95_ms | 8.2 | 34.3 | 26.0 | 315.5% | -315.5% | [19.4; 33.5] | khác biệt: B kém hơn | 0.000183 |
| N1-loss0: baseline → quic-conns | t_total_ms | 2 014 | 1 971 | -42.2 | -2.1% | 2.1% | [-44.3; -41.0] | không phân biệt được | 0.000183 |
| N1-loss0: baseline → quic-conns | t_setup_ms | 133.9 | 94.0 | -39.9 | -29.8% | 29.8% | [-41.0; -39.2] | khác biệt: B tốt hơn | 0.000183 |
| N1-loss0: baseline → quic-conns | goodput_data_mbit | 94.2 | 94.6 | 0.4 | 0.4% | 0.4% | [0.3; 0.5] | không phân biệt được | 0.00018 |
| N1-loss0: baseline → quic-conns | cpu_s_per_gib_total | 10.52 | 43.90 | 33.37 | 317.1% | -317.1% | [31.10; 35.83] | khác biệt: B kém hơn | 0.000183 |
| N1-loss0: baseline → quic-conns | chunk_wait_p95_ms | 3.6 | 3.5 | -0.1 | -2.5% | 2.5% | [-0.1; -0.0] | không phân biệt được | 0.0257 |
| N2-loss0: baseline → quic-conns | t_total_ms | 2 006 | 1 964 | -41.7 | -2.1% | 2.1% | [-64.7; -37.2] | không phân biệt được | 0.000183 |
| N2-loss0: baseline → quic-conns | t_setup_ms | 134.3 | 93.9 | -40.5 | -30.1% | 30.1% | [-41.6; -39.0] | khác biệt: B tốt hơn | 0.000183 |
| N2-loss0: baseline → quic-conns | goodput_data_mbit | 94.7 | 95.0 | 0.3 | 0.3% | 0.3% | [0.2; 1.5] | không phân biệt được | 0.000181 |
| N2-loss0: baseline → quic-conns | cpu_s_per_gib_total | 12.32 | 48.34 | 36.01 | 292.2% | -292.2% | [33.46; 37.58] | khác biệt: B kém hơn | 0.000183 |
| N2-loss0: baseline → quic-conns | chunk_wait_p95_ms | 3.7 | 4.9 | 1.2 | 32.3% | -32.3% | [0.6; 1.4] | khác biệt: B kém hơn | 0.000183 |
| N4-loss0: baseline → quic-conns | t_total_ms | 1 995 | 1 964 | -30.7 | -1.5% | 1.5% | [-82.0; -29.3] | không phân biệt được | 0.000183 |
| N4-loss0: baseline → quic-conns | t_setup_ms | 133.2 | 93.4 | -39.8 | -29.9% | 29.9% | [-41.1; -38.7] | khác biệt: B tốt hơn | 0.000183 |
| N4-loss0: baseline → quic-conns | goodput_data_mbit | 95.2 | 95.1 | -0.0 | -0.0% | -0.0% | [-0.2; 2.5] | không phân biệt được | 0.791 |
| N4-loss0: baseline → quic-conns | cpu_s_per_gib_total | 13.61 | 52.33 | 38.72 | 284.6% | -284.6% | [37.59; 40.46] | khác biệt: B kém hơn | 0.000183 |
| N4-loss0: baseline → quic-conns | chunk_wait_p95_ms | 3.8 | 6.3 | 2.6 | 68.4% | -68.4% | [2.2; 2.8] | khác biệt: B kém hơn | 0.000183 |
| N8-loss0: baseline → quic-conns | t_total_ms | 1 990 | 1 974 | -16.9 | -0.8% | 0.8% | [-71.3; -11.6] | không phân biệt được | 0.000183 |
| N8-loss0: baseline → quic-conns | t_setup_ms | 133.8 | 93.6 | -40.2 | -30.1% | 30.1% | [-40.8; -39.1] | khác biệt: B tốt hơn | 0.000183 |
| N8-loss0: baseline → quic-conns | goodput_data_mbit | 95.5 | 94.7 | -0.8 | -0.8% | -0.8% | [-0.9; 2.2] | không phân biệt được | 0.473 |
| N8-loss0: baseline → quic-conns | cpu_s_per_gib_total | 14.92 | 58.12 | 43.20 | 289.5% | -289.5% | [42.03; 43.96] | khác biệt: B kém hơn | 0.000183 |
| N8-loss0: baseline → quic-conns | chunk_wait_p95_ms | 4.5 | 7.1 | 2.6 | 56.8% | -56.8% | [2.4; 2.8] | khác biệt: B kém hơn | 0.000183 |
| N1-loss1: baseline → quic-conns | t_total_ms | 10 018 | 4 774 | -5 244 | -52.3% | 52.3% | [-6 058; -3 329] | khác biệt: B tốt hơn | 0.000183 |
| N1-loss1: baseline → quic-conns | t_setup_ms | 134.0 | 93.7 | -40.3 | -30.1% | 30.1% | [-41.3; -39.1] | khác biệt: B tốt hơn | 0.000183 |
| N1-loss1: baseline → quic-conns | goodput_data_mbit | 17.1 | 36.7 | 19.5 | 113.9% | 113.9% | [14.6; 21.9] | khác biệt: B tốt hơn | 0.000183 |
| N1-loss1: baseline → quic-conns | cpu_s_per_gib_total | 19.22 | 52.03 | 32.81 | 170.8% | -170.8% | [30.42; 35.53] | khác biệt: B kém hơn | 0.000183 |
| N1-loss1: baseline → quic-conns | chunk_wait_p95_ms | 30.7 | 18.0 | -12.6 | -41.2% | 41.2% | [-13.7; -8.3] | khác biệt: B tốt hơn | 0.000183 |
| N2-loss1: baseline → quic-conns | t_total_ms | 5 656 | 2 499 | -3 157 | -55.8% | 55.8% | [-3 984; -2 134] | khác biệt: B tốt hơn | 0.000183 |
| N2-loss1: baseline → quic-conns | t_setup_ms | 133.7 | 94.6 | -39.1 | -29.3% | 29.3% | [-40.5; -38.5] | khác biệt: B tốt hơn | 0.00283 |
| N2-loss1: baseline → quic-conns | goodput_data_mbit | 30.9 | 72.9 | 41.9 | 135.4% | 135.4% | [33.4; 47.2] | khác biệt: B tốt hơn | 0.000183 |
| N2-loss1: baseline → quic-conns | cpu_s_per_gib_total | 16.15 | 48.48 | 32.33 | 200.3% | -200.3% | [29.74; 35.47] | khác biệt: B kém hơn | 0.000183 |
| N2-loss1: baseline → quic-conns | chunk_wait_p95_ms | 20.9 | 9.2 | -11.7 | -56.1% | 56.1% | [-17.7; -10.2] | khác biệt: B tốt hơn | 0.000183 |
| N4-loss1: baseline → quic-conns | t_total_ms | 3 520 | 2 002 | -1 517 | -43.1% | 43.1% | [-1 802; -1 223] | khác biệt: B tốt hơn | 0.000183 |
| N4-loss1: baseline → quic-conns | t_setup_ms | 134.0 | 94.3 | -39.7 | -29.6% | 29.6% | [-40.6; -38.7] | khác biệt: B tốt hơn | 0.000183 |
| N4-loss1: baseline → quic-conns | goodput_data_mbit | 51.0 | 93.5 | 42.5 | 83.2% | 83.2% | [37.3; 46.6] | khác biệt: B tốt hơn | 0.000183 |
| N4-loss1: baseline → quic-conns | cpu_s_per_gib_total | 15.43 | 52.35 | 36.92 | 239.2% | -239.2% | [34.96; 38.51] | khác biệt: B kém hơn | 0.000183 |
| N4-loss1: baseline → quic-conns | chunk_wait_p95_ms | 13.9 | 7.0 | -6.9 | -49.6% | 49.6% | [-13.3; -5.0] | khác biệt: B tốt hơn | 0.000183 |
| N8-loss1: baseline → quic-conns | t_total_ms | 2 276 | 2 006 | -270.3 | -11.9% | 11.9% | [-646.6; -171.5] | khác biệt: B tốt hơn | 0.00044 |
| N8-loss1: baseline → quic-conns | t_setup_ms | 133.9 | 93.5 | -40.4 | -30.2% | 30.2% | [-41.8; -39.0] | khác biệt: B tốt hơn | 0.000183 |
| N8-loss1: baseline → quic-conns | goodput_data_mbit | 82.2 | 93.8 | 11.6 | 14.1% | 14.1% | [8.3; 24.3] | khác biệt: B tốt hơn | 0.000246 |
| N8-loss1: baseline → quic-conns | cpu_s_per_gib_total | 15.38 | 57.99 | 42.61 | 277.0% | -277.0% | [41.20; 43.65] | khác biệt: B kém hơn | 0.000183 |
| N8-loss1: baseline → quic-conns | chunk_wait_p95_ms | 8.2 | 8.0 | -0.2 | -2.6% | 2.6% | [-3.1; 0.5] | không phân biệt được | 0.623 |
| N1-loss0: quic-conns → quic | t_total_ms | 1 971 | 1 957 | -14.1 | -0.7% | 0.7% | [-15.6; -11.1] | không phân biệt được | 0.000183 |
| N1-loss0: quic-conns → quic | t_setup_ms | 94.0 | 94.0 | -0.0 | -0.0% | 0.0% | [-1.2; 1.5] | không phân biệt được | 0.91 |
| N1-loss0: quic-conns → quic | goodput_data_mbit | 94.6 | 94.6 | 0.0 | 0.0% | 0.0% | [0.0; 0.1] | không phân biệt được | 0.000176 |
| N1-loss0: quic-conns → quic | cpu_s_per_gib_total | 43.90 | 42.98 | -0.91 | -2.1% | 2.1% | [-3.63; 1.31] | không phân biệt được | 0.473 |
| N1-loss0: quic-conns → quic | chunk_wait_p95_ms | 3.5 | 3.5 | -0.1 | -1.7% | 1.7% | [-0.2; 0.0] | không phân biệt được | 0.241 |
| N2-loss0: quic-conns → quic | t_total_ms | 1 964 | 1 956 | -8.3 | -0.4% | 0.4% | [-10.3; -6.0] | không phân biệt được | 0.000183 |
| N2-loss0: quic-conns → quic | t_setup_ms | 93.9 | 94.2 | 0.3 | 0.3% | -0.3% | [-1.1; 1.8] | không phân biệt được | 0.473 |
| N2-loss0: quic-conns → quic | goodput_data_mbit | 95.0 | 94.7 | -0.3 | -0.3% | -0.3% | [-0.3; -0.3] | không phân biệt được | 0.000182 |
| N2-loss0: quic-conns → quic | cpu_s_per_gib_total | 48.34 | 37.77 | -10.56 | -21.9% | 21.9% | [-11.99; -8.23] | khác biệt: B tốt hơn | 0.000183 |
| N2-loss0: quic-conns → quic | chunk_wait_p95_ms | 4.9 | 5.3 | 0.4 | 8.9% | -8.9% | [0.3; 0.6] | khác biệt: B kém hơn | 0.00033 |
| N4-loss0: quic-conns → quic | t_total_ms | 1 964 | 1 956 | -8.7 | -0.4% | 0.4% | [-10.4; -6.7] | không phân biệt được | 0.000183 |
| N4-loss0: quic-conns → quic | t_setup_ms | 93.4 | 94.2 | 0.8 | 0.9% | -0.9% | [-0.6; 1.7] | không phân biệt được | 0.14 |
| N4-loss0: quic-conns → quic | goodput_data_mbit | 95.1 | 94.7 | -0.4 | -0.4% | -0.4% | [-0.4; -0.2] | không phân biệt được | 0.00283 |
| N4-loss0: quic-conns → quic | cpu_s_per_gib_total | 52.33 | 37.42 | -14.91 | -28.5% | 28.5% | [-16.99; -12.61] | khác biệt: B tốt hơn | 0.000183 |
| N4-loss0: quic-conns → quic | chunk_wait_p95_ms | 6.3 | 6.8 | 0.5 | 8.3% | -8.3% | [-0.1; 1.1] | không phân biệt được | 0.0539 |
| N8-loss0: quic-conns → quic | t_total_ms | 1 974 | 1 956 | -17.2 | -0.9% | 0.9% | [-23.1; -14.4] | không phân biệt được | 0.000183 |
| N8-loss0: quic-conns → quic | t_setup_ms | 93.6 | 94.3 | 0.7 | 0.8% | -0.8% | [-0.5; 1.6] | không phân biệt được | 0.273 |
| N8-loss0: quic-conns → quic | goodput_data_mbit | 94.7 | 94.7 | 0.0 | 0.1% | 0.1% | [-0.2; 0.3] | không phân biệt được | 0.52 |
| N8-loss0: quic-conns → quic | cpu_s_per_gib_total | 58.12 | 39.78 | -18.34 | -31.6% | 31.6% | [-19.34; -16.90] | khác biệt: B tốt hơn | 0.000183 |
| N8-loss0: quic-conns → quic | chunk_wait_p95_ms | 7.1 | 9.6 | 2.5 | 35.3% | -35.3% | [1.4; 4.0] | khác biệt: B kém hơn | 0.000183 |
| N16-loss0: quic-conns → quic | t_total_ms | 1 995 | 1 956 | -39.3 | -2.0% | 2.0% | [-48.4; -32.5] | không phân biệt được | 0.000183 |
| N16-loss0: quic-conns → quic | t_setup_ms | 94.3 | 93.8 | -0.5 | -0.5% | 0.5% | [-2.1; 0.8] | không phân biệt được | 0.473 |
| N16-loss0: quic-conns → quic | goodput_data_mbit | 94.7 | 94.8 | 0.1 | 0.1% | 0.1% | [-0.1; 0.8] | không phân biệt được | 0.91 |
| N16-loss0: quic-conns → quic | cpu_s_per_gib_total | 68.66 | 42.69 | -25.97 | -37.8% | 37.8% | [-27.30; -22.58] | khác biệt: B tốt hơn | 0.000183 |
| N16-loss0: quic-conns → quic | chunk_wait_p95_ms | 7.3 | 19.7 | 12.4 | 170.2% | -170.2% | [10.0; 13.7] | khác biệt: B kém hơn | 0.000183 |
| N32-loss0: quic-conns → quic | t_total_ms | 2 032 | 1 958 | -73.5 | -3.6% | 3.6% | [-79.8; -67.2] | không phân biệt được | 0.000183 |
| N32-loss0: quic-conns → quic | t_setup_ms | 94.0 | 94.3 | 0.2 | 0.2% | -0.2% | [-0.7; 1.0] | không phân biệt được | 0.623 |
| N32-loss0: quic-conns → quic | goodput_data_mbit | 94.6 | 94.7 | 0.1 | 0.1% | 0.1% | [0.1; 0.3] | không phân biệt được | 0.000765 |
| N32-loss0: quic-conns → quic | cpu_s_per_gib_total | 74.82 | 43.41 | -31.41 | -42.0% | 42.0% | [-33.48; -27.68] | khác biệt: B tốt hơn | 0.000183 |
| N32-loss0: quic-conns → quic | chunk_wait_p95_ms | 7.5 | 19.7 | 12.3 | 164.3% | -164.3% | [5.9; 16.3] | khác biệt: B kém hơn | 0.000183 |
| N1-loss1: quic-conns → quic | t_total_ms | 4 774 | 5 088 | 313.8 | 6.6% | -6.6% | [-243.5; 1 102] | không phân biệt được | 0.273 |
| N1-loss1: quic-conns → quic | t_setup_ms | 93.7 | 94.6 | 0.9 | 0.9% | -0.9% | [-0.7; 1.9] | không phân biệt được | 0.345 |
| N1-loss1: quic-conns → quic | goodput_data_mbit | 36.7 | 34.2 | -2.5 | -6.7% | -6.7% | [-7.2; 1.8] | không phân biệt được | 0.273 |
| N1-loss1: quic-conns → quic | cpu_s_per_gib_total | 52.03 | 53.39 | 1.36 | 2.6% | -2.6% | [-0.92; 4.36] | không phân biệt được | 0.385 |
| N1-loss1: quic-conns → quic | chunk_wait_p95_ms | 18.0 | 18.4 | 0.4 | 2.1% | -2.1% | [-1.9; 2.1] | không phân biệt được | 0.85 |
| N2-loss1: quic-conns → quic | t_total_ms | 2 499 | 4 982 | 2 484 | 99.4% | -99.4% | [2 153; 3 143] | khác biệt: B kém hơn | 0.000183 |
| N2-loss1: quic-conns → quic | t_setup_ms | 94.6 | 95.1 | 0.5 | 0.6% | -0.6% | [-0.7; 2.0] | không phân biệt được | 0.307 |
| N2-loss1: quic-conns → quic | goodput_data_mbit | 72.9 | 35.1 | -37.7 | -51.8% | -51.8% | [-43.5; -31.8] | khác biệt: B kém hơn | 0.000183 |
| N2-loss1: quic-conns → quic | cpu_s_per_gib_total | 48.48 | 52.55 | 4.07 | 8.4% | -8.4% | [0.30; 10.16] | khác biệt: B kém hơn | 0.00911 |
| N2-loss1: quic-conns → quic | chunk_wait_p95_ms | 9.2 | 21.0 | 11.8 | 128.4% | -128.4% | [10.2; 13.3] | khác biệt: B kém hơn | 0.000183 |
| N4-loss1: quic-conns → quic | t_total_ms | 2 002 | 5 416 | 3 414 | 170.5% | -170.5% | [2 657; 4 133] | khác biệt: B kém hơn | 0.000183 |
| N4-loss1: quic-conns → quic | t_setup_ms | 94.3 | 93.7 | -0.6 | -0.6% | 0.6% | [-1.3; 0.2] | không phân biệt được | 0.14 |
| N4-loss1: quic-conns → quic | goodput_data_mbit | 93.5 | 32.1 | -61.4 | -65.7% | -65.7% | [-65.3; -54.9] | khác biệt: B kém hơn | 0.000183 |
| N4-loss1: quic-conns → quic | cpu_s_per_gib_total | 52.35 | 54.35 | 1.99 | 3.8% | -3.8% | [-1.73; 5.56] | không phân biệt được | 0.273 |
| N4-loss1: quic-conns → quic | chunk_wait_p95_ms | 7.0 | 22.7 | 15.7 | 223.4% | -223.4% | [14.6; 17.5] | khác biệt: B kém hơn | 0.000183 |
| N8-loss1: quic-conns → quic | t_total_ms | 2 006 | 5 548 | 3 542 | 176.6% | -176.6% | [2 615; 4 047] | khác biệt: B kém hơn | 0.000183 |
| N8-loss1: quic-conns → quic | t_setup_ms | 93.5 | 93.7 | 0.1 | 0.1% | -0.1% | [-0.7; 1.3] | không phân biệt được | 0.91 |
| N8-loss1: quic-conns → quic | goodput_data_mbit | 93.8 | 31.4 | -62.4 | -66.5% | -66.5% | [-64.9; -55.4] | khác biệt: B kém hơn | 0.000183 |
| N8-loss1: quic-conns → quic | cpu_s_per_gib_total | 57.99 | 54.87 | -3.12 | -5.4% | 5.4% | [-5.62; 0.81] | không phân biệt được | 0.064 |
| N8-loss1: quic-conns → quic | chunk_wait_p95_ms | 8.0 | 34.3 | 26.2 | 326.7% | -326.7% | [20.1; 33.4] | khác biệt: B kém hơn | 0.000183 |
| N16-loss1: quic-conns → quic | t_total_ms | 2 044 | 5 631 | 3 588 | 175.6% | -175.6% | [2 999; 4 136] | khác biệt: B kém hơn | 0.000183 |
| N16-loss1: quic-conns → quic | t_setup_ms | 93.7 | 94.5 | 0.8 | 0.9% | -0.9% | [-0.1; 2.0] | không phân biệt được | 0.121 |
| N16-loss1: quic-conns → quic | goodput_data_mbit | 92.4 | 30.8 | -61.6 | -66.6% | -66.6% | [-65.0; -57.2] | khác biệt: B kém hơn | 0.000183 |
| N16-loss1: quic-conns → quic | cpu_s_per_gib_total | 66.84 | 57.97 | -8.87 | -13.3% | 13.3% | [-12.56; -3.47] | khác biệt: B tốt hơn | 0.000246 |
| N16-loss1: quic-conns → quic | chunk_wait_p95_ms | 8.8 | 49.3 | 40.5 | 459.9% | -459.9% | [32.8; 48.1] | khác biệt: B kém hơn | 0.000183 |
| N32-loss1: quic-conns → quic | t_total_ms | 2 071 | 5 714 | 3 643 | 175.9% | -175.9% | [3 053; 3 858] | khác biệt: B kém hơn | 0.000183 |
| N32-loss1: quic-conns → quic | t_setup_ms | 93.9 | 93.9 | 0.0 | 0.0% | -0.0% | [-0.9; 1.3] | không phân biệt được | 0.521 |
| N32-loss1: quic-conns → quic | goodput_data_mbit | 92.8 | 30.4 | -62.4 | -67.3% | -67.3% | [-63.6; -57.6] | khác biệt: B kém hơn | 0.000183 |
| N32-loss1: quic-conns → quic | cpu_s_per_gib_total | 76.11 | 57.68 | -18.43 | -24.2% | 24.2% | [-21.10; -13.52] | khác biệt: B tốt hơn | 0.000183 |
| N32-loss1: quic-conns → quic | chunk_wait_p95_ms | 8.9 | 52.8 | 43.8 | 491.4% | -491.4% | [24.4; 57.9] | khác biệt: B kém hơn | 0.000183 |
| baseline: N1-loss1 → N4-loss1 | t_total_ms | 10 018 | 3 520 | -6 499 | -64.9% | 64.9% | [-7 361; -4 584] | khác biệt: B tốt hơn | 0.000183 |
| baseline: N1-loss1 → N4-loss1 | t_setup_ms | 134.0 | 134.0 | 0.0 | 0.0% | -0.0% | [-1.1; 0.7] | không phân biệt được | 0.571 |
| baseline: N1-loss1 → N4-loss1 | goodput_data_mbit | 17.1 | 51.0 | 33.9 | 197.7% | 197.7% | [28.0; 38.6] | khác biệt: B tốt hơn | 0.000183 |
| baseline: N1-loss1 → N4-loss1 | cpu_s_per_gib_total | 19.22 | 15.43 | -3.78 | -19.7% | 19.7% | [-5.95; -1.43] | khác biệt: B tốt hơn | 0.00101 |
| baseline: N1-loss1 → N4-loss1 | chunk_wait_p95_ms | 30.7 | 13.9 | -16.7 | -54.5% | 54.5% | [-18.7; -10.2] | khác biệt: B tốt hơn | 0.000183 |
| quic: N1-loss1 → N4-loss1 | t_total_ms | 5 088 | 5 416 | 328.2 | 6.5% | -6.5% | [-592.0; 1 225] | không phân biệt được | 0.385 |
| quic: N1-loss1 → N4-loss1 | t_setup_ms | 94.6 | 93.7 | -0.8 | -0.9% | 0.9% | [-1.8; 0.3] | không phân biệt được | 0.14 |
| quic: N1-loss1 → N4-loss1 | goodput_data_mbit | 34.2 | 32.1 | -2.2 | -6.3% | -6.3% | [-7.6; 4.4] | không phân biệt được | 0.385 |
| quic: N1-loss1 → N4-loss1 | cpu_s_per_gib_total | 53.39 | 54.35 | 0.96 | 1.8% | -1.8% | [-3.39; 4.72] | không phân biệt được | 0.85 |
| quic: N1-loss1 → N4-loss1 | chunk_wait_p95_ms | 18.4 | 22.7 | 4.3 | 23.5% | -23.5% | [2.4; 6.7] | khác biệt: B kém hơn | 0.00283 |
| quic-conns: N1-loss1 → N4-loss1 | t_total_ms | 4 774 | 2 002 | -2 772 | -58.1% | 58.1% | [-3 092; -2 475] | khác biệt: B tốt hơn | 0.000183 |
| quic-conns: N1-loss1 → N4-loss1 | t_setup_ms | 93.7 | 94.3 | 0.6 | 0.6% | -0.6% | [-0.7; 1.5] | không phân biệt được | 0.427 |
| quic-conns: N1-loss1 → N4-loss1 | goodput_data_mbit | 36.7 | 93.5 | 56.8 | 155.0% | 155.0% | [54.2; 59.3] | khác biệt: B tốt hơn | 0.000183 |
| quic-conns: N1-loss1 → N4-loss1 | cpu_s_per_gib_total | 52.03 | 52.35 | 0.33 | 0.6% | -0.6% | [-2.35; 2.41] | không phân biệt được | 0.97 |
| quic-conns: N1-loss1 → N4-loss1 | chunk_wait_p95_ms | 18.0 | 7.0 | -11.0 | -61.0% | 61.0% | [-12.4; -10.4] | khác biệt: B tốt hơn | 0.000183 |
| baseline: N1-loss0 → N4-loss0 | t_total_ms | 2 014 | 1 995 | -18.5 | -0.9% | 0.9% | [-19.4; 33.1] | không phân biệt được | 0.385 |
| baseline: N1-loss0 → N4-loss0 | t_setup_ms | 133.9 | 133.2 | -0.7 | -0.5% | 0.5% | [-1.7; 0.6] | không phân biệt được | 0.385 |
| baseline: N1-loss0 → N4-loss0 | goodput_data_mbit | 94.2 | 95.2 | 0.9 | 1.0% | 1.0% | [-1.6; 1.1] | không phân biệt được | 0.271 |
| baseline: N1-loss0 → N4-loss0 | cpu_s_per_gib_total | 10.52 | 13.61 | 3.08 | 29.3% | -29.3% | [2.38; 3.60] | khác biệt: B kém hơn | 0.000183 |
| baseline: N1-loss0 → N4-loss0 | chunk_wait_p95_ms | 3.6 | 3.8 | 0.1 | 3.2% | -3.2% | [-0.1; 0.4] | không phân biệt được | 0.212 |
| quic: N1-loss0 → N4-loss0 | t_total_ms | 1 957 | 1 956 | -1.5 | -0.1% | 0.1% | [-4.0; 0.4] | không phân biệt được | 0.0539 |
| quic: N1-loss0 → N4-loss0 | t_setup_ms | 94.0 | 94.2 | 0.3 | 0.3% | -0.3% | [-1.5; 1.4] | không phân biệt được | 0.791 |
| quic: N1-loss0 → N4-loss0 | goodput_data_mbit | 94.6 | 94.7 | 0.1 | 0.1% | 0.1% | [0.0; 0.1] | không phân biệt được | 0.000178 |
| quic: N1-loss0 → N4-loss0 | cpu_s_per_gib_total | 42.98 | 37.42 | -5.56 | -12.9% | 12.9% | [-7.39; -3.50] | khác biệt: B tốt hơn | 0.000183 |
| quic: N1-loss0 → N4-loss0 | chunk_wait_p95_ms | 3.5 | 6.8 | 3.4 | 96.4% | -96.4% | [2.7; 3.8] | khác biệt: B kém hơn | 0.000183 |
| quic-conns: N1-loss0 → N4-loss0 | t_total_ms | 1 971 | 1 964 | -7.0 | -0.4% | 0.4% | [-8.5; -4.5] | không phân biệt được | 0.00283 |
| quic-conns: N1-loss0 → N4-loss0 | t_setup_ms | 94.0 | 93.4 | -0.6 | -0.6% | 0.6% | [-1.5; 0.6] | không phân biệt được | 0.273 |
| quic-conns: N1-loss0 → N4-loss0 | goodput_data_mbit | 94.6 | 95.1 | 0.5 | 0.6% | 0.6% | [0.3; 0.6] | không phân biệt được | 0.000181 |
| quic-conns: N1-loss0 → N4-loss0 | cpu_s_per_gib_total | 43.90 | 52.33 | 8.43 | 19.2% | -19.2% | [5.58; 11.23] | khác biệt: B kém hơn | 0.000183 |
| quic-conns: N1-loss0 → N4-loss0 | chunk_wait_p95_ms | 3.5 | 6.3 | 2.8 | 78.3% | -78.3% | [2.5; 2.9] | khác biệt: B kém hơn | 0.000183 |

## Kiểm tra mô phỏng mạng trước khi đo

| Batch / điểm | RTT danh định | RTT đo (min ping) | sai số | delay/chặng | iperf3 TCP (Mbit/s) | UDP mất (iperf3) | netem rơi |
|---|---|---|---|---|---|---|---|
| 20261214-160054 / N8-loss0 | 20.0 | 20.135 | 0.67% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261214-160054 / N16-loss0 | 20.0 | 20.149 | 0.75% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261214-160054 / N32-loss1 | 20.0 | 20.119 | 0.59% | 5.0000 | 31.5 | 1.05% | 1.05% |
| 20261214-160054 / N32-loss0 | 20.0 | 20.103 | 0.52% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261214-160054 / N2-loss1 | 20.0 | 20.129 | 0.65% | 5.0000 | 19.9 | 1.01% | 1.01% |
| 20261214-160054 / N4-loss0 | 20.0 | 20.119 | 0.59% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261214-160054 / N1-loss0 | 20.0 | 20.103 | 0.52% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261214-160054 / N2-loss0 | 20.0 | 20.118 | 0.59% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261214-160054 / N4-loss1 | 20.0 | 20.130 | 0.65% | 5.0000 | 27.3 | 0.96% | 0.96% |
| 20261214-160054 / N8-loss1 | 20.0 | 20.119 | 0.59% | 5.0000 | 23.4 | 0.97% | 0.97% |
| 20261214-160054 / N1-loss1 | 20.0 | 20.109 | 0.55% | 5.0000 | 35.6 | 0.88% | 0.88% |
| 20261214-160054 / N16-loss1 | 20.0 | 20.119 | 0.59% | 5.0000 | 28.0 | 1.03% | 1.03% |

