# E5 — Parallelism: TCP N connections vs QUIC 1 connection x N streams vs QUIC N connections x 1 stream

*Sinh tự động bởi `benchmark/analysis/analyze.py` lúc 2026-12-14T10:22:01+00:00 từ batch 20261214-094639. Không sửa tay: chạy lại `make analyze`.*

Trung vị kèm khoảng tin cậy 95% bootstrap của trung vị (10 000 lần lấy mẫu lại). Lượt khởi động và lượt đo CPU profile không tính. Lượt lỗi được đếm nhưng không vào thống kê.

**Ghi chú cấu hình**

- croc v11 opens at most min(relay ports - 1, 8) data channels, so its branch stops at N=8.
- Scope: 20 MiB instead of 100 MiB, for the same reason as E3 (N=1 at 1% loss).
- Chunk wait time (H4): the receiver records every chunk completion (benchtiming series chunk-done); the gaps between consecutive completions give per-run P50/P95/max, and keep_series stores each run's series (gzip, deltas) under the batch's series/ directory.

## Từng ô (điểm × hệ thống)

| Điểm | Hệ thống | thành công/đo | Tổng (ms) | CI95 | CV | Setup T0→T3 (ms) | CI95 | Goodput dữ liệu (Mbit/s) | CI95 | CPU tổng (CPU-s/GiB) | RSS nhận (MiB) | chờ chunk P95 (ms) |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| N1-loss0 | baseline | 10/10 | 2 048 | [2 040; 2 140] | 25.9% | 138.4 | [135.5; 145.7] | 93.6 | [89.3; 93.7] | 14.26 | 30.2 | 3.77 |
| N1-loss0 | quic | 10/10 | 1 982 | [1 980; 1 989] | 0.2% | 97.0 | [94.1; 101.5] | 94.3 | [94.2; 94.3] | 65.74 | 30.2 | 3.65 |
| N1-loss0 | quic-conns | 10/10 | 2 004 | [1 995; 2 012] | 0.6% | 95.5 | [93.9; 99.0] | 94.1 | [93.7; 94.2] | 77.47 | 30.3 | 3.78 |
| N2-loss0 | baseline | 10/10 | 2 035 | [2 027; 2 040] | 0.4% | 137.6 | [135.3; 144.2] | 94.4 | [94.1; 94.4] | 17.08 | 30.2 | 3.79 |
| N2-loss0 | quic | 10/10 | 1 982 | [1 976; 2 014] | 2.5% | 94.7 | [93.0; 101.4] | 94.3 | [93.7; 94.4] | 53.73 | 30.2 | 5.44 |
| N2-loss0 | quic-conns | 10/10 | 1 991 | [1 984; 2 191] | 8.3% | 95.8 | [94.2; 101.0] | 94.6 | [86.3; 94.6] | 76.42 | 30.2 | 5.18 |
| N4-loss0 | baseline | 10/10 | 2 027 | [2 019; 2 049] | 5.3% | 137.7 | [136.4; 144.9] | 94.8 | [94.0; 94.8] | 19.68 | 30.2 | 4.21 |
| N4-loss0 | quic | 10/10 | 1 981 | [1 976; 2 002] | 2.4% | 95.5 | [93.8; 97.1] | 94.3 | [93.9; 94.3] | 48.04 | 30.2 | 6.76 |
| N4-loss0 | quic-conns | 10/10 | 1 987 | [1 984; 1 993] | 0.3% | 96.0 | [94.4; 98.7] | 94.8 | [94.7; 94.8] | 82.81 | 30.2 | 6.52 |
| N8-loss0 | baseline | 10/10 | 2 023 | [2 013; 2 052] | 41.0% | 139.4 | [135.9; 145.0] | 95.1 | [93.7; 95.2] | 23.13 | 30.2 | 4.78 |
| N8-loss0 | quic | 10/10 | 1 980 | [1 974; 1 991] | 0.5% | 95.0 | [94.0; 102.1] | 94.4 | [94.3; 94.4] | 57.86 | 30.2 | 9.00 |
| N8-loss0 | quic-conns | 10/10 | 1 988 | [1 985; 2 005] | 0.5% | 96.4 | [94.2; 99.7] | 94.6 | [94.2; 94.7] | 104.55 | 30.2 | 6.94 |
| N16-loss0 | quic | 10/10 | 1 985 | [1 981; 2 010] | 1.1% | 94.9 | [92.2; 100.7] | 94.3 | [93.1; 94.4] | 65.35 | 30.2 | 17.82 |
| N16-loss0 | quic-conns | 10/10 | 2 001 | [1 995; 2 013] | 0.6% | 95.9 | [94.4; 97.1] | 94.2 | [93.6; 94.5] | 109.40 | 30.2 | 7.35 |
| N32-loss0 | quic | 10/10 | 1 983 | [1 979; 2 003] | 1.4% | 95.1 | [93.3; 102.8] | 94.3 | [94.2; 94.4] | 70.25 | 30.2 | 18.46 |
| N32-loss0 | quic-conns | 10/10 | 2 033 | [2 024; 2 169] | 9.2% | 95.3 | [94.0; 98.0] | 93.1 | [88.7; 93.6] | 112.88 | 30.2 | 7.88 |
| N1-loss1 | baseline | 10/10 | 10 561 | [8 845; 11 422] | 15.2% | 140.1 | [137.4; 142.2] | 16.3 | [15.1; 19.5] | 32.49 | 30.2 | 31.04 |
| N1-loss1 | quic | 10/10 | 5 394 | [4 895; 6 141] | 11.7% | 94.0 | [92.5; 95.8] | 32.3 | [28.2; 35.9] | 74.91 | 30.2 | 19.13 |
| N1-loss1 | quic-conns | 10/10 | 5 095 | [4 793; 5 690] | 13.8% | 98.6 | [96.9; 100.8] | 34.7 | [30.9; 39.0] | 84.49 | 30.2 | 18.36 |
| N2-loss1 | baseline | 10/10 | 5 832 | [4 653; 7 039] | 19.9% | 138.1 | [135.7; 146.4] | 30.1 | [25.3; 38.2] | 25.48 | 30.3 | 20.46 |
| N2-loss1 | quic | 10/10 | 4 809 | [4 253; 5 264] | 16.9% | 95.7 | [93.1; 100.6] | 36.4 | [33.3; 41.4] | 72.60 | 30.2 | 20.34 |
| N2-loss1 | quic-conns | 10/10 | 2 497 | [2 296; 2 822] | 10.5% | 95.5 | [92.9; 99.7] | 74.0 | [64.3; 80.5] | 77.34 | 30.2 | 8.72 |
| N4-loss1 | baseline | 10/10 | 3 350 | [3 202; 3 793] | 13.2% | 139.8 | [135.0; 142.0] | 54.4 | [48.5; 57.0] | 21.62 | 30.2 | 12.55 |
| N4-loss1 | quic | 10/10 | 5 860 | [5 021; 6 239] | 17.2% | 94.5 | [92.4; 99.0] | 29.6 | [27.8; 36.4] | 77.56 | 30.2 | 23.40 |
| N4-loss1 | quic-conns | 10/10 | 2 028 | [2 019; 2 088] | 2.8% | 96.7 | [93.0; 105.5] | 92.6 | [90.7; 93.1] | 82.40 | 30.2 | 7.23 |
| N8-loss1 | baseline | 10/10 | 2 514 | [2 360; 2 801] | 14.3% | 138.2 | [136.3; 143.6] | 75.8 | [69.5; 79.1] | 22.57 | 30.2 | 10.07 |
| N8-loss1 | quic | 10/10 | 4 890 | [4 717; 5 842] | 15.6% | 95.8 | [94.8; 103.0] | 35.9 | [29.8; 37.0] | 74.77 | 30.2 | 34.18 |
| N8-loss1 | quic-conns | 10/10 | 2 113 | [2 043; 2 186] | 4.8% | 96.6 | [95.2; 99.6] | 91.8 | [88.3; 93.0] | 96.53 | 30.2 | 8.34 |
| N16-loss1 | quic | 10/10 | 5 752 | [5 223; 6 311] | 13.5% | 96.3 | [93.0; 100.4] | 30.3 | [27.5; 33.4] | 86.71 | 30.2 | 46.61 |
| N16-loss1 | quic-conns | 10/10 | 2 070 | [2 042; 2 157] | 3.2% | 94.4 | [93.2; 103.1] | 92.5 | [90.7; 93.3] | 108.95 | 30.2 | 8.50 |
| N32-loss1 | quic | 10/10 | 5 791 | [5 381; 6 439] | 8.5% | 96.1 | [94.1; 101.5] | 30.0 | [27.1; 32.5] | 77.78 | 30.2 | 54.05 |
| N32-loss1 | quic-conns | 10/10 | 2 135 | [2 056; 2 271] | 7.9% | 95.2 | [94.0; 108.2] | 91.6 | [88.0; 93.0] | 118.07 | 30.2 | 9.10 |

