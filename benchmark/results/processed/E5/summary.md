# E5 — Parallelism: TCP N connections vs QUIC 1 connection x N streams vs QUIC N connections x 1 stream

*Sinh tự động bởi `benchmark/analysis/analyze.py` lúc 2026-12-17T13:46:39+00:00 từ batch 20261217-131137. Không sửa tay: chạy lại `make analyze`.*

Trung vị kèm khoảng tin cậy 95% bootstrap của trung vị (10 000 lần lấy mẫu lại). Lượt khởi động và lượt đo CPU profile không tính. Lượt lỗi được đếm nhưng không vào thống kê. Lượt bị máy chủ làm xáo trộn (đồng hồ, cấu hình ghi đĩa, nguồn điện) không tính vào cột thành công/đo và được liệt kê dưới bảng.

**Ghi chú cấu hình**

- croc v11 opens at most min(relay ports - 1, 8) data channels, so its branch stops at N=8.
- Scope: 20 MiB instead of 100 MiB, for the same reason as E3 (N=1 at 1% loss).
- Chunk wait time (H4): the receiver records every chunk completion (benchtiming series chunk-done); the gaps between consecutive completions give per-run P50/P95/max, and keep_series stores each run's series (gzip, deltas) under the batch's series/ directory.

## Từng ô (điểm × hệ thống)

| Điểm | Hệ thống | thành công/đo | Tổng (ms) | CI95 | CV | Setup T0→T3 (ms) | CI95 | Goodput dữ liệu (Mbit/s) | CI95 | CPU tổng (CPU-s/GiB) | RSS nhận (MiB) | chờ chunk P95 (ms) |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| N1-loss0 | baseline | 10/10 | 2 013 | [2 013; 2 014] | 0.1% | 134.7 | [133.8; 135.0] | 94.3 | [94.3; 94.3] | 20.34 | 35.4 | 2.83 |
| N1-loss0 | quic | 10/10 | 1 957 | [1 955; 1 957] | 0.1% | 94.7 | [93.6; 95.7] | 94.7 | [94.7; 94.7] | 73.46 | 35.3 | 2.88 |
| N1-loss0 | quic-conns | 10/10 | 1 969 | [1 968; 1 969] | 0.1% | 94.4 | [93.7; 94.9] | 94.6 | [94.6; 94.7] | 73.54 | 35.4 | 2.89 |
| N2-loss0 | baseline | 10/10 | 2 003 | [2 002; 2 004] | 0.1% | 134.6 | [133.5; 135.1] | 94.8 | [94.8; 94.8] | 20.63 | 35.4 | 3.23 |
| N2-loss0 | quic | 10/10 | 1 956 | [1 954; 1 956] | 0.1% | 94.2 | [93.3; 94.9] | 94.7 | [94.7; 94.7] | 73.66 | 35.3 | 5.18 |
| N2-loss0 | quic-conns | 10/10 | 1 964 | [1 964; 1 966] | 0.1% | 94.2 | [93.6; 94.9] | 95.0 | [95.0; 95.0] | 76.41 | 35.4 | 4.80 |
| N4-loss0 | baseline | 10/10 | 1 996 | [1 995; 1 996] | 1.1% | 134.7 | [134.1; 135.1] | 95.2 | [95.2; 95.2] | 21.27 | 35.3 | 3.88 |
| N4-loss0 | quic | 10/10 | 1 956 | [1 955; 1 956] | 0.0% | 94.0 | [93.6; 94.6] | 94.7 | [94.7; 94.7] | 74.18 | 35.4 | 6.20 |
| N4-loss0 | quic-conns | 10/10 | 1 964 | [1 962; 1 965] | 0.1% | 94.1 | [93.3; 94.7] | 95.1 | [95.1; 95.1] | 77.60 | 35.3 | 6.23 |
| N8-loss0 | baseline | 10/10 | 1 992 | [1 991; 2 005] | 1.3% | 134.1 | [133.8; 135.8] | 95.5 | [94.8; 95.5] | 21.02 | 35.3 | 4.24 |
| N8-loss0 | quic | 10/10 | 1 956 | [1 955; 1 958] | 0.1% | 94.7 | [93.4; 95.7] | 94.7 | [94.7; 94.7] | 73.59 | 35.1 | 12.63 |
| N8-loss0 | quic-conns | 10/10 | 1 976 | [1 972; 1 977] | 0.2% | 94.0 | [93.3; 95.4] | 94.8 | [94.8; 94.9] | 81.10 | 35.4 | 7.43 |
| N16-loss0 | quic | 10/10 | 1 957 | [1 955; 1 958] | 0.1% | 94.6 | [94.0; 95.9] | 94.7 | [94.7; 94.7] | 75.15 | 35.2 | 21.01 |
| N16-loss0 | quic-conns | 10/10 | 1 992 | [1 991; 1 996] | 0.2% | 94.2 | [94.0; 96.0] | 94.7 | [94.6; 94.7] | 86.05 | 35.4 | 7.52 |
| N32-loss0 | quic | 10/10 | 1 959 | [1 957; 1 960] | 0.1% | 94.3 | [94.0; 94.5] | 94.7 | [94.7; 94.7] | 75.86 | 35.4 | 8.75 |
| N32-loss0 | quic-conns | 10/10 | 2 039 | [2 036; 2 045] | 0.4% | 94.2 | [94.0; 95.3] | 94.5 | [94.2; 94.5] | 94.30 | 35.4 | 7.56 |
| N1-loss1 | baseline | 10/10 | 14 980 | [14 732; 15 658] | 3.9% | 134.3 | [133.8; 140.1] | 11.4 | [10.9; 11.6] | 28.74 | 35.4 | 41.36 |
| N1-loss1 | quic | 10/10 | 8 978 | [8 726; 9 520] | 9.1% | 94.4 | [94.0; 94.9] | 19.1 | [18.0; 19.7] | 89.91 | 35.4 | 25.87 |
| N1-loss1 | quic-conns | 10/10 | 9 468 | [8 787; 9 860] | 7.2% | 95.0 | [94.4; 96.3] | 18.1 | [17.4; 19.6] | 91.43 | 35.3 | 27.01 |
| N2-loss1 | baseline | 10/10 | 7 879 | [7 390; 8 591] | 10.3% | 135.0 | [134.0; 135.4] | 21.9 | [20.1; 23.5] | 24.61 | 35.4 | 27.77 |
| N2-loss1 | quic | 10/10 | 9 487 | [8 836; 9 867] | 6.1% | 94.1 | [93.6; 94.3] | 18.0 | [17.3; 19.4] | 91.06 | 35.3 | 31.42 |
| N2-loss1 | quic-conns | 10/10 | 4 838 | [4 695; 4 912] | 5.6% | 94.3 | [93.5; 95.3] | 36.3 | [35.6; 37.3] | 83.59 | 35.4 | 16.42 |
| N4-loss1 | baseline | 10/10 | 5 085 | [4 484; 5 407] | 10.7% | 134.2 | [133.5; 134.8] | 35.4 | [32.3; 41.1] | 22.96 | 35.4 | 20.75 |
| N4-loss1 | quic | 10/10 | 9 199 | [8 525; 9 529] | 6.1% | 94.2 | [93.8; 95.4] | 18.7 | [17.9; 20.2] | 89.88 | 35.3 | 37.56 |
| N4-loss1 | quic-conns | 10/10 | 2 482 | [2 378; 2 584] | 6.0% | 94.6 | [94.0; 95.3] | 73.5 | [69.2; 77.0] | 79.11 | 35.4 | 9.43 |
| N8-loss1 | baseline | 10/10 | 3 148 | [2 969; 3 485] | 10.8% | 135.3 | [134.8; 135.6] | 59.9 | [53.4; 67.0] | 21.46 | 35.3 | 14.72 |
| N8-loss1 | quic | 10/10 | 9 467 | [8 879; 9 581] | 5.8% | 94.9 | [94.0; 95.9] | 18.1 | [17.9; 19.3] | 89.95 | 35.3 | 68.02 |
| N8-loss1 | quic-conns | 10/10 | 2 056 | [2 025; 2 075] | 3.8% | 94.0 | [93.4; 94.1] | 90.7 | [89.7; 92.3] | 80.06 | 35.2 | 7.98 |
| N16-loss1 | quic | 10/10 | 9 226 | [8 635; 9 599] | 5.6% | 94.1 | [93.5; 95.0] | 18.6 | [17.8; 19.9] | 89.35 | 35.3 | 87.86 |
| N16-loss1 | quic-conns | 10/10 | 2 044 | [2 025; 2 083] | 2.7% | 94.0 | [93.9; 94.7] | 92.5 | [91.6; 93.0] | 84.16 | 35.3 | 8.13 |
| N32-loss1 | quic | 10/10 | 9 332 | [8 921; 9 715] | 4.5% | 94.4 | [93.4; 95.3] | 18.4 | [17.6; 19.2] | 93.61 | 35.2 | 67.35 |
| N32-loss1 | quic-conns | 10/10 | 2 150 | [2 093; 2 223] | 3.4% | 94.4 | [93.7; 116.6] | 91.4 | [89.7; 92.6] | 91.64 | 35.2 | 8.32 |

**CPU của cả máy trong lượt đo** (`host_cpu`: phần trăm thời gian CPU của mọi CPU cộng lại; iowait là lúc CPU rảnh mà còn I/O đĩa đang chờ; steal là lúc hypervisor giữ vCPU lại). Cột cuối chỉ kết luận khi mọi batch chạy với các nút dùng chung mọi CPU; khi mỗi nút có CPU riêng thì ghi —.

| Điểm | Hệ thống | bận, trung vị (%) | bận, lớn nhất (%) | iowait, trung vị (%) | steal, lớn nhất (%) | CPU là giới hạn (bận, trung vị ≥ 90%) |
|---|---|---|---|---|---|---|
| N1-loss0 | baseline | 12.0 | 12.5 | 0.0 | 0.24 | không |
| N1-loss0 | quic | 37.7 | 38.9 | 0.0 | 0.26 | không |
| N1-loss0 | quic-conns | 37.5 | 39.4 | 0.0 | 0.26 | không |
| N2-loss0 | baseline | 12.1 | 12.8 | 0.0 | 0.24 | không |
| N2-loss0 | quic | 37.7 | 42.6 | 0.0 | 0.26 | không |
| N2-loss0 | quic-conns | 39.2 | 40.6 | 0.0 | 0.26 | không |
| N4-loss0 | baseline | 12.9 | 13.7 | 0.0 | 0.24 | không |
| N4-loss0 | quic | 38.3 | 39.3 | 0.0 | 0.26 | không |
| N4-loss0 | quic-conns | 40.7 | 42.5 | 0.0 | 0.26 | không |
| N8-loss0 | baseline | 12.7 | 13.4 | 0.0 | 0.24 | không |
| N8-loss0 | quic | 38.0 | 39.1 | 0.0 | 0.00 | không |
| N8-loss0 | quic-conns | 41.3 | 43.6 | 0.0 | 0.26 | không |
| N16-loss0 | quic | 38.0 | 40.0 | 0.0 | 0.00 | không |
| N16-loss0 | quic-conns | 43.1 | 47.3 | 0.0 | 0.26 | không |
| N32-loss0 | quic | 38.8 | 39.7 | 0.0 | 0.26 | không |
| N32-loss0 | quic-conns | 46.1 | 47.6 | 0.0 | 0.00 | không |
| N1-loss1 | baseline | 1.9 | 3.3 | 0.0 | 0.03 | không |
| N1-loss1 | quic | 9.6 | 10.7 | 0.0 | 0.06 | không |
| N1-loss1 | quic-conns | 9.3 | 10.1 | 0.0 | 0.06 | không |
| N2-loss1 | baseline | 3.3 | 3.8 | 0.0 | 0.07 | không |
| N2-loss1 | quic | 9.4 | 11.5 | 0.0 | 0.06 | không |
| N2-loss1 | quic-conns | 16.8 | 19.7 | 0.0 | 0.11 | không |
| N4-loss1 | baseline | 5.4 | 6.9 | 0.0 | 0.12 | không |
| N4-loss1 | quic | 9.5 | 10.8 | 0.0 | 0.06 | không |
| N4-loss1 | quic-conns | 31.4 | 34.6 | 0.0 | 0.22 | không |
| N8-loss1 | baseline | 8.3 | 10.5 | 0.0 | 0.19 | không |
| N8-loss1 | quic | 9.1 | 11.3 | 0.0 | 0.06 | không |
| N8-loss1 | quic-conns | 39.0 | 40.7 | 0.0 | 0.25 | không |
| N16-loss1 | quic | 9.2 | 11.9 | 0.0 | 0.06 | không |
| N16-loss1 | quic-conns | 41.2 | 42.6 | 0.0 | 0.25 | không |
| N32-loss1 | quic | 9.5 | 10.5 | 0.0 | 0.06 | không |
| N32-loss1 | quic-conns | 41.9 | 45.9 | 0.0 | 0.24 | không |

**Mất gói thật sự trong lượt đo** (bộ đếm của netem trên relay → receiver: số lần rơi trên số gói). So sánh hai hệ thống chỉ công bằng khi tỉ lệ này bằng tỉ lệ cấu hình ở cả hai; tỉ lệ thấp hơn hẳn nghĩa là netem làm rơi cả lô gói như một gói (`benchmark/harness/lab.py`, `set_offload`).