## So sánh A → B

Δ = trung vị B − trung vị A; "lợi ích của B" theo quy ước của đặc tả (dương là B tốt hơn: Δt = (tA − tB)/tA với thời gian, Δg = (gB − gA)/gA với goodput). CI95 của Δ bằng bootstrap độc lập từng nhóm. "Khác biệt" khi CI loại trừ 0 và |Δ| ≥ 5% trung vị A. p Mann–Whitney chỉ để tham khảo.

| So sánh | Chỉ số | A | B | Δ = B − A | Δ% | lợi ích của B | CI95 của Δ | Kết luận | p (MW) |
|---|---|---|---|---|---|---|---|---|---|
| N1-loss0: baseline → quic | t_total_ms | 2 048 | 1 982 | -65.6 | -3.2% | 3.2% | [-157.8; -54.7] | không phân biệt được | 0.000183 |
| N1-loss0: baseline → quic | t_setup_ms | 138.4 | 97.0 | -41.5 | -30.0% | 30.0% | [-49.1; -36.1] | khác biệt: B tốt hơn | 0.000183 |
| N1-loss0: baseline → quic | goodput_data_mbit | 93.6 | 94.3 | 0.7 | 0.7% | 0.7% | [0.5; 4.9] | không phân biệt được | 0.000182 |
| N1-loss0: baseline → quic | cpu_s_per_gib_total | 14.26 | 65.74 | 51.47 | 360.9% | -360.9% | [46.71; 56.40] | khác biệt: B kém hơn | 0.000183 |
| N1-loss0: baseline → quic | chunk_wait_p95_ms | 3.8 | 3.7 | -0.1 | -3.0% | 3.0% | [-0.3; 0.0] | không phân biệt được | 0.064 |
| N2-loss0: baseline → quic | t_total_ms | 2 035 | 1 982 | -52.8 | -2.6% | 2.6% | [-61.5; -21.7] | không phân biệt được | 0.0211 |
| N2-loss0: baseline → quic | t_setup_ms | 137.6 | 94.7 | -42.9 | -31.2% | 31.2% | [-49.8; -36.0] | khác biệt: B tốt hơn | 0.000183 |
| N2-loss0: baseline → quic | goodput_data_mbit | 94.4 | 94.3 | -0.1 | -0.1% | -0.1% | [-0.7; 0.2] | không phân biệt được | 0.186 |
| N2-loss0: baseline → quic | cpu_s_per_gib_total | 17.08 | 53.73 | 36.65 | 214.6% | -214.6% | [27.73; 44.02] | khác biệt: B kém hơn | 0.000183 |
| N2-loss0: baseline → quic | chunk_wait_p95_ms | 3.8 | 5.4 | 1.6 | 43.4% | -43.4% | [1.5; 1.8] | khác biệt: B kém hơn | 0.000183 |
| N4-loss0: baseline → quic | t_total_ms | 2 027 | 1 981 | -46.1 | -2.3% | 2.3% | [-68.6; -22.9] | không phân biệt được | 0.0022 |
| N4-loss0: baseline → quic | t_setup_ms | 137.7 | 95.5 | -42.2 | -30.7% | 30.7% | [-50.5; -40.7] | khác biệt: B tốt hơn | 0.000183 |
| N4-loss0: baseline → quic | goodput_data_mbit | 94.8 | 94.3 | -0.5 | -0.5% | -0.5% | [-0.9; 0.2] | không phân biệt được | 0.0173 |
| N4-loss0: baseline → quic | cpu_s_per_gib_total | 19.68 | 48.04 | 28.35 | 144.0% | -144.0% | [23.13; 33.04] | khác biệt: B kém hơn | 0.000183 |
| N4-loss0: baseline → quic | chunk_wait_p95_ms | 4.2 | 6.8 | 2.6 | 60.7% | -60.7% | [2.2; 3.0] | khác biệt: B kém hơn | 0.00171 |
| N8-loss0: baseline → quic | t_total_ms | 2 023 | 1 980 | -42.5 | -2.1% | 2.1% | [-68.9; -29.0] | không phân biệt được | 0.000183 |
| N8-loss0: baseline → quic | t_setup_ms | 139.4 | 95.0 | -44.4 | -31.9% | 31.9% | [-47.5; -37.3] | khác biệt: B tốt hơn | 0.000183 |
| N8-loss0: baseline → quic | goodput_data_mbit | 95.1 | 94.4 | -0.8 | -0.8% | -0.8% | [-0.8; 0.7] | không phân biệt được | 0.0257 |
| N8-loss0: baseline → quic | cpu_s_per_gib_total | 23.13 | 57.86 | 34.73 | 150.1% | -150.1% | [24.65; 40.77] | khác biệt: B kém hơn | 0.000183 |
| N8-loss0: baseline → quic | chunk_wait_p95_ms | 4.8 | 9.0 | 4.2 | 88.2% | -88.2% | [3.7; 6.3] | khác biệt: B kém hơn | 0.000183 |
| N1-loss1: baseline → quic | t_total_ms | 10 561 | 5 394 | -5 167 | -48.9% | 48.9% | [-6 173; -3 301] | khác biệt: B tốt hơn | 0.000183 |
| N1-loss1: baseline → quic | t_setup_ms | 140.1 | 94.0 | -46.1 | -32.9% | 32.9% | [-48.7; -42.9] | khác biệt: B tốt hơn | 0.000183 |
| N1-loss1: baseline → quic | goodput_data_mbit | 16.3 | 32.3 | 16.0 | 98.2% | 98.2% | [11.1; 19.8] | khác biệt: B tốt hơn | 0.000183 |
| N1-loss1: baseline → quic | cpu_s_per_gib_total | 32.49 | 74.91 | 42.41 | 130.5% | -130.5% | [37.11; 51.56] | khác biệt: B kém hơn | 0.000183 |
| N1-loss1: baseline → quic | chunk_wait_p95_ms | 31.0 | 19.1 | -11.9 | -38.4% | 38.4% | [-14.2; -9.9] | khác biệt: B tốt hơn | 0.000183 |
| N2-loss1: baseline → quic | t_total_ms | 5 832 | 4 809 | -1 023 | -17.5% | 17.5% | [-2 316; 155.5] | không phân biệt được | 0.0376 |
| N2-loss1: baseline → quic | t_setup_ms | 138.1 | 95.7 | -42.4 | -30.7% | 30.7% | [-51.0; -36.7] | khác biệt: B tốt hơn | 0.00131 |
| N2-loss1: baseline → quic | goodput_data_mbit | 30.1 | 36.4 | 6.3 | 20.8% | 20.8% | [-1.9; 13.0] | không phân biệt được | 0.0539 |
| N2-loss1: baseline → quic | cpu_s_per_gib_total | 25.48 | 72.60 | 47.12 | 184.9% | -184.9% | [40.76; 64.12] | khác biệt: B kém hơn | 0.000183 |
| N2-loss1: baseline → quic | chunk_wait_p95_ms | 20.5 | 20.3 | -0.1 | -0.6% | 0.6% | [-1.8; 1.2] | không phân biệt được | 0.678 |
| N4-loss1: baseline → quic | t_total_ms | 3 350 | 5 860 | 2 510 | 74.9% | -74.9% | [1 340; 2 889] | khác biệt: B kém hơn | 0.00044 |
| N4-loss1: baseline → quic | t_setup_ms | 139.8 | 94.5 | -45.3 | -32.4% | 32.4% | [-48.2; -39.5] | khác biệt: B tốt hơn | 0.000183 |
| N4-loss1: baseline → quic | goodput_data_mbit | 54.4 | 29.6 | -24.8 | -45.5% | -45.5% | [-27.7; -15.8] | khác biệt: B kém hơn | 0.00033 |
| N4-loss1: baseline → quic | cpu_s_per_gib_total | 21.62 | 77.56 | 55.94 | 258.7% | -258.7% | [45.60; 63.96] | khác biệt: B kém hơn | 0.000183 |
| N4-loss1: baseline → quic | chunk_wait_p95_ms | 12.5 | 23.4 | 10.8 | 86.4% | -86.4% | [7.2; 19.3] | khác biệt: B kém hơn | 0.000246 |
| N8-loss1: baseline → quic | t_total_ms | 2 514 | 4 890 | 2 375 | 94.5% | -94.5% | [2 062; 3 345] | khác biệt: B kém hơn | 0.000183 |
| N8-loss1: baseline → quic | t_setup_ms | 138.2 | 95.8 | -42.3 | -30.6% | 30.6% | [-47.4; -35.4] | khác biệt: B tốt hơn | 0.000183 |
| N8-loss1: baseline → quic | goodput_data_mbit | 75.8 | 35.9 | -40.0 | -52.7% | -52.7% | [-46.8; -34.0] | khác biệt: B kém hơn | 0.000183 |
| N8-loss1: baseline → quic | cpu_s_per_gib_total | 22.57 | 74.77 | 52.20 | 231.2% | -231.2% | [46.27; 61.99] | khác biệt: B kém hơn | 0.000183 |
| N8-loss1: baseline → quic | chunk_wait_p95_ms | 10.1 | 34.2 | 24.1 | 239.6% | -239.6% | [21.8; 29.9] | khác biệt: B kém hơn | 0.000183 |
| N1-loss0: baseline → quic-conns | t_total_ms | 2 048 | 2 004 | -44.0 | -2.1% | 2.1% | [-135.7; -32.2] | không phân biệt được | 0.000246 |
| N1-loss0: baseline → quic-conns | t_setup_ms | 138.4 | 95.5 | -43.0 | -31.0% | 31.0% | [-50.3; -38.6] | khác biệt: B tốt hơn | 0.000183 |
| N1-loss0: baseline → quic-conns | goodput_data_mbit | 93.6 | 94.1 | 0.5 | 0.6% | 0.6% | [0.2; 4.6] | không phân biệt được | 0.00908 |
| N1-loss0: baseline → quic-conns | cpu_s_per_gib_total | 14.26 | 77.47 | 63.20 | 443.1% | -443.1% | [53.83; 70.84] | khác biệt: B kém hơn | 0.000183 |
| N1-loss0: baseline → quic-conns | chunk_wait_p95_ms | 3.8 | 3.8 | 0.0 | 0.4% | -0.4% | [-0.1; 0.1] | không phân biệt được | 0.521 |
| N2-loss0: baseline → quic-conns | t_total_ms | 2 035 | 1 991 | -43.6 | -2.1% | 2.1% | [-53.7; 156.2] | không phân biệt được | 0.0257 |
| N2-loss0: baseline → quic-conns | t_setup_ms | 137.6 | 95.8 | -41.8 | -30.4% | 30.4% | [-48.7; -36.5] | khác biệt: B tốt hơn | 0.000183 |
| N2-loss0: baseline → quic-conns | goodput_data_mbit | 94.4 | 94.6 | 0.2 | 0.2% | 0.2% | [-8.0; 0.5] | không phân biệt được | 0.089 |
| N2-loss0: baseline → quic-conns | cpu_s_per_gib_total | 17.08 | 76.42 | 59.34 | 347.3% | -347.3% | [54.15; 69.30] | khác biệt: B kém hơn | 0.000183 |
| N2-loss0: baseline → quic-conns | chunk_wait_p95_ms | 3.8 | 5.2 | 1.4 | 36.6% | -36.6% | [1.2; 2.8] | khác biệt: B kém hơn | 0.000183 |
| N4-loss0: baseline → quic-conns | t_total_ms | 2 027 | 1 987 | -39.8 | -2.0% | 2.0% | [-62.4; -27.4] | không phân biệt được | 0.000183 |
| N4-loss0: baseline → quic-conns | t_setup_ms | 137.7 | 96.0 | -41.7 | -30.3% | 30.3% | [-49.8; -38.8] | khác biệt: B tốt hơn | 0.000183 |
| N4-loss0: baseline → quic-conns | goodput_data_mbit | 94.8 | 94.8 | 0.0 | 0.0% | 0.0% | [-0.1; 0.7] | không phân biệt được | 0.427 |
| N4-loss0: baseline → quic-conns | cpu_s_per_gib_total | 19.68 | 82.81 | 63.12 | 320.7% | -320.7% | [56.72; 78.86] | khác biệt: B kém hơn | 0.000183 |
| N4-loss0: baseline → quic-conns | chunk_wait_p95_ms | 4.2 | 6.5 | 2.3 | 55.0% | -55.0% | [2.0; 2.5] | khác biệt: B kém hơn | 0.00283 |
| N8-loss0: baseline → quic-conns | t_total_ms | 2 023 | 1 988 | -34.7 | -1.7% | 1.7% | [-59.1; -12.5] | không phân biệt được | 0.000246 |
| N8-loss0: baseline → quic-conns | t_setup_ms | 139.4 | 96.4 | -43.0 | -30.8% | 30.8% | [-48.3; -39.1] | khác biệt: B tốt hơn | 0.000183 |
| N8-loss0: baseline → quic-conns | goodput_data_mbit | 95.1 | 94.6 | -0.5 | -0.5% | -0.5% | [-0.9; 0.9] | không phân biệt được | 0.0257 |
| N8-loss0: baseline → quic-conns | cpu_s_per_gib_total | 23.13 | 104.55 | 81.42 | 352.0% | -352.0% | [71.61; 86.52] | khác biệt: B kém hơn | 0.000183 |
| N8-loss0: baseline → quic-conns | chunk_wait_p95_ms | 4.8 | 6.9 | 2.2 | 45.1% | -45.1% | [2.0; 2.6] | khác biệt: B kém hơn | 0.000183 |
| N1-loss1: baseline → quic-conns | t_total_ms | 10 561 | 5 095 | -5 467 | -51.8% | 51.8% | [-6 348; -3 597] | khác biệt: B tốt hơn | 0.000183 |
| N1-loss1: baseline → quic-conns | t_setup_ms | 140.1 | 98.6 | -41.6 | -29.7% | 29.7% | [-44.1; -38.2] | khác biệt: B tốt hơn | 0.000183 |
| N1-loss1: baseline → quic-conns | goodput_data_mbit | 16.3 | 34.7 | 18.3 | 112.5% | 112.5% | [13.8; 23.1] | khác biệt: B tốt hơn | 0.000183 |
| N1-loss1: baseline → quic-conns | cpu_s_per_gib_total | 32.49 | 84.49 | 52.00 | 160.0% | -160.0% | [40.09; 57.21] | khác biệt: B kém hơn | 0.000183 |
| N1-loss1: baseline → quic-conns | chunk_wait_p95_ms | 31.0 | 18.4 | -12.7 | -40.9% | 40.9% | [-14.7; -10.6] | khác biệt: B tốt hơn | 0.000183 |
| N2-loss1: baseline → quic-conns | t_total_ms | 5 832 | 2 497 | -3 335 | -57.2% | 57.2% | [-4 542; -2 156] | khác biệt: B tốt hơn | 0.000183 |
| N2-loss1: baseline → quic-conns | t_setup_ms | 138.1 | 95.5 | -42.6 | -30.8% | 30.8% | [-51.9; -38.4] | khác biệt: B tốt hơn | 0.000183 |
| N2-loss1: baseline → quic-conns | goodput_data_mbit | 30.1 | 74.0 | 43.9 | 145.7% | 145.7% | [32.1; 52.5] | khác biệt: B tốt hơn | 0.000183 |
| N2-loss1: baseline → quic-conns | cpu_s_per_gib_total | 25.48 | 77.34 | 51.86 | 203.5% | -203.5% | [46.53; 59.19] | khác biệt: B kém hơn | 0.000183 |
| N2-loss1: baseline → quic-conns | chunk_wait_p95_ms | 20.5 | 8.7 | -11.7 | -57.4% | 57.4% | [-13.5; -10.5] | khác biệt: B tốt hơn | 0.000183 |
| N4-loss1: baseline → quic-conns | t_total_ms | 3 350 | 2 028 | -1 322 | -39.5% | 39.5% | [-1 918; -1 150] | khác biệt: B tốt hơn | 0.000183 |
| N4-loss1: baseline → quic-conns | t_setup_ms | 139.8 | 96.7 | -43.1 | -30.8% | 30.8% | [-47.5; -33.1] | khác biệt: B tốt hơn | 0.000183 |
| N4-loss1: baseline → quic-conns | goodput_data_mbit | 54.4 | 92.6 | 38.2 | 70.3% | 70.3% | [34.9; 44.3] | khác biệt: B tốt hơn | 0.000183 |
| N4-loss1: baseline → quic-conns | cpu_s_per_gib_total | 21.62 | 82.40 | 60.78 | 281.1% | -281.1% | [48.66; 76.34] | khác biệt: B kém hơn | 0.000183 |
| N4-loss1: baseline → quic-conns | chunk_wait_p95_ms | 12.5 | 7.2 | -5.3 | -42.4% | 42.4% | [-8.5; -4.3] | khác biệt: B tốt hơn | 0.000183 |
| N8-loss1: baseline → quic-conns | t_total_ms | 2 514 | 2 113 | -401.4 | -16.0% | 16.0% | [-694.2; -228.4] | khác biệt: B tốt hơn | 0.000769 |
| N8-loss1: baseline → quic-conns | t_setup_ms | 138.2 | 96.6 | -41.5 | -30.1% | 30.1% | [-46.1; -38.1] | khác biệt: B tốt hơn | 0.000183 |
| N8-loss1: baseline → quic-conns | goodput_data_mbit | 75.8 | 91.8 | 15.9 | 21.0% | 21.0% | [10.5; 22.0] | khác biệt: B tốt hơn | 0.000583 |
| N8-loss1: baseline → quic-conns | cpu_s_per_gib_total | 22.57 | 96.53 | 73.95 | 327.6% | -327.6% | [68.01; 86.37] | khác biệt: B kém hơn | 0.000183 |
| N8-loss1: baseline → quic-conns | chunk_wait_p95_ms | 10.1 | 8.3 | -1.7 | -17.1% | 17.1% | [-2.5; -1.0] | khác biệt: B tốt hơn | 0.00361 |
| N1-loss0: quic-conns → quic | t_total_ms | 2 004 | 1 982 | -21.6 | -1.1% | 1.1% | [-29.4; -9.6] | không phân biệt được | 0.000183 |
| N1-loss0: quic-conns → quic | t_setup_ms | 95.5 | 97.0 | 1.5 | 1.6% | -1.6% | [-3.1; 6.0] | không phân biệt được | 0.473 |
| N1-loss0: quic-conns → quic | goodput_data_mbit | 94.1 | 94.3 | 0.1 | 0.1% | 0.1% | [0.0; 0.5] | không phân biệt được | 0.000583 |
| N1-loss0: quic-conns → quic | cpu_s_per_gib_total | 77.47 | 65.74 | -11.73 | -15.1% | 15.1% | [-19.90; -1.02] | khác biệt: B tốt hơn | 0.0312 |
| N1-loss0: quic-conns → quic | chunk_wait_p95_ms | 3.8 | 3.7 | -0.1 | -3.3% | 3.3% | [-0.3; 0.1] | không phân biệt được | 0.186 |
| N2-loss0: quic-conns → quic | t_total_ms | 1 991 | 1 982 | -9.2 | -0.5% | 0.5% | [-205.8; 19.5] | không phân biệt được | 0.186 |
| N2-loss0: quic-conns → quic | t_setup_ms | 95.8 | 94.7 | -1.1 | -1.2% | 1.2% | [-6.3; 6.0] | không phân biệt được | 0.427 |
| N2-loss0: quic-conns → quic | goodput_data_mbit | 94.6 | 94.3 | -0.3 | -0.3% | -0.3% | [-0.9; 8.0] | không phân biệt được | 0.089 |
| N2-loss0: quic-conns → quic | cpu_s_per_gib_total | 76.42 | 53.73 | -22.68 | -29.7% | 29.7% | [-34.91; -14.40] | khác biệt: B tốt hơn | 0.000583 |
| N2-loss0: quic-conns → quic | chunk_wait_p95_ms | 5.2 | 5.4 | 0.3 | 5.0% | -5.0% | [-1.1; 0.4] | không phân biệt được | 0.0312 |
| N4-loss0: quic-conns → quic | t_total_ms | 1 987 | 1 981 | -6.3 | -0.3% | 0.3% | [-15.6; 14.8] | không phân biệt được | 0.307 |
| N4-loss0: quic-conns → quic | t_setup_ms | 96.0 | 95.5 | -0.6 | -0.6% | 0.6% | [-4.2; 1.5] | không phân biệt được | 0.345 |
| N4-loss0: quic-conns → quic | goodput_data_mbit | 94.8 | 94.3 | -0.5 | -0.5% | -0.5% | [-0.9; -0.4] | không phân biệt được | 0.000183 |
| N4-loss0: quic-conns → quic | cpu_s_per_gib_total | 82.81 | 48.04 | -34.77 | -42.0% | 42.0% | [-50.51; -28.27] | khác biệt: B tốt hơn | 0.000183 |
| N4-loss0: quic-conns → quic | chunk_wait_p95_ms | 6.5 | 6.8 | 0.2 | 3.7% | -3.7% | [0.0; 0.7] | không phân biệt được | 0.0257 |
| N8-loss0: quic-conns → quic | t_total_ms | 1 988 | 1 980 | -7.8 | -0.4% | 0.4% | [-27.0; 0.1] | không phân biệt được | 0.0113 |
| N8-loss0: quic-conns → quic | t_setup_ms | 96.4 | 95.0 | -1.4 | -1.5% | 1.5% | [-3.9; 5.3] | không phân biệt được | 0.97 |
| N8-loss0: quic-conns → quic | goodput_data_mbit | 94.6 | 94.4 | -0.3 | -0.3% | -0.3% | [-0.3; 0.2] | không phân biệt được | 0.0257 |
| N8-loss0: quic-conns → quic | cpu_s_per_gib_total | 104.55 | 57.86 | -46.68 | -44.7% | 44.7% | [-57.03; -36.28] | khác biệt: B tốt hơn | 0.000183 |
| N8-loss0: quic-conns → quic | chunk_wait_p95_ms | 6.9 | 9.0 | 2.1 | 29.6% | -29.6% | [1.5; 4.1] | khác biệt: B kém hơn | 0.000183 |
| N16-loss0: quic-conns → quic | t_total_ms | 2 001 | 1 985 | -16.3 | -0.8% | 0.8% | [-25.0; 5.0] | không phân biệt được | 0.064 |
| N16-loss0: quic-conns → quic | t_setup_ms | 95.9 | 94.9 | -1.0 | -1.0% | 1.0% | [-3.9; 5.5] | không phân biệt được | 0.678 |
| N16-loss0: quic-conns → quic | goodput_data_mbit | 94.2 | 94.3 | 0.1 | 0.1% | 0.1% | [-1.0; 0.7] | không phân biệt được | 0.734 |
| N16-loss0: quic-conns → quic | cpu_s_per_gib_total | 109.40 | 65.35 | -44.06 | -40.3% | 40.3% | [-55.75; -33.62] | khác biệt: B tốt hơn | 0.000183 |
| N16-loss0: quic-conns → quic | chunk_wait_p95_ms | 7.4 | 17.8 | 10.5 | 142.4% | -142.4% | [9.3; 13.5] | khác biệt: B kém hơn | 0.000183 |
| N32-loss0: quic-conns → quic | t_total_ms | 2 033 | 1 983 | -50.7 | -2.5% | 2.5% | [-187.6; -31.1] | không phân biệt được | 0.00131 |
| N32-loss0: quic-conns → quic | t_setup_ms | 95.3 | 95.1 | -0.1 | -0.1% | 0.1% | [-3.0; 8.2] | không phân biệt được | 0.91 |
| N32-loss0: quic-conns → quic | goodput_data_mbit | 93.1 | 94.3 | 1.2 | 1.3% | 1.3% | [0.7; 5.6] | không phân biệt được | 0.00283 |
| N32-loss0: quic-conns → quic | cpu_s_per_gib_total | 112.88 | 70.25 | -42.62 | -37.8% | 37.8% | [-64.05; -33.47] | khác biệt: B tốt hơn | 0.000183 |
| N32-loss0: quic-conns → quic | chunk_wait_p95_ms | 7.9 | 18.5 | 10.6 | 134.3% | -134.3% | [5.2; 17.0] | khác biệt: B kém hơn | 0.00283 |
| N1-loss1: quic-conns → quic | t_total_ms | 5 095 | 5 394 | 299.9 | 5.9% | -5.9% | [-377.9; 1 062] | không phân biệt được | 0.571 |
| N1-loss1: quic-conns → quic | t_setup_ms | 98.6 | 94.0 | -4.5 | -4.6% | 4.6% | [-7.2; -2.0] | không phân biệt được | 0.0113 |
| N1-loss1: quic-conns → quic | goodput_data_mbit | 34.7 | 32.3 | -2.3 | -6.7% | -6.7% | [-7.9; 2.4] | không phân biệt được | 0.307 |
| N1-loss1: quic-conns → quic | cpu_s_per_gib_total | 84.49 | 74.91 | -9.58 | -11.3% | 11.3% | [-15.01; 4.85] | không phân biệt được | 0.385 |
| N1-loss1: quic-conns → quic | chunk_wait_p95_ms | 18.4 | 19.1 | 0.8 | 4.2% | -4.2% | [-2.0; 3.9] | không phân biệt được | 0.385 |
| N2-loss1: quic-conns → quic | t_total_ms | 2 497 | 4 809 | 2 311 | 92.6% | -92.6% | [1 663; 2 813] | khác biệt: B kém hơn | 0.000183 |
| N2-loss1: quic-conns → quic | t_setup_ms | 95.5 | 95.7 | 0.2 | 0.2% | -0.2% | [-4.0; 6.4] | không phân biệt được | 0.678 |
| N2-loss1: quic-conns → quic | goodput_data_mbit | 74.0 | 36.4 | -37.6 | -50.8% | -50.8% | [-45.2; -26.6] | khác biệt: B kém hơn | 0.000183 |
| N2-loss1: quic-conns → quic | cpu_s_per_gib_total | 77.34 | 72.60 | -4.74 | -6.1% | 6.1% | [-13.05; 12.26] | không phân biệt được | 0.345 |
| N2-loss1: quic-conns → quic | chunk_wait_p95_ms | 8.7 | 20.3 | 11.6 | 133.2% | -133.2% | [10.3; 13.1] | khác biệt: B kém hơn | 0.000183 |
| N4-loss1: quic-conns → quic | t_total_ms | 2 028 | 5 860 | 3 832 | 189.0% | -189.0% | [2 891; 4 214] | khác biệt: B kém hơn | 0.000183 |
| N4-loss1: quic-conns → quic | t_setup_ms | 96.7 | 94.5 | -2.2 | -2.3% | 2.3% | [-10.9; 3.1] | không phân biệt được | 0.473 |
| N4-loss1: quic-conns → quic | goodput_data_mbit | 92.6 | 29.6 | -63.0 | -68.0% | -68.0% | [-64.9; -56.1] | khác biệt: B kém hơn | 0.000183 |
| N4-loss1: quic-conns → quic | cpu_s_per_gib_total | 82.40 | 77.56 | -4.84 | -5.9% | 5.9% | [-19.81; 7.06] | không phân biệt được | 0.623 |
| N4-loss1: quic-conns → quic | chunk_wait_p95_ms | 7.2 | 23.4 | 16.2 | 223.5% | -223.5% | [14.2; 24.7] | khác biệt: B kém hơn | 0.000183 |
| N8-loss1: quic-conns → quic | t_total_ms | 2 113 | 4 890 | 2 777 | 131.4% | -131.4% | [2 597; 3 762] | khác biệt: B kém hơn | 0.000183 |
| N8-loss1: quic-conns → quic | t_setup_ms | 96.6 | 95.8 | -0.8 | -0.8% | 0.8% | [-3.7; 5.8] | không phân biệt được | 0.678 |
| N8-loss1: quic-conns → quic | goodput_data_mbit | 91.8 | 35.9 | -55.9 | -60.9% | -60.9% | [-62.2; -51.9] | khác biệt: B kém hơn | 0.000183 |
| N8-loss1: quic-conns → quic | cpu_s_per_gib_total | 96.53 | 74.77 | -21.75 | -22.5% | 22.5% | [-33.14; -11.81] | khác biệt: B tốt hơn | 0.00361 |
| N8-loss1: quic-conns → quic | chunk_wait_p95_ms | 8.3 | 34.2 | 25.8 | 309.7% | -309.7% | [23.7; 31.6] | khác biệt: B kém hơn | 0.000183 |
| N16-loss1: quic-conns → quic | t_total_ms | 2 070 | 5 752 | 3 682 | 177.9% | -177.9% | [3 140; 4 232] | khác biệt: B kém hơn | 0.000183 |
| N16-loss1: quic-conns → quic | t_setup_ms | 94.4 | 96.3 | 1.9 | 2.0% | -2.0% | [-7.0; 6.2] | không phân biệt được | 0.85 |
| N16-loss1: quic-conns → quic | goodput_data_mbit | 92.5 | 30.3 | -62.2 | -67.2% | -67.2% | [-65.1; -58.5] | khác biệt: B kém hơn | 0.000183 |
| N16-loss1: quic-conns → quic | cpu_s_per_gib_total | 108.95 | 86.71 | -22.24 | -20.4% | 20.4% | [-41.63; -8.97] | khác biệt: B tốt hơn | 0.00459 |
| N16-loss1: quic-conns → quic | chunk_wait_p95_ms | 8.5 | 46.6 | 38.1 | 448.2% | -448.2% | [33.8; 47.1] | khác biệt: B kém hơn | 0.000183 |
| N32-loss1: quic-conns → quic | t_total_ms | 2 135 | 5 791 | 3 656 | 171.2% | -171.2% | [3 208; 4 304] | khác biệt: B kém hơn | 0.000183 |
| N32-loss1: quic-conns → quic | t_setup_ms | 95.2 | 96.1 | 0.9 | 1.0% | -1.0% | [-12.2; 6.3] | không phân biệt được | 0.97 |
| N32-loss1: quic-conns → quic | goodput_data_mbit | 91.6 | 30.0 | -61.5 | -67.2% | -67.2% | [-64.8; -58.0] | khác biệt: B kém hơn | 0.000183 |
| N32-loss1: quic-conns → quic | cpu_s_per_gib_total | 118.07 | 77.78 | -40.29 | -34.1% | 34.1% | [-75.91; -27.01] | khác biệt: B tốt hơn | 0.00171 |
| N32-loss1: quic-conns → quic | chunk_wait_p95_ms | 9.1 | 54.1 | 45.0 | 494.0% | -494.0% | [24.1; 55.7] | khác biệt: B kém hơn | 0.000183 |
| baseline: N1-loss1 → N4-loss1 | t_total_ms | 10 561 | 3 350 | -7 212 | -68.3% | 68.3% | [-8 073; -5 311] | khác biệt: B tốt hơn | 0.000183 |
| baseline: N1-loss1 → N4-loss1 | t_setup_ms | 140.1 | 139.8 | -0.3 | -0.2% | 0.2% | [-5.3; 2.9] | không phân biệt được | 0.734 |
| baseline: N1-loss1 → N4-loss1 | goodput_data_mbit | 16.3 | 54.4 | 38.1 | 233.6% | 233.6% | [31.1; 40.7] | khác biệt: B tốt hơn | 0.000183 |
| baseline: N1-loss1 → N4-loss1 | cpu_s_per_gib_total | 32.49 | 21.62 | -10.87 | -33.5% | 33.5% | [-15.34; -1.65] | khác biệt: B tốt hơn | 0.00728 |
| baseline: N1-loss1 → N4-loss1 | chunk_wait_p95_ms | 31.0 | 12.5 | -18.5 | -59.6% | 59.6% | [-19.6; -15.1] | khác biệt: B tốt hơn | 0.000183 |
| quic: N1-loss1 → N4-loss1 | t_total_ms | 5 394 | 5 860 | 465.6 | 8.6% | -8.6% | [-709.0; 1 060] | không phân biệt được | 0.571 |
| quic: N1-loss1 → N4-loss1 | t_setup_ms | 94.0 | 94.5 | 0.5 | 0.5% | -0.5% | [-2.3; 5.0] | không phân biệt được | 0.678 |
| quic: N1-loss1 → N4-loss1 | goodput_data_mbit | 32.3 | 29.6 | -2.7 | -8.3% | -8.3% | [-6.8; 4.7] | không phân biệt được | 0.571 |
| quic: N1-loss1 → N4-loss1 | cpu_s_per_gib_total | 74.91 | 77.56 | 2.65 | 3.5% | -3.5% | [-7.93; 11.93] | không phân biệt được | 0.734 |
| quic: N1-loss1 → N4-loss1 | chunk_wait_p95_ms | 19.1 | 23.4 | 4.3 | 22.3% | -22.3% | [1.6; 13.0] | khác biệt: B kém hơn | 0.00283 |
| quic-conns: N1-loss1 → N4-loss1 | t_total_ms | 5 095 | 2 028 | -3 067 | -60.2% | 60.2% | [-3 665; -2 737] | khác biệt: B tốt hơn | 0.000183 |
| quic-conns: N1-loss1 → N4-loss1 | t_setup_ms | 98.6 | 96.7 | -1.9 | -1.9% | 1.9% | [-6.5; 6.7] | không phân biệt được | 0.678 |
| quic-conns: N1-loss1 → N4-loss1 | goodput_data_mbit | 34.7 | 92.6 | 58.0 | 167.3% | 167.3% | [52.9; 61.1] | khác biệt: B tốt hơn | 0.000183 |
| quic-conns: N1-loss1 → N4-loss1 | cpu_s_per_gib_total | 84.49 | 82.40 | -2.09 | -2.5% | 2.5% | [-11.72; 15.75] | không phân biệt được | 0.97 |
| quic-conns: N1-loss1 → N4-loss1 | chunk_wait_p95_ms | 18.4 | 7.2 | -11.1 | -60.6% | 60.6% | [-12.8; -8.6] | khác biệt: B tốt hơn | 0.000183 |
| baseline: N1-loss0 → N4-loss0 | t_total_ms | 2 048 | 2 027 | -21.4 | -1.0% | 1.0% | [-113.2; 1.6] | không phân biệt được | 0.0312 |
| baseline: N1-loss0 → N4-loss0 | t_setup_ms | 138.4 | 137.7 | -0.8 | -0.6% | 0.6% | [-8.1; 8.1] | không phân biệt được | 0.97 |
| baseline: N1-loss0 → N4-loss0 | goodput_data_mbit | 93.6 | 94.8 | 1.2 | 1.2% | 1.2% | [0.8; 5.4] | không phân biệt được | 0.00908 |
| baseline: N1-loss0 → N4-loss0 | cpu_s_per_gib_total | 14.26 | 19.68 | 5.42 | 38.0% | -38.0% | [4.42; 9.66] | khác biệt: B kém hơn | 0.000183 |
| baseline: N1-loss0 → N4-loss0 | chunk_wait_p95_ms | 3.8 | 4.2 | 0.4 | 11.8% | -11.8% | [0.2; 0.6] | khác biệt: B kém hơn | 0.0058 |
| quic: N1-loss0 → N4-loss0 | t_total_ms | 1 982 | 1 981 | -1.9 | -0.1% | 0.1% | [-9.9; 19.5] | không phân biệt được | 0.571 |
| quic: N1-loss0 → N4-loss0 | t_setup_ms | 97.0 | 95.5 | -1.5 | -1.5% | 1.5% | [-6.4; 1.7] | không phân biệt được | 0.273 |
| quic: N1-loss0 → N4-loss0 | goodput_data_mbit | 94.3 | 94.3 | 0.0 | 0.0% | 0.0% | [-0.4; 0.1] | không phân biệt được | 0.734 |
| quic: N1-loss0 → N4-loss0 | cpu_s_per_gib_total | 65.74 | 48.04 | -17.70 | -26.9% | 26.9% | [-24.10; -11.33] | khác biệt: B tốt hơn | 0.00033 |
| quic: N1-loss0 → N4-loss0 | chunk_wait_p95_ms | 3.7 | 6.8 | 3.1 | 85.1% | -85.1% | [2.9; 3.6] | khác biệt: B kém hơn | 0.000183 |
| quic-conns: N1-loss0 → N4-loss0 | t_total_ms | 2 004 | 1 987 | -17.2 | -0.9% | 0.9% | [-25.3; -3.7] | không phân biệt được | 0.000769 |
| quic-conns: N1-loss0 → N4-loss0 | t_setup_ms | 95.5 | 96.0 | 0.5 | 0.6% | -0.6% | [-3.2; 3.9] | không phân biệt được | 0.623 |
| quic-conns: N1-loss0 → N4-loss0 | goodput_data_mbit | 94.1 | 94.8 | 0.6 | 0.7% | 0.7% | [0.5; 1.0] | không phân biệt được | 0.000183 |
| quic-conns: N1-loss0 → N4-loss0 | cpu_s_per_gib_total | 77.47 | 82.81 | 5.34 | 6.9% | -6.9% | [-2.93; 22.35] | không phân biệt được | 0.089 |
| quic-conns: N1-loss0 → N4-loss0 | chunk_wait_p95_ms | 3.8 | 6.5 | 2.7 | 72.6% | -72.6% | [2.5; 2.9] | khác biệt: B kém hơn | 0.000183 |