| Điểm | Hệ thống | cấu hình (%) | đo được, trung vị (%) | nhỏ nhất–lớn nhất (%) | đạt (lệch ≤ 25%) |
|---|---|---|---|---|---|
| N1-loss1 | baseline | 1 | 1.032 | 0.900–1.089 | có |
| N1-loss1 | quic | 1 | 0.949 | 0.756–1.264 | có |
| N1-loss1 | quic-conns | 1 | 0.966 | 0.930–1.151 | có |
| N2-loss1 | baseline | 1 | 0.947 | 0.893–1.136 | có |
| N2-loss1 | quic | 1 | 1.051 | 0.893–1.168 | có |
| N2-loss1 | quic-conns | 1 | 1.003 | 0.888–1.141 | có |
| N4-loss1 | baseline | 1 | 1.026 | 0.906–1.135 | có |
| N4-loss1 | quic | 1 | 0.986 | 0.859–1.090 | có |
| N4-loss1 | quic-conns | 1 | 1.019 | 0.841–1.130 | có |
| N8-loss1 | baseline | 1 | 0.979 | 0.925–1.106 | có |
| N8-loss1 | quic | 1 | 1.026 | 0.787–1.130 | có |
| N8-loss1 | quic-conns | 1 | 0.996 | 0.821–1.164 | có |
| N16-loss1 | quic | 1 | 1.019 | 0.884–1.076 | có |
| N16-loss1 | quic-conns | 1 | 0.987 | 0.912–1.099 | có |
| N32-loss1 | quic | 1 | 1.002 | 0.876–1.133 | có |
| N32-loss1 | quic-conns | 1 | 1.051 | 0.883–1.191 | có |

## So sánh A → B

Δ = trung vị B − trung vị A; "lợi ích của B" theo quy ước của đặc tả (dương là B tốt hơn: Δt = (tA − tB)/tA với thời gian, Δg = (gB − gA)/gA với goodput). CI95 của Δ bằng bootstrap độc lập từng nhóm. "Khác biệt" khi CI loại trừ 0 và |Δ| ≥ 5% trung vị A. p Mann–Whitney chỉ để tham khảo.

| So sánh | Chỉ số | A | B | Δ = B − A | Δ% | lợi ích của B | CI95 của Δ | Kết luận | p (MW) |
|---|---|---|---|---|---|---|---|---|---|
| N1-loss0: baseline → quic | t_total_ms | 2 013 | 1 957 | -56.3 | -2.8% | 2.8% | [-57.7; -55.4] | không phân biệt được | 0.000183 |
| N1-loss0: baseline → quic | t_setup_ms | 134.7 | 94.7 | -40.0 | -29.7% | 29.7% | [-41.1; -38.6] | khác biệt: B tốt hơn | 0.000183 |
| N1-loss0: baseline → quic | goodput_data_mbit | 94.3 | 94.7 | 0.4 | 0.4% | 0.4% | [0.4; 0.4] | không phân biệt được | 0.00017 |
| N1-loss0: baseline → quic | cpu_s_per_gib_total | 20.34 | 73.46 | 53.13 | 261.2% | -261.2% | [51.03; 53.90] | khác biệt: B kém hơn | 0.000183 |
| N1-loss0: baseline → quic | chunk_wait_p95_ms | 2.8 | 2.9 | 0.1 | 1.9% | -1.9% | [0.0; 0.1] | không phân biệt được | 0.000183 |
| N2-loss0: baseline → quic | t_total_ms | 2 003 | 1 956 | -47.8 | -2.4% | 2.4% | [-49.4; -46.7] | không phân biệt được | 0.000183 |
| N2-loss0: baseline → quic | t_setup_ms | 134.6 | 94.2 | -40.5 | -30.1% | 30.1% | [-41.4; -39.2] | khác biệt: B tốt hơn | 0.000183 |
| N2-loss0: baseline → quic | goodput_data_mbit | 94.8 | 94.7 | -0.1 | -0.1% | -0.1% | [-0.1; -0.0] | không phân biệt được | 0.000174 |
| N2-loss0: baseline → quic | cpu_s_per_gib_total | 20.63 | 73.66 | 53.04 | 257.1% | -257.1% | [50.87; 53.96] | khác biệt: B kém hơn | 0.000183 |
| N2-loss0: baseline → quic | chunk_wait_p95_ms | 3.2 | 5.2 | 1.9 | 60.2% | -60.2% | [0.8; 2.3] | khác biệt: B kém hơn | 0.000183 |
| N4-loss0: baseline → quic | t_total_ms | 1 996 | 1 956 | -40.6 | -2.0% | 2.0% | [-41.2; -39.2] | không phân biệt được | 0.000183 |
| N4-loss0: baseline → quic | t_setup_ms | 134.7 | 94.0 | -40.7 | -30.2% | 30.2% | [-41.3; -39.8] | khác biệt: B tốt hơn | 0.000183 |
| N4-loss0: baseline → quic | goodput_data_mbit | 95.2 | 94.7 | -0.5 | -0.5% | -0.5% | [-0.5; -0.5] | không phân biệt được | 0.00258 |
| N4-loss0: baseline → quic | cpu_s_per_gib_total | 21.27 | 74.18 | 52.92 | 248.8% | -248.8% | [51.14; 54.12] | khác biệt: B kém hơn | 0.000182 |
| N4-loss0: baseline → quic | chunk_wait_p95_ms | 3.9 | 6.2 | 2.3 | 59.9% | -59.9% | [1.4; 3.1] | khác biệt: B kém hơn | 0.000183 |
| N8-loss0: baseline → quic | t_total_ms | 1 992 | 1 956 | -35.8 | -1.8% | 1.8% | [-49.1; -34.0] | không phân biệt được | 0.000183 |
| N8-loss0: baseline → quic | t_setup_ms | 134.1 | 94.7 | -39.4 | -29.4% | 29.4% | [-41.7; -38.5] | khác biệt: B tốt hơn | 0.000183 |
| N8-loss0: baseline → quic | goodput_data_mbit | 95.5 | 94.7 | -0.8 | -0.8% | -0.8% | [-0.8; -0.1] | không phân biệt được | 0.0255 |
| N8-loss0: baseline → quic | cpu_s_per_gib_total | 21.02 | 73.59 | 52.57 | 250.1% | -250.1% | [51.85; 53.58] | khác biệt: B kém hơn | 0.000183 |
| N8-loss0: baseline → quic | chunk_wait_p95_ms | 4.2 | 12.6 | 8.4 | 197.9% | -197.9% | [5.1; 10.0] | khác biệt: B kém hơn | 0.000183 |
| N1-loss1: baseline → quic | t_total_ms | 14 980 | 8 978 | -6 002 | -40.1% | 40.1% | [-6 682; -5 419] | khác biệt: B tốt hơn | 0.000183 |
| N1-loss1: baseline → quic | t_setup_ms | 134.3 | 94.4 | -39.9 | -29.7% | 29.7% | [-45.7; -39.1] | khác biệt: B tốt hơn | 0.000183 |
| N1-loss1: baseline → quic | goodput_data_mbit | 11.4 | 19.1 | 7.7 | 67.7% | 67.7% | [6.6; 8.4] | khác biệt: B tốt hơn | 0.000183 |
| N1-loss1: baseline → quic | cpu_s_per_gib_total | 28.74 | 89.91 | 61.17 | 212.8% | -212.8% | [59.83; 63.36] | khác biệt: B kém hơn | 0.000183 |
| N1-loss1: baseline → quic | chunk_wait_p95_ms | 41.4 | 25.9 | -15.5 | -37.4% | 37.4% | [-17.7; -13.3] | khác biệt: B tốt hơn | 0.000183 |
| N2-loss1: baseline → quic | t_total_ms | 7 879 | 9 487 | 1 608 | 20.4% | -20.4% | [693.9; 2 211] | khác biệt: B kém hơn | 0.00361 |
| N2-loss1: baseline → quic | t_setup_ms | 135.0 | 94.1 | -40.9 | -30.3% | 30.3% | [-41.5; -39.9] | khác biệt: B tốt hơn | 0.000183 |
| N2-loss1: baseline → quic | goodput_data_mbit | 21.9 | 18.0 | -3.9 | -17.8% | -17.8% | [-5.5; -1.7] | khác biệt: B kém hơn | 0.00361 |
| N2-loss1: baseline → quic | cpu_s_per_gib_total | 24.61 | 91.06 | 66.45 | 270.0% | -270.0% | [63.74; 67.68] | khác biệt: B kém hơn | 0.000183 |
| N2-loss1: baseline → quic | chunk_wait_p95_ms | 27.8 | 31.4 | 3.6 | 13.1% | -13.1% | [1.8; 7.6] | khác biệt: B kém hơn | 0.0022 |
| N4-loss1: baseline → quic | t_total_ms | 5 085 | 9 199 | 4 114 | 80.9% | -80.9% | [3 178; 4 861] | khác biệt: B kém hơn | 0.000183 |
| N4-loss1: baseline → quic | t_setup_ms | 134.2 | 94.2 | -40.0 | -29.8% | 29.8% | [-40.7; -38.6] | khác biệt: B tốt hơn | 0.00283 |
| N4-loss1: baseline → quic | goodput_data_mbit | 35.4 | 18.7 | -16.7 | -47.3% | -47.3% | [-22.5; -12.7] | khác biệt: B kém hơn | 0.000183 |
| N4-loss1: baseline → quic | cpu_s_per_gib_total | 22.96 | 89.88 | 66.92 | 291.4% | -291.4% | [64.82; 69.07] | khác biệt: B kém hơn | 0.000183 |
| N4-loss1: baseline → quic | chunk_wait_p95_ms | 20.7 | 37.6 | 16.8 | 81.0% | -81.0% | [11.3; 24.2] | khác biệt: B kém hơn | 0.000183 |
| N8-loss1: baseline → quic | t_total_ms | 3 148 | 9 467 | 6 319 | 200.8% | -200.8% | [5 633; 6 547] | khác biệt: B kém hơn | 0.000183 |
| N8-loss1: baseline → quic | t_setup_ms | 135.3 | 94.9 | -40.5 | -29.9% | 29.9% | [-41.3; -39.4] | khác biệt: B tốt hơn | 0.000183 |
| N8-loss1: baseline → quic | goodput_data_mbit | 59.9 | 18.1 | -41.8 | -69.8% | -69.8% | [-48.2; -35.2] | khác biệt: B kém hơn | 0.000183 |
| N8-loss1: baseline → quic | cpu_s_per_gib_total | 21.46 | 89.95 | 68.49 | 319.2% | -319.2% | [66.42; 70.11] | khác biệt: B kém hơn | 0.000183 |
| N8-loss1: baseline → quic | chunk_wait_p95_ms | 14.7 | 68.0 | 53.3 | 362.1% | -362.1% | [43.6; 61.5] | khác biệt: B kém hơn | 0.000183 |
| N1-loss0: baseline → quic-conns | t_total_ms | 2 013 | 1 969 | -44.5 | -2.2% | 2.2% | [-45.2; -43.6] | không phân biệt được | 0.000183 |
| N1-loss0: baseline → quic-conns | t_setup_ms | 134.7 | 94.4 | -40.3 | -29.9% | 29.9% | [-41.0; -39.5] | khác biệt: B tốt hơn | 0.000183 |
| N1-loss0: baseline → quic-conns | goodput_data_mbit | 94.3 | 94.6 | 0.4 | 0.4% | 0.4% | [0.3; 0.4] | không phân biệt được | 0.000172 |
| N1-loss0: baseline → quic-conns | cpu_s_per_gib_total | 20.34 | 73.54 | 53.20 | 261.6% | -261.6% | [52.22; 54.35] | khác biệt: B kém hơn | 0.000183 |
| N1-loss0: baseline → quic-conns | chunk_wait_p95_ms | 2.8 | 2.9 | 0.1 | 2.1% | -2.1% | [0.0; 0.1] | không phân biệt được | 0.000183 |
| N2-loss0: baseline → quic-conns | t_total_ms | 2 003 | 1 964 | -39.0 | -1.9% | 1.9% | [-40.3; -37.5] | không phân biệt được | 0.000183 |
| N2-loss0: baseline → quic-conns | t_setup_ms | 134.6 | 94.2 | -40.4 | -30.0% | 30.0% | [-41.3; -39.2] | khác biệt: B tốt hơn | 0.000183 |
| N2-loss0: baseline → quic-conns | goodput_data_mbit | 94.8 | 95.0 | 0.2 | 0.2% | 0.2% | [0.2; 0.2] | không phân biệt được | 0.000178 |
| N2-loss0: baseline → quic-conns | cpu_s_per_gib_total | 20.63 | 76.41 | 55.79 | 270.5% | -270.5% | [54.90; 57.01] | khác biệt: B kém hơn | 0.000183 |
| N2-loss0: baseline → quic-conns | chunk_wait_p95_ms | 3.2 | 4.8 | 1.6 | 48.4% | -48.4% | [0.4; 1.8] | khác biệt: B kém hơn | 0.000183 |
| N4-loss0: baseline → quic-conns | t_total_ms | 1 996 | 1 964 | -32.4 | -1.6% | 1.6% | [-34.1; -31.0] | không phân biệt được | 0.000183 |
| N4-loss0: baseline → quic-conns | t_setup_ms | 134.7 | 94.1 | -40.6 | -30.2% | 30.2% | [-41.6; -39.8] | khác biệt: B tốt hơn | 0.000183 |
| N4-loss0: baseline → quic-conns | goodput_data_mbit | 95.2 | 95.1 | -0.1 | -0.1% | -0.1% | [-0.1; -0.1] | không phân biệt được | 0.0026 |
| N4-loss0: baseline → quic-conns | cpu_s_per_gib_total | 21.27 | 77.60 | 56.34 | 264.9% | -264.9% | [55.72; 58.51] | khác biệt: B kém hơn | 0.000183 |
| N4-loss0: baseline → quic-conns | chunk_wait_p95_ms | 3.9 | 6.2 | 2.4 | 60.7% | -60.7% | [1.9; 2.8] | khác biệt: B kém hơn | 0.000183 |
| N8-loss0: baseline → quic-conns | t_total_ms | 1 992 | 1 976 | -16.0 | -0.8% | 0.8% | [-29.3; -14.2] | không phân biệt được | 0.000183 |
| N8-loss0: baseline → quic-conns | t_setup_ms | 134.1 | 94.0 | -40.0 | -29.9% | 29.9% | [-42.2; -38.6] | khác biệt: B tốt hơn | 0.000183 |
| N8-loss0: baseline → quic-conns | goodput_data_mbit | 95.5 | 94.8 | -0.7 | -0.7% | -0.7% | [-0.7; 0.0] | không phân biệt được | 0.0255 |
| N8-loss0: baseline → quic-conns | cpu_s_per_gib_total | 21.02 | 81.10 | 60.08 | 285.8% | -285.8% | [58.47; 61.35] | khác biệt: B kém hơn | 0.000183 |
| N8-loss0: baseline → quic-conns | chunk_wait_p95_ms | 4.2 | 7.4 | 3.2 | 75.2% | -75.2% | [2.8; 3.4] | khác biệt: B kém hơn | 0.000183 |
| N1-loss1: baseline → quic-conns | t_total_ms | 14 980 | 9 468 | -5 513 | -36.8% | 36.8% | [-6 419; -5 039] | khác biệt: B tốt hơn | 0.000183 |
| N1-loss1: baseline → quic-conns | t_setup_ms | 134.3 | 95.0 | -39.3 | -29.3% | 29.3% | [-45.1; -38.3] | khác biệt: B tốt hơn | 0.00171 |
| N1-loss1: baseline → quic-conns | goodput_data_mbit | 11.4 | 18.1 | 6.7 | 59.1% | 59.1% | [5.9; 8.2] | khác biệt: B tốt hơn | 0.000183 |
| N1-loss1: baseline → quic-conns | cpu_s_per_gib_total | 28.74 | 91.43 | 62.69 | 218.1% | -218.1% | [60.77; 63.95] | khác biệt: B kém hơn | 0.000183 |
| N1-loss1: baseline → quic-conns | chunk_wait_p95_ms | 41.4 | 27.0 | -14.3 | -34.7% | 34.7% | [-15.8; -11.6] | khác biệt: B tốt hơn | 0.000183 |
| N2-loss1: baseline → quic-conns | t_total_ms | 7 879 | 4 838 | -3 041 | -38.6% | 38.6% | [-3 813; -2 605] | khác biệt: B tốt hơn | 0.000183 |
| N2-loss1: baseline → quic-conns | t_setup_ms | 135.0 | 94.3 | -40.7 | -30.2% | 30.2% | [-41.5; -39.4] | khác biệt: B tốt hơn | 0.00283 |
| N2-loss1: baseline → quic-conns | goodput_data_mbit | 21.9 | 36.3 | 14.3 | 65.4% | 65.4% | [12.8; 16.5] | khác biệt: B tốt hơn | 0.000183 |
| N2-loss1: baseline → quic-conns | cpu_s_per_gib_total | 24.61 | 83.59 | 58.98 | 239.6% | -239.6% | [56.94; 60.39] | khác biệt: B kém hơn | 0.000183 |
| N2-loss1: baseline → quic-conns | chunk_wait_p95_ms | 27.8 | 16.4 | -11.4 | -40.9% | 40.9% | [-13.5; -8.6] | khác biệt: B tốt hơn | 0.000183 |
| N4-loss1: baseline → quic-conns | t_total_ms | 5 085 | 2 482 | -2 603 | -51.2% | 51.2% | [-2 973; -1 957] | khác biệt: B tốt hơn | 0.000183 |
| N4-loss1: baseline → quic-conns | t_setup_ms | 134.2 | 94.6 | -39.6 | -29.5% | 29.5% | [-40.6; -38.6] | khác biệt: B tốt hơn | 0.000183 |
| N4-loss1: baseline → quic-conns | goodput_data_mbit | 35.4 | 73.5 | 38.1 | 107.5% | 107.5% | [31.8; 43.2] | khác biệt: B tốt hơn | 0.000183 |
| N4-loss1: baseline → quic-conns | cpu_s_per_gib_total | 22.96 | 79.11 | 56.15 | 244.6% | -244.6% | [55.02; 57.25] | khác biệt: B kém hơn | 0.000183 |
| N4-loss1: baseline → quic-conns | chunk_wait_p95_ms | 20.7 | 9.4 | -11.3 | -54.5% | 54.5% | [-12.3; -7.7] | khác biệt: B tốt hơn | 0.000183 |
| N8-loss1: baseline → quic-conns | t_total_ms | 3 148 | 2 056 | -1 091 | -34.7% | 34.7% | [-1 437; -905.2] | khác biệt: B tốt hơn | 0.000183 |
| N8-loss1: baseline → quic-conns | t_setup_ms | 135.3 | 94.0 | -41.4 | -30.6% | 30.6% | [-41.9; -40.8] | khác biệt: B tốt hơn | 0.000183 |
| N8-loss1: baseline → quic-conns | goodput_data_mbit | 59.9 | 90.7 | 30.9 | 51.5% | 51.5% | [24.1; 37.2] | khác biệt: B tốt hơn | 0.000183 |
| N8-loss1: baseline → quic-conns | cpu_s_per_gib_total | 21.46 | 80.06 | 58.60 | 273.1% | -273.1% | [57.74; 59.33] | khác biệt: B kém hơn | 0.000183 |
| N8-loss1: baseline → quic-conns | chunk_wait_p95_ms | 14.7 | 8.0 | -6.7 | -45.8% | 45.8% | [-9.8; -4.1] | khác biệt: B tốt hơn | 0.000183 |
| N1-loss0: quic-conns → quic | t_total_ms | 1 969 | 1 957 | -11.9 | -0.6% | 0.6% | [-13.2; -10.9] | không phân biệt được | 0.000183 |
| N1-loss0: quic-conns → quic | t_setup_ms | 94.4 | 94.7 | 0.3 | 0.3% | -0.3% | [-0.8; 1.6] | không phân biệt được | 0.571 |
| N1-loss0: quic-conns → quic | goodput_data_mbit | 94.6 | 94.7 | 0.0 | 0.0% | 0.0% | [0.0; 0.1] | không phân biệt được | 0.000179 |
| N1-loss0: quic-conns → quic | cpu_s_per_gib_total | 73.54 | 73.46 | -0.07 | -0.1% | 0.1% | [-2.33; 1.02] | không phân biệt được | 0.427 |
| N1-loss0: quic-conns → quic | chunk_wait_p95_ms | 2.9 | 2.9 | -0.0 | -0.2% | 0.2% | [-0.0; 0.0] | không phân biệt được | 0.273 |
| N2-loss0: quic-conns → quic | t_total_ms | 1 964 | 1 956 | -8.8 | -0.4% | 0.4% | [-10.5; -7.8] | không phân biệt được | 0.000183 |
| N2-loss0: quic-conns → quic | t_setup_ms | 94.2 | 94.2 | -0.0 | -0.1% | 0.1% | [-1.1; 0.9] | không phân biệt được | 0.85 |
| N2-loss0: quic-conns → quic | goodput_data_mbit | 95.0 | 94.7 | -0.2 | -0.3% | -0.3% | [-0.3; -0.2] | không phân biệt được | 0.000179 |
| N2-loss0: quic-conns → quic | cpu_s_per_gib_total | 76.41 | 73.66 | -2.75 | -3.6% | 3.6% | [-5.53; -1.63] | không phân biệt được | 0.00171 |
| N2-loss0: quic-conns → quic | chunk_wait_p95_ms | 4.8 | 5.2 | 0.4 | 7.9% | -7.9% | [0.1; 0.6] | khác biệt: B kém hơn | 0.0211 |
| N4-loss0: quic-conns → quic | t_total_ms | 1 964 | 1 956 | -8.2 | -0.4% | 0.4% | [-9.4; -6.3] | không phân biệt được | 0.000183 |
| N4-loss0: quic-conns → quic | t_setup_ms | 94.1 | 94.0 | -0.1 | -0.1% | 0.1% | [-0.8; 1.0] | không phân biệt được | 0.97 |
| N4-loss0: quic-conns → quic | goodput_data_mbit | 95.1 | 94.7 | -0.3 | -0.4% | -0.4% | [-0.4; -0.3] | không phân biệt được | 0.000179 |
| N4-loss0: quic-conns → quic | cpu_s_per_gib_total | 77.60 | 74.18 | -3.42 | -4.4% | 4.4% | [-6.06; -2.27] | không phân biệt được | 0.000182 |
| N4-loss0: quic-conns → quic | chunk_wait_p95_ms | 6.2 | 6.2 | -0.0 | -0.5% | 0.5% | [-0.9; 0.7] | không phân biệt được | 0.91 |
| N8-loss0: quic-conns → quic | t_total_ms | 1 976 | 1 956 | -19.8 | -1.0% | 1.0% | [-21.4; -15.2] | không phân biệt được | 0.000183 |
| N8-loss0: quic-conns → quic | t_setup_ms | 94.0 | 94.7 | 0.6 | 0.7% | -0.7% | [-1.2; 1.9] | không phân biệt được | 0.678 |
| N8-loss0: quic-conns → quic | goodput_data_mbit | 94.8 | 94.7 | -0.1 | -0.1% | -0.1% | [-0.2; -0.0] | không phân biệt được | 0.0311 |
| N8-loss0: quic-conns → quic | cpu_s_per_gib_total | 81.10 | 73.59 | -7.51 | -9.3% | 9.3% | [-8.82; -5.70] | khác biệt: B tốt hơn | 0.000183 |
| N8-loss0: quic-conns → quic | chunk_wait_p95_ms | 7.4 | 12.6 | 5.2 | 70.0% | -70.0% | [2.1; 7.1] | khác biệt: B kém hơn | 0.000769 |
| N16-loss0: quic-conns → quic | t_total_ms | 1 992 | 1 957 | -34.6 | -1.7% | 1.7% | [-39.7; -33.1] | không phân biệt được | 0.000183 |
| N16-loss0: quic-conns → quic | t_setup_ms | 94.2 | 94.6 | 0.4 | 0.4% | -0.4% | [-1.0; 1.7] | không phân biệt được | 0.791 |
| N16-loss0: quic-conns → quic | goodput_data_mbit | 94.7 | 94.7 | 0.0 | 0.0% | 0.0% | [-0.0; 0.1] | không phân biệt được | 0.256 |
| N16-loss0: quic-conns → quic | cpu_s_per_gib_total | 86.05 | 75.15 | -10.90 | -12.7% | 12.7% | [-13.29; -9.14] | khác biệt: B tốt hơn | 0.000183 |
| N16-loss0: quic-conns → quic | chunk_wait_p95_ms | 7.5 | 21.0 | 13.5 | 179.5% | -179.5% | [9.0; 16.7] | khác biệt: B kém hơn | 0.000183 |
| N32-loss0: quic-conns → quic | t_total_ms | 2 039 | 1 959 | -80.1 | -3.9% | 3.9% | [-86.2; -76.3] | không phân biệt được | 0.000183 |
| N32-loss0: quic-conns → quic | t_setup_ms | 94.2 | 94.3 | 0.1 | 0.1% | -0.1% | [-1.0; 0.4] | không phân biệt được | 0.85 |
| N32-loss0: quic-conns → quic | goodput_data_mbit | 94.5 | 94.7 | 0.2 | 0.2% | 0.2% | [0.2; 0.5] | không phân biệt được | 0.000183 |
| N32-loss0: quic-conns → quic | cpu_s_per_gib_total | 94.30 | 75.86 | -18.45 | -19.6% | 19.6% | [-19.85; -17.31] | khác biệt: B tốt hơn | 0.000183 |
| N32-loss0: quic-conns → quic | chunk_wait_p95_ms | 7.6 | 8.7 | 1.2 | 15.7% | -15.7% | [0.7; 9.4] | khác biệt: B kém hơn | 0.00283 |
| N1-loss1: quic-conns → quic | t_total_ms | 9 468 | 8 978 | -489.6 | -5.2% | 5.2% | [-930.3; 418.7] | không phân biệt được | 0.345 |
| N1-loss1: quic-conns → quic | t_setup_ms | 95.0 | 94.4 | -0.6 | -0.6% | 0.6% | [-1.7; 0.1] | không phân biệt được | 0.121 |
| N1-loss1: quic-conns → quic | goodput_data_mbit | 18.1 | 19.1 | 1.0 | 5.4% | 5.4% | [-0.9; 1.9] | không phân biệt được | 0.473 |
| N1-loss1: quic-conns → quic | cpu_s_per_gib_total | 91.43 | 89.91 | -1.53 | -1.7% | 1.7% | [-2.90; 1.10] | không phân biệt được | 0.623 |
| N1-loss1: quic-conns → quic | chunk_wait_p95_ms | 27.0 | 25.9 | -1.1 | -4.2% | 4.2% | [-4.3; 1.3] | không phân biệt được | 0.241 |
| N2-loss1: quic-conns → quic | t_total_ms | 4 838 | 9 487 | 4 649 | 96.1% | -96.1% | [3 970; 5 059] | khác biệt: B kém hơn | 0.000183 |
| N2-loss1: quic-conns → quic | t_setup_ms | 94.3 | 94.1 | -0.2 | -0.2% | 0.2% | [-1.4; 0.5] | không phân biệt được | 0.385 |
| N2-loss1: quic-conns → quic | goodput_data_mbit | 36.3 | 18.0 | -18.3 | -50.3% | -50.3% | [-19.5; -16.8] | khác biệt: B kém hơn | 0.000183 |
| N2-loss1: quic-conns → quic | cpu_s_per_gib_total | 83.59 | 91.06 | 7.47 | 8.9% | -8.9% | [4.66; 9.27] | khác biệt: B kém hơn | 0.000183 |
| N2-loss1: quic-conns → quic | chunk_wait_p95_ms | 16.4 | 31.4 | 15.0 | 91.4% | -91.4% | [14.3; 18.6] | khác biệt: B kém hơn | 0.000183 |
| N4-loss1: quic-conns → quic | t_total_ms | 2 482 | 9 199 | 6 717 | 270.6% | -270.6% | [5 954; 7 082] | khác biệt: B kém hơn | 0.000183 |
| N4-loss1: quic-conns → quic | t_setup_ms | 94.6 | 94.2 | -0.4 | -0.4% | 0.4% | [-1.2; 1.0] | không phân biệt được | 0.734 |
| N4-loss1: quic-conns → quic | goodput_data_mbit | 73.5 | 18.7 | -54.8 | -74.6% | -74.6% | [-58.7; -50.5] | khác biệt: B kém hơn | 0.000183 |
| N4-loss1: quic-conns → quic | cpu_s_per_gib_total | 79.11 | 89.88 | 10.76 | 13.6% | -13.6% | [8.47; 12.94] | khác biệt: B kém hơn | 0.000183 |
| N4-loss1: quic-conns → quic | chunk_wait_p95_ms | 9.4 | 37.6 | 28.1 | 298.2% | -298.2% | [22.9; 33.6] | khác biệt: B kém hơn | 0.000183 |
| N8-loss1: quic-conns → quic | t_total_ms | 2 056 | 9 467 | 7 410 | 360.3% | -360.3% | [6 831; 7 539] | khác biệt: B kém hơn | 0.000183 |
| N8-loss1: quic-conns → quic | t_setup_ms | 94.0 | 94.9 | 0.9 | 1.0% | -1.0% | [0.1; 2.0] | không phân biệt được | 0.0257 |
| N8-loss1: quic-conns → quic | goodput_data_mbit | 90.7 | 18.1 | -72.7 | -80.1% | -80.1% | [-74.1; -71.1] | khác biệt: B kém hơn | 0.000183 |
| N8-loss1: quic-conns → quic | cpu_s_per_gib_total | 80.06 | 89.95 | 9.88 | 12.3% | -12.3% | [7.77; 11.75] | khác biệt: B kém hơn | 0.000183 |
| N8-loss1: quic-conns → quic | chunk_wait_p95_ms | 8.0 | 68.0 | 60.0 | 752.2% | -752.2% | [49.3; 66.7] | khác biệt: B kém hơn | 0.000183 |
| N16-loss1: quic-conns → quic | t_total_ms | 2 044 | 9 226 | 7 182 | 351.4% | -351.4% | [6 571; 7 552] | khác biệt: B kém hơn | 0.000183 |
| N16-loss1: quic-conns → quic | t_setup_ms | 94.0 | 94.1 | 0.1 | 0.1% | -0.1% | [-0.8; 0.8] | không phân biệt được | 0.97 |
| N16-loss1: quic-conns → quic | goodput_data_mbit | 92.5 | 18.6 | -73.9 | -79.9% | -79.9% | [-74.9; -72.4] | khác biệt: B kém hơn | 0.000183 |
| N16-loss1: quic-conns → quic | cpu_s_per_gib_total | 84.16 | 89.35 | 5.19 | 6.2% | -6.2% | [2.55; 6.83] | khác biệt: B kém hơn | 0.00171 |
| N16-loss1: quic-conns → quic | chunk_wait_p95_ms | 8.1 | 87.9 | 79.7 | 980.4% | -980.4% | [73.9; 84.0] | khác biệt: B kém hơn | 0.000183 |
| N32-loss1: quic-conns → quic | t_total_ms | 2 150 | 9 332 | 7 181 | 334.0% | -334.0% | [6 770; 7 598] | khác biệt: B kém hơn | 0.000183 |
| N32-loss1: quic-conns → quic | t_setup_ms | 94.4 | 94.4 | -0.0 | -0.0% | 0.0% | [-22.2; 1.0] | không phân biệt được | 0.521 |
| N32-loss1: quic-conns → quic | goodput_data_mbit | 91.4 | 18.4 | -73.0 | -79.9% | -79.9% | [-74.6; -71.0] | khác biệt: B kém hơn | 0.000183 |
| N32-loss1: quic-conns → quic | cpu_s_per_gib_total | 91.64 | 93.61 | 1.96 | 2.1% | -2.1% | [-1.30; 3.40] | không phân biệt được | 0.385 |
| N32-loss1: quic-conns → quic | chunk_wait_p95_ms | 8.3 | 67.4 | 59.0 | 709.1% | -709.1% | [49.1; 84.4] | khác biệt: B kém hơn | 0.000183 |
| baseline: N1-loss1 → N4-loss1 | t_total_ms | 14 980 | 5 085 | -9 896 | -66.1% | 66.1% | [-10 739; -9 444] | khác biệt: B tốt hơn | 0.000183 |
| baseline: N1-loss1 → N4-loss1 | t_setup_ms | 134.3 | 134.2 | -0.1 | -0.1% | 0.1% | [-5.6; 0.8] | không phân biệt được | 0.473 |
| baseline: N1-loss1 → N4-loss1 | goodput_data_mbit | 11.4 | 35.4 | 24.0 | 211.2% | 211.2% | [20.9; 29.8] | khác biệt: B tốt hơn | 0.000183 |
| baseline: N1-loss1 → N4-loss1 | cpu_s_per_gib_total | 28.74 | 22.96 | -5.78 | -20.1% | 20.1% | [-6.54; -4.72] | khác biệt: B tốt hơn | 0.000183 |
| baseline: N1-loss1 → N4-loss1 | chunk_wait_p95_ms | 41.4 | 20.7 | -20.6 | -49.8% | 49.8% | [-24.4; -19.8] | khác biệt: B tốt hơn | 0.000183 |
| quic: N1-loss1 → N4-loss1 | t_total_ms | 8 978 | 9 199 | 220.3 | 2.5% | -2.5% | [-828.2; 653.9] | không phân biệt được | 1 |
| quic: N1-loss1 → N4-loss1 | t_setup_ms | 94.4 | 94.2 | -0.2 | -0.2% | 0.2% | [-0.8; 1.1] | không phân biệt được | 0.91 |
| quic: N1-loss1 → N4-loss1 | goodput_data_mbit | 19.1 | 18.7 | -0.4 | -2.2% | -2.2% | [-1.4; 1.8] | không phân biệt được | 1 |
| quic: N1-loss1 → N4-loss1 | cpu_s_per_gib_total | 89.91 | 89.88 | -0.03 | -0.0% | 0.0% | [-3.38; 2.04] | không phân biệt được | 0.571 |
| quic: N1-loss1 → N4-loss1 | chunk_wait_p95_ms | 25.9 | 37.6 | 11.7 | 45.2% | -45.2% | [5.9; 17.6] | khác biệt: B kém hơn | 0.000246 |
| quic-conns: N1-loss1 → N4-loss1 | t_total_ms | 9 468 | 2 482 | -6 986 | -73.8% | 73.8% | [-7 378; -6 314] | khác biệt: B tốt hơn | 0.000183 |
| quic-conns: N1-loss1 → N4-loss1 | t_setup_ms | 95.0 | 94.6 | -0.4 | -0.4% | 0.4% | [-1.6; 0.5] | không phân biệt được | 0.345 |
| quic-conns: N1-loss1 → N4-loss1 | goodput_data_mbit | 18.1 | 73.5 | 55.4 | 306.0% | 306.0% | [51.3; 59.2] | khác biệt: B tốt hơn | 0.000183 |
| quic-conns: N1-loss1 → N4-loss1 | cpu_s_per_gib_total | 91.43 | 79.11 | -12.32 | -13.5% | 13.5% | [-13.69; -10.35] | khác biệt: B tốt hơn | 0.000183 |
| quic-conns: N1-loss1 → N4-loss1 | chunk_wait_p95_ms | 27.0 | 9.4 | -17.6 | -65.1% | 65.1% | [-20.4; -16.3] | khác biệt: B tốt hơn | 0.000183 |
| baseline: N1-loss0 → N4-loss0 | t_total_ms | 2 013 | 1 996 | -16.9 | -0.8% | 0.8% | [-18.0; -16.4] | không phân biệt được | 0.00283 |
| baseline: N1-loss0 → N4-loss0 | t_setup_ms | 134.7 | 134.7 | 0.0 | 0.0% | -0.0% | [-0.5; 0.9] | không phân biệt được | 0.734 |
| baseline: N1-loss0 → N4-loss0 | goodput_data_mbit | 94.3 | 95.2 | 0.9 | 1.0% | 1.0% | [0.9; 0.9] | không phân biệt được | 0.00252 |
| baseline: N1-loss0 → N4-loss0 | cpu_s_per_gib_total | 20.34 | 21.27 | 0.93 | 4.6% | -4.6% | [0.32; 1.51] | không phân biệt được | 0.0022 |
| baseline: N1-loss0 → N4-loss0 | chunk_wait_p95_ms | 2.8 | 3.9 | 1.1 | 37.2% | -37.2% | [0.6; 1.5] | khác biệt: B kém hơn | 0.000183 |
| quic: N1-loss0 → N4-loss0 | t_total_ms | 1 957 | 1 956 | -1.1 | -0.1% | 0.1% | [-2.2; 0.5] | không phân biệt được | 0.121 |
| quic: N1-loss0 → N4-loss0 | t_setup_ms | 94.7 | 94.0 | -0.6 | -0.7% | 0.7% | [-1.7; 0.6] | không phân biệt được | 0.345 |
| quic: N1-loss0 → N4-loss0 | goodput_data_mbit | 94.7 | 94.7 | 0.0 | 0.0% | 0.0% | [0.0; 0.0] | không phân biệt được | 0.000853 |
| quic: N1-loss0 → N4-loss0 | cpu_s_per_gib_total | 73.46 | 74.18 | 0.72 | 1.0% | -1.0% | [-0.68; 3.13] | không phân biệt được | 0.212 |
| quic: N1-loss0 → N4-loss0 | chunk_wait_p95_ms | 2.9 | 6.2 | 3.3 | 115.3% | -115.3% | [2.6; 4.0] | khác biệt: B kém hơn | 0.000183 |
| quic-conns: N1-loss0 → N4-loss0 | t_total_ms | 1 969 | 1 964 | -4.8 | -0.2% | 0.2% | [-6.6; -3.7] | không phân biệt được | 0.000183 |
| quic-conns: N1-loss0 → N4-loss0 | t_setup_ms | 94.4 | 94.1 | -0.3 | -0.3% | 0.3% | [-1.1; 0.7] | không phân biệt được | 0.678 |
| quic-conns: N1-loss0 → N4-loss0 | goodput_data_mbit | 94.6 | 95.1 | 0.4 | 0.5% | 0.5% | [0.4; 0.4] | không phân biệt được | 0.000181 |
| quic-conns: N1-loss0 → N4-loss0 | cpu_s_per_gib_total | 73.54 | 77.60 | 4.07 | 5.5% | -5.5% | [3.04; 6.45] | khác biệt: B kém hơn | 0.000183 |
| quic-conns: N1-loss0 → N4-loss0 | chunk_wait_p95_ms | 2.9 | 6.2 | 3.3 | 116.0% | -116.0% | [3.3; 3.4] | khác biệt: B kém hơn | 0.000183 |