## Kiểm tra mô phỏng mạng trước khi đo

| Batch / điểm | RTT danh định | RTT đo (min ping) | sai số | delay/chặng | iperf3 TCP (Mbit/s) | UDP mất (iperf3) | netem rơi |
|---|---|---|---|---|---|---|---|
| 20261214-094639 / N8-loss0 | 20.0 | 20.244 | 1.22% | 5.0000 | 94.7 | 5.09% | 0.00% |
| 20261214-094639 / N16-loss0 | 20.0 | 20.172 | 0.86% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261214-094639 / N32-loss1 | 20.0 | 20.194 | 0.97% | 5.0000 | 43.3 | 4.46% | 0.94% |
| 20261214-094639 / N32-loss0 | 20.0 | 20.162 | 0.81% | 5.0000 | 94.7 | 0.68% | 0.00% |
| 20261214-094639 / N2-loss1 | 20.0 | 20.167 | 0.84% | 5.0000 | 16.4 | 1.02% | 1.01% |
| 20261214-094639 / N4-loss0 | 20.0 | 20.269 | 1.34% | 5.0000 | 94.7 | 0.11% | 0.00% |
| 20261214-094639 / N1-loss0 | 20.0 | 20.185 | 0.93% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261214-094639 / N2-loss0 | 20.0 | 20.251 | 1.25% | 5.0000 | 94.7 | 0.10% | 0.00% |
| 20261214-094639 / N4-loss1 | 20.0 | 20.205 | 1.02% | 5.0000 | 31.1 | 1.15% | 1.05% |
| 20261214-094639 / N8-loss1 | 20.0 | 20.213 | 1.07% | 5.0000 | 15.0 | 1.03% | 1.04% |
| 20261214-094639 / N1-loss1 | 20.0 | 20.337 | 1.68% | 5.0000 | 19.9 | 0.99% | 0.99% |
| 20261214-094639 / N16-loss1 | 20.0 | 20.367 | 1.84% | 5.0000 | 15.0 | 1.02% | 1.03% |