## Kiểm tra mô phỏng mạng trước khi đo

| Batch / điểm | RTT danh định | RTT đo (min ping) | sai số | delay/chặng | iperf3 TCP (Mbit/s) | UDP mất (iperf3) | netem rơi |
|---|---|---|---|---|---|---|---|
| 20261217-131137 / N8-loss0 | 20.0 | 20.126 | 0.63% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261217-131137 / N16-loss0 | 20.0 | 20.119 | 0.59% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261217-131137 / N32-loss1 | 20.0 | 20.116 | 0.58% | 5.0000 | 17.5 | 1.09% | 1.09% |
| 20261217-131137 / N32-loss0 | 20.0 | 20.129 | 0.64% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261217-131137 / N2-loss1 | 20.0 | 20.096 | 0.48% | 5.0000 | 12.2 | 1.06% | 1.06% |
| 20261217-131137 / N4-loss0 | 20.0 | 20.121 | 0.61% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261217-131137 / N1-loss0 | 20.0 | 20.103 | 0.52% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261217-131137 / N2-loss0 | 20.0 | 20.146 | 0.73% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261217-131137 / N4-loss1 | 20.0 | 20.123 | 0.61% | 5.0000 | 9.8 | 0.94% | 0.94% |
| 20261217-131137 / N8-loss1 | 20.0 | 20.123 | 0.61% | 5.0000 | 14.7 | 1.05% | 1.04% |
| 20261217-131137 / N1-loss1 | 20.0 | 20.119 | 0.59% | 5.0000 | 15.7 | 0.97% | 0.97% |
| 20261217-131137 / N16-loss1 | 20.0 | 20.142 | 0.71% | 5.0000 | 10.8 | 1.03% | 1.03% |

