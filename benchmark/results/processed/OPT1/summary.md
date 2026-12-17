# OPT1 — Speed changes of 17/12: packet loss on leg 2

*Sinh tự động bởi `benchmark/analysis/analyze.py` lúc 2026-12-17T03:13:06+00:00 từ batch 20261217-024207. Không sửa tay: chạy lại `make analyze`.*

Trung vị kèm khoảng tin cậy 95% bootstrap của trung vị (10 000 lần lấy mẫu lại). Lượt khởi động và lượt đo CPU profile không tính. Lượt lỗi được đếm nhưng không vào thống kê. Lượt bị máy chủ làm xáo trộn (đồng hồ, cấu hình ghi đĩa, nguồn điện) không tính vào cột thành công/đo và được liệt kê dưới bảng.

**Ghi chú cấu hình**

- Same lab and operating points as E3 (a subset). quic-reno is the same croc-quic binary with CROC_CONGESTION_FLOWS=1 and CROC_LEGACY_RELAY_HANDSHAKE=1, i.e. croc-quic before the changes; quic emulates 4 Reno flows and admits clients directly over TLS.

## Từng ô (điểm × hệ thống)

| Điểm | Hệ thống | thành công/đo | Tổng (ms) | CI95 | CV | Setup T0→T3 (ms) | CI95 | Goodput dữ liệu (Mbit/s) | CI95 | CPU tổng (CPU-s/GiB) | RSS nhận (MiB) | chờ chunk P95 (ms) |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| default | baseline | 10/10 | 2 009 | [1 998; 2 064] | 2.5% | 134.1 | [133.4; 135.0] | 94.5 | [91.5; 95.2] | 14.25 | 34.5 | 3.95 |
| default | quic | 10/10 | 1 938 | [1 936; 1 939] | 0.1% | 75.7 | [75.1; 76.3] | 94.7 | [94.7; 94.8] | 37.43 | 34.5 | 6.63 |
| default | quic-reno | 10/10 | 1 957 | [1 956; 1 957] | 0.1% | 94.7 | [93.9; 95.1] | 94.7 | [94.7; 94.7] | 38.03 | 34.5 | 7.43 |
| loss_pct=0.5 | baseline | 10/10 | 2 559 | [2 269; 2 748] | 16.0% | 135.1 | [134.7; 135.6] | 74.0 | [69.7; 83.3] | 15.26 | 34.5 | 9.96 |
| loss_pct=0.5 | quic | 10/10 | 1 938 | [1 937; 1 947] | 1.9% | 75.1 | [74.9; 75.6] | 94.7 | [94.2; 94.7] | 36.97 | 34.5 | 7.11 |
| loss_pct=0.5 | quic-reno | 10/10 | 2 630 | [2 364; 3 530] | 22.7% | 94.7 | [94.0; 95.5] | 68.6 | [50.2; 77.1] | 47.81 | 34.5 | 11.14 |
| loss_pct=1 | baseline | 10/10 | 3 133 | [2 970; 3 444] | 14.7% | 134.6 | [134.0; 135.1] | 57.9 | [52.3; 61.9] | 16.49 | 34.5 | 12.27 |
| loss_pct=1 | quic | 10/10 | 2 049 | [1 965; 2 084] | 3.8% | 75.4 | [74.8; 77.4] | 89.0 | [87.4; 93.3] | 39.23 | 34.5 | 8.77 |
| loss_pct=1 | quic-reno | 10/10 | 4 858 | [4 219; 5 634] | 14.6% | 95.5 | [94.8; 95.9] | 35.9 | [30.8; 41.6] | 56.26 | 34.5 | 21.51 |
| loss_pct=2 | baseline | 10/10 | 5 207 | [4 674; 5 740] | 14.2% | 135.0 | [134.5; 135.5] | 36.2 | [33.3; 38.4] | 18.31 | 34.5 | 20.06 |
| loss_pct=2 | quic | 10/10 | 2 015 | [1 972; 2 094] | 8.8% | 75.6 | [74.8; 75.9] | 90.7 | [87.0; 93.4] | 37.47 | 34.5 | 9.33 |
| loss_pct=2 | quic-reno | 10/10 | 8 017 | [6 913; 8 644] | 13.2% | 95.5 | [95.0; 95.7] | 21.5 | [19.8; 25.1] | 63.41 | 34.5 | 33.64 |
| loss_pct=5 | baseline | 10/10 | 12 164 | [10 306; 12 590] | 14.1% | 134.9 | [133.8; 345.3] | 15.2 | [14.3; 17.2] | 22.41 | 34.5 | 43.78 |
| loss_pct=5 | quic | 10/10 | 3 938 | [3 743; 4 053] | 4.6% | 75.1 | [74.7; 75.5] | 45.1 | [43.3; 47.3] | 53.58 | 34.5 | 17.92 |
| loss_pct=5 | quic-reno | 10/10 | 13 074 | [12 666; 13 293] | 4.0% | 95.4 | [94.7; 97.4] | 13.1 | [12.8; 13.4] | 69.62 | 34.5 | 50.59 |
| rtt100-loss0 | baseline | 10/10 | 3 207 | [3 133; 4 169] | 16.8% | 576.0 | [575.5; 576.8] | 77.3 | [53.5; 80.0] | 14.81 | 34.5 | 4.39 |
| rtt100-loss0 | quic | 10/10 | 2 639 | [2 637; 2 639] | 0.0% | 315.6 | [315.4; 316.2] | 87.9 | [87.9; 87.9] | 41.40 | 34.5 | 7.13 |
| rtt100-loss0 | quic-reno | 10/10 | 2 697 | [2 697; 2 699] | 0.0% | 376.0 | [375.3; 376.7] | 87.9 | [87.8; 87.9] | 42.71 | 34.5 | 6.68 |
| rtt100-loss1 | baseline | 10/10 | 14 178 | [13 060; 14 917] | 13.7% | 575.6 | [574.8; 575.9] | 12.8 | [12.1; 14.4] | 21.77 | 34.5 | 65.98 |
| rtt100-loss1 | quic | 10/10 | 8 168 | [6 857; 8 911] | 16.8% | 316.3 | [315.8; 316.8] | 22.6 | [20.6; 27.8] | 76.60 | 34.5 | 38.96 |
| rtt100-loss1 | quic-reno | 10/10 | 29 794 | [29 028; 31 528] | 5.6% | 375.6 | [375.4; 377.0] | 5.8 | [5.5; 5.9] | 106.90 | 34.5 | 126.05 |

**CPU của cả máy trong lượt đo** (`host_cpu`: phần trăm thời gian CPU của mọi CPU cộng lại; iowait là lúc CPU rảnh mà còn I/O đĩa đang chờ; steal là lúc hypervisor giữ vCPU lại). Cột cuối chỉ kết luận khi mọi batch chạy với các nút dùng chung mọi CPU; khi mỗi nút có CPU riêng thì ghi —.

| Điểm | Hệ thống | bận, trung vị (%) | bận, lớn nhất (%) | iowait, trung vị (%) | steal, lớn nhất (%) | CPU là giới hạn (bận, trung vị ≥ 90%) |
|---|---|---|---|---|---|---|
| default | baseline | 8.7 | 10.4 | 0.0 | 0.23 | không |
| default | quic | 19.2 | 20.1 | 0.0 | 0.25 | không |
| default | quic-reno | 18.8 | 20.1 | 0.0 | 0.25 | không |
| loss_pct=0.5 | baseline | 7.3 | 9.5 | 0.0 | 0.22 | không |
| loss_pct=0.5 | quic | 18.5 | 21.8 | 0.0 | 0.25 | không |
| loss_pct=0.5 | quic-reno | 17.1 | 20.2 | 0.0 | 0.14 | không |
| loss_pct=1 | baseline | 6.4 | 7.7 | 0.0 | 0.16 | không |
| loss_pct=1 | quic | 18.5 | 21.2 | 0.0 | 0.22 | không |
| loss_pct=1 | quic-reno | 11.1 | 12.9 | 0.0 | 0.12 | không |
| loss_pct=2 | baseline | 4.3 | 5.6 | 0.0 | 0.09 | không |
| loss_pct=2 | quic | 17.9 | 19.6 | 0.0 | 0.25 | không |
| loss_pct=2 | quic-reno | 7.7 | 9.3 | 0.0 | 0.08 | không |
| loss_pct=5 | baseline | 2.3 | 2.9 | 0.0 | 0.04 | không |
| loss_pct=5 | quic | 13.3 | 13.9 | 0.0 | 0.14 | không |
| loss_pct=5 | quic-reno | 5.1 | 5.5 | 0.0 | 0.04 | không |
| rtt100-loss0 | baseline | 5.2 | 6.1 | 0.0 | 0.14 | không |
| rtt100-loss0 | quic | 14.8 | 16.6 | 0.0 | 0.18 | không |
| rtt100-loss0 | quic-reno | 14.5 | 15.4 | 0.0 | 0.17 | không |
| rtt100-loss1 | baseline | 2.0 | 2.5 | 0.0 | 0.05 | không |
| rtt100-loss1 | quic | 9.2 | 11.4 | 0.0 | 0.09 | không |
| rtt100-loss1 | quic-reno | 3.4 | 3.8 | 0.0 | 0.03 | không |

## So sánh A → B

Δ = trung vị B − trung vị A; "lợi ích của B" theo quy ước của đặc tả (dương là B tốt hơn: Δt = (tA − tB)/tA với thời gian, Δg = (gB − gA)/gA với goodput). CI95 của Δ bằng bootstrap độc lập từng nhóm. "Khác biệt" khi CI loại trừ 0 và |Δ| ≥ 5% trung vị A. p Mann–Whitney chỉ để tham khảo.

| So sánh | Chỉ số | A | B | Δ = B − A | Δ% | lợi ích của B | CI95 của Δ | Kết luận | p (MW) |
|---|---|---|---|---|---|---|---|---|---|
| default: quic-reno → quic | t_total_ms | 1 957 | 1 938 | -18.6 | -1.0% | 1.0% | [-20.2; -17.1] | không phân biệt được | 0.000183 |
| default: quic-reno → quic | t_setup_ms | 94.7 | 75.7 | -19.0 | -20.1% | 20.1% | [-19.6; -18.0] | khác biệt: B tốt hơn | 0.000183 |
| default: quic-reno → quic | goodput_data_mbit | 94.7 | 94.7 | 0.0 | 0.0% | 0.0% | [0.0; 0.1] | không phân biệt được | 0.0281 |
| default: quic-reno → quic | cpu_s_per_gib_total | 38.03 | 37.43 | -0.60 | -1.6% | 1.6% | [-2.00; 0.44] | không phân biệt được | 0.273 |
| default: quic-reno → quic | chunk_wait_p95_ms | 7.4 | 6.6 | -0.8 | -10.7% | 10.7% | [-1.5; -0.0] | khác biệt: B tốt hơn | 0.0376 |
| loss_pct=0.5: quic-reno → quic | t_total_ms | 2 630 | 1 938 | -691.5 | -26.3% | 26.3% | [-1 592; -424.8] | khác biệt: B tốt hơn | 0.000246 |
| loss_pct=0.5: quic-reno → quic | t_setup_ms | 94.7 | 75.1 | -19.7 | -20.8% | 20.8% | [-20.5; -18.7] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=0.5: quic-reno → quic | goodput_data_mbit | 68.6 | 94.7 | 26.1 | 38.0% | 38.0% | [17.4; 44.6] | khác biệt: B tốt hơn | 0.00044 |
| loss_pct=0.5: quic-reno → quic | cpu_s_per_gib_total | 47.81 | 36.97 | -10.84 | -22.7% | 22.7% | [-14.58; -6.99] | khác biệt: B tốt hơn | 0.00033 |
| loss_pct=0.5: quic-reno → quic | chunk_wait_p95_ms | 11.1 | 7.1 | -4.0 | -36.2% | 36.2% | [-8.4; -2.0] | khác biệt: B tốt hơn | 0.000769 |
| loss_pct=1: quic-reno → quic | t_total_ms | 4 858 | 2 049 | -2 808 | -57.8% | 57.8% | [-3 622; -2 160] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=1: quic-reno → quic | t_setup_ms | 95.5 | 75.4 | -20.1 | -21.1% | 21.1% | [-20.8; -18.1] | khác biệt: B tốt hơn | 0.00283 |
| loss_pct=1: quic-reno → quic | goodput_data_mbit | 35.9 | 89.0 | 53.1 | 147.7% | 147.7% | [47.2; 60.5] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=1: quic-reno → quic | cpu_s_per_gib_total | 56.26 | 39.23 | -17.03 | -30.3% | 30.3% | [-22.30; -15.00] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=1: quic-reno → quic | chunk_wait_p95_ms | 21.5 | 8.8 | -12.7 | -59.2% | 59.2% | [-15.2; -11.4] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=2: quic-reno → quic | t_total_ms | 8 017 | 2 015 | -6 003 | -74.9% | 74.9% | [-6 595; -4 888] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=2: quic-reno → quic | t_setup_ms | 95.5 | 75.6 | -19.9 | -20.8% | 20.8% | [-20.7; -19.3] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=2: quic-reno → quic | goodput_data_mbit | 21.5 | 90.7 | 69.3 | 322.6% | 322.6% | [64.1; 72.3] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=2: quic-reno → quic | cpu_s_per_gib_total | 63.41 | 37.47 | -25.94 | -40.9% | 40.9% | [-29.06; -21.95] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=2: quic-reno → quic | chunk_wait_p95_ms | 33.6 | 9.3 | -24.3 | -72.3% | 72.3% | [-26.3; -22.1] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=5: quic-reno → quic | t_total_ms | 13 074 | 3 938 | -9 136 | -69.9% | 69.9% | [-9 442; -8 701] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=5: quic-reno → quic | t_setup_ms | 95.4 | 75.1 | -20.3 | -21.3% | 21.3% | [-22.4; -19.4] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=5: quic-reno → quic | goodput_data_mbit | 13.1 | 45.1 | 32.1 | 245.5% | 245.5% | [30.1; 34.0] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=5: quic-reno → quic | cpu_s_per_gib_total | 69.62 | 53.58 | -16.05 | -23.1% | 23.1% | [-20.07; -13.00] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=5: quic-reno → quic | chunk_wait_p95_ms | 50.6 | 17.9 | -32.7 | -64.6% | 64.6% | [-39.8; -27.2] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss0: quic-reno → quic | t_total_ms | 2 697 | 2 639 | -59.0 | -2.2% | 2.2% | [-60.3; -58.1] | không phân biệt được | 0.000183 |
| rtt100-loss0: quic-reno → quic | t_setup_ms | 376.0 | 315.6 | -60.4 | -16.1% | 16.1% | [-61.1; -59.4] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss0: quic-reno → quic | goodput_data_mbit | 87.9 | 87.9 | 0.0 | 0.0% | 0.0% | [-0.0; 0.0] | không phân biệt được | 0.0751 |
| rtt100-loss0: quic-reno → quic | cpu_s_per_gib_total | 42.71 | 41.40 | -1.31 | -3.1% | 3.1% | [-2.98; 1.39] | không phân biệt được | 0.427 |
| rtt100-loss0: quic-reno → quic | chunk_wait_p95_ms | 6.7 | 7.1 | 0.5 | 6.9% | -6.9% | [-0.6; 1.0] | không phân biệt được | 0.212 |
| rtt100-loss1: quic-reno → quic | t_total_ms | 29 794 | 8 168 | -21 626 | -72.6% | 72.6% | [-23 757; -20 442] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss1: quic-reno → quic | t_setup_ms | 375.6 | 316.3 | -59.3 | -15.8% | 15.8% | [-60.6; -58.7] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss1: quic-reno → quic | goodput_data_mbit | 5.8 | 22.6 | 16.8 | 290.3% | 290.3% | [14.8; 21.9] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss1: quic-reno → quic | cpu_s_per_gib_total | 106.90 | 76.60 | -30.31 | -28.4% | 28.4% | [-36.26; -24.76] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss1: quic-reno → quic | chunk_wait_p95_ms | 126.0 | 39.0 | -87.1 | -69.1% | 69.1% | [-98.1; -65.2] | khác biệt: B tốt hơn | 0.000183 |
| default: baseline → quic | t_total_ms | 2 009 | 1 938 | -71.4 | -3.6% | 3.6% | [-135.4; -60.0] | không phân biệt được | 0.000183 |
| default: baseline → quic | t_setup_ms | 134.1 | 75.7 | -58.4 | -43.6% | 43.6% | [-59.5; -57.5] | khác biệt: B tốt hơn | 0.000183 |
| default: baseline → quic | goodput_data_mbit | 94.5 | 94.7 | 0.3 | 0.3% | 0.3% | [-0.4; 3.5] | không phân biệt được | 0.472 |
| default: baseline → quic | cpu_s_per_gib_total | 14.25 | 37.43 | 23.19 | 162.7% | -162.7% | [21.77; 24.35] | khác biệt: B kém hơn | 0.000183 |
| default: baseline → quic | chunk_wait_p95_ms | 4.0 | 6.6 | 2.7 | 67.9% | -67.9% | [2.1; 2.9] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=0.5: baseline → quic | t_total_ms | 2 559 | 1 938 | -621.0 | -24.3% | 24.3% | [-809.9; -326.8] | khác biệt: B tốt hơn | 0.000246 |
| loss_pct=0.5: baseline → quic | t_setup_ms | 135.1 | 75.1 | -60.0 | -44.4% | 44.4% | [-60.6; -59.2] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=0.5: baseline → quic | goodput_data_mbit | 74.0 | 94.7 | 20.7 | 28.0% | 28.0% | [11.5; 24.7] | khác biệt: B tốt hơn | 0.00033 |
| loss_pct=0.5: baseline → quic | cpu_s_per_gib_total | 15.26 | 36.97 | 21.71 | 142.3% | -142.3% | [20.23; 24.33] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=0.5: baseline → quic | chunk_wait_p95_ms | 10.0 | 7.1 | -2.9 | -28.6% | 28.6% | [-4.2; 0.6] | không phân biệt được | 0.121 |
| loss_pct=1: baseline → quic | t_total_ms | 3 133 | 2 049 | -1 084 | -34.6% | 34.6% | [-1 403; -896.8] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=1: baseline → quic | t_setup_ms | 134.6 | 75.4 | -59.2 | -44.0% | 44.0% | [-60.1; -57.2] | khác biệt: B tốt hơn | 0.00283 |
| loss_pct=1: baseline → quic | goodput_data_mbit | 57.9 | 89.0 | 31.2 | 53.9% | 53.9% | [27.0; 38.7] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=1: baseline → quic | cpu_s_per_gib_total | 16.49 | 39.23 | 22.74 | 137.9% | -137.9% | [19.84; 24.07] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=1: baseline → quic | chunk_wait_p95_ms | 12.3 | 8.8 | -3.5 | -28.5% | 28.5% | [-6.4; -2.6] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=2: baseline → quic | t_total_ms | 5 207 | 2 015 | -3 192 | -61.3% | 61.3% | [-3 751; -2 604] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=2: baseline → quic | t_setup_ms | 135.0 | 75.6 | -59.4 | -44.0% | 44.0% | [-60.4; -58.8] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=2: baseline → quic | goodput_data_mbit | 36.2 | 90.7 | 54.6 | 150.8% | 150.8% | [50.4; 58.2] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=2: baseline → quic | cpu_s_per_gib_total | 18.31 | 37.47 | 19.16 | 104.7% | -104.7% | [17.46; 21.29] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=2: baseline → quic | chunk_wait_p95_ms | 20.1 | 9.3 | -10.7 | -53.5% | 53.5% | [-13.2; -9.4] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=5: baseline → quic | t_total_ms | 12 164 | 3 938 | -8 226 | -67.6% | 67.6% | [-8 684; -6 348] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=5: baseline → quic | t_setup_ms | 134.9 | 75.1 | -59.8 | -44.3% | 44.3% | [-270.3; -58.5] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=5: baseline → quic | goodput_data_mbit | 15.2 | 45.1 | 29.9 | 196.8% | 196.8% | [27.2; 31.9] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=5: baseline → quic | cpu_s_per_gib_total | 22.41 | 53.58 | 31.17 | 139.1% | -139.1% | [27.90; 33.36] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=5: baseline → quic | chunk_wait_p95_ms | 43.8 | 17.9 | -25.9 | -59.1% | 59.1% | [-34.1; -22.8] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss0: baseline → quic | t_total_ms | 3 207 | 2 639 | -568.5 | -17.7% | 17.7% | [-1 531; -494.8] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss0: baseline → quic | t_setup_ms | 576.0 | 315.6 | -260.4 | -45.2% | 45.2% | [-261.2; -259.7] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss0: baseline → quic | goodput_data_mbit | 77.3 | 87.9 | 10.6 | 13.7% | 13.7% | [7.8; 34.3] | khác biệt: B tốt hơn | 0.000181 |
| rtt100-loss0: baseline → quic | cpu_s_per_gib_total | 14.81 | 41.40 | 26.59 | 179.6% | -179.6% | [25.02; 29.15] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss0: baseline → quic | chunk_wait_p95_ms | 4.4 | 7.1 | 2.7 | 62.6% | -62.6% | [-14.9; 3.4] | không phân biệt được | 0.14 |
| rtt100-loss1: baseline → quic | t_total_ms | 14 178 | 8 168 | -6 010 | -42.4% | 42.4% | [-7 321; -4 559] | khác biệt: B tốt hơn | 0.000246 |
| rtt100-loss1: baseline → quic | t_setup_ms | 575.6 | 316.3 | -259.2 | -45.0% | 45.0% | [-259.8; -258.2] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss1: baseline → quic | goodput_data_mbit | 12.8 | 22.6 | 9.8 | 76.9% | 76.9% | [7.0; 14.7] | khác biệt: B tốt hơn | 0.00033 |
| rtt100-loss1: baseline → quic | cpu_s_per_gib_total | 21.77 | 76.60 | 54.82 | 251.8% | -251.8% | [49.60; 57.28] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss1: baseline → quic | chunk_wait_p95_ms | 66.0 | 39.0 | -27.0 | -41.0% | 41.0% | [-40.5; -18.1] | khác biệt: B tốt hơn | 0.000183 |
| default: baseline → quic-reno | t_total_ms | 2 009 | 1 957 | -52.8 | -2.6% | 2.6% | [-116.9; -41.4] | không phân biệt được | 0.000183 |
| default: baseline → quic-reno | t_setup_ms | 134.1 | 94.7 | -39.4 | -29.4% | 29.4% | [-40.6; -38.7] | khác biệt: B tốt hơn | 0.000183 |
| default: baseline → quic-reno | goodput_data_mbit | 94.5 | 94.7 | 0.2 | 0.2% | 0.2% | [-0.5; 3.5] | không phân biệt được | 0.473 |
| default: baseline → quic-reno | cpu_s_per_gib_total | 14.25 | 38.03 | 23.78 | 167.0% | -167.0% | [23.03; 24.63] | khác biệt: B kém hơn | 0.000183 |
| default: baseline → quic-reno | chunk_wait_p95_ms | 4.0 | 7.4 | 3.5 | 88.1% | -88.1% | [2.4; 4.1] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=0.5: baseline → quic-reno | t_total_ms | 2 559 | 2 630 | 70.6 | 2.8% | -2.8% | [-248.0; 1 052] | không phân biệt được | 0.345 |
| loss_pct=0.5: baseline → quic-reno | t_setup_ms | 135.1 | 94.7 | -40.3 | -29.9% | 29.9% | [-41.2; -39.4] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=0.5: baseline → quic-reno | goodput_data_mbit | 74.0 | 68.6 | -5.3 | -7.2% | -7.2% | [-26.3; 4.1] | không phân biệt được | 0.186 |
| loss_pct=0.5: baseline → quic-reno | cpu_s_per_gib_total | 15.26 | 47.81 | 32.55 | 213.4% | -213.4% | [29.60; 35.76] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=0.5: baseline → quic-reno | chunk_wait_p95_ms | 10.0 | 11.1 | 1.2 | 11.9% | -11.9% | [-0.6; 6.4] | không phân biệt được | 0.0539 |
| loss_pct=1: baseline → quic-reno | t_total_ms | 3 133 | 4 858 | 1 724 | 55.0% | -55.0% | [1 016; 2 527] | khác biệt: B kém hơn | 0.00044 |
| loss_pct=1: baseline → quic-reno | t_setup_ms | 134.6 | 95.5 | -39.1 | -29.1% | 29.1% | [-39.9; -38.4] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=1: baseline → quic-reno | goodput_data_mbit | 57.9 | 35.9 | -21.9 | -37.9% | -37.9% | [-28.7; -14.1] | khác biệt: B kém hơn | 0.00044 |
| loss_pct=1: baseline → quic-reno | cpu_s_per_gib_total | 16.49 | 56.26 | 39.76 | 241.1% | -241.1% | [37.53; 44.34] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=1: baseline → quic-reno | chunk_wait_p95_ms | 12.3 | 21.5 | 9.2 | 75.4% | -75.4% | [6.2; 11.4] | khác biệt: B kém hơn | 0.00044 |
| loss_pct=2: baseline → quic-reno | t_total_ms | 5 207 | 8 017 | 2 811 | 54.0% | -54.0% | [1 502; 3 722] | khác biệt: B kém hơn | 0.00033 |
| loss_pct=2: baseline → quic-reno | t_setup_ms | 135.0 | 95.5 | -39.6 | -29.3% | 29.3% | [-40.2; -38.9] | khác biệt: B tốt hơn | 0.000183 |
| loss_pct=2: baseline → quic-reno | goodput_data_mbit | 36.2 | 21.5 | -14.7 | -40.6% | -40.6% | [-17.5; -10.1] | khác biệt: B kém hơn | 0.00033 |
| loss_pct=2: baseline → quic-reno | cpu_s_per_gib_total | 18.31 | 63.41 | 45.10 | 246.3% | -246.3% | [41.64; 47.98] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=2: baseline → quic-reno | chunk_wait_p95_ms | 20.1 | 33.6 | 13.6 | 67.7% | -67.7% | [10.5; 15.7] | khác biệt: B kém hơn | 0.00033 |
| loss_pct=5: baseline → quic-reno | t_total_ms | 12 164 | 13 074 | 909.7 | 7.5% | -7.5% | [295.7; 2 906] | khác biệt: B kém hơn | 0.014 |
| loss_pct=5: baseline → quic-reno | t_setup_ms | 134.9 | 95.4 | -39.5 | -29.3% | 29.3% | [-249.9; -36.9] | khác biệt: B tốt hơn | 0.00101 |
| loss_pct=5: baseline → quic-reno | goodput_data_mbit | 15.2 | 13.1 | -2.1 | -14.1% | -14.1% | [-4.4; -1.3] | khác biệt: B kém hơn | 0.00044 |
| loss_pct=5: baseline → quic-reno | cpu_s_per_gib_total | 22.41 | 69.62 | 47.21 | 210.7% | -210.7% | [44.89; 49.15] | khác biệt: B kém hơn | 0.000183 |
| loss_pct=5: baseline → quic-reno | chunk_wait_p95_ms | 43.8 | 50.6 | 6.8 | 15.6% | -15.6% | [-3.3; 14.7] | không phân biệt được | 0.0376 |
| rtt100-loss0: baseline → quic-reno | t_total_ms | 3 207 | 2 697 | -509.6 | -15.9% | 15.9% | [-1 472; -435.9] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss0: baseline → quic-reno | t_setup_ms | 576.0 | 376.0 | -200.0 | -34.7% | 34.7% | [-201.1; -199.2] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss0: baseline → quic-reno | goodput_data_mbit | 77.3 | 87.9 | 10.6 | 13.7% | 13.7% | [7.8; 34.3] | khác biệt: B tốt hơn | 0.000182 |
| rtt100-loss0: baseline → quic-reno | cpu_s_per_gib_total | 14.81 | 42.71 | 27.90 | 188.4% | -188.4% | [26.67; 28.72] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss0: baseline → quic-reno | chunk_wait_p95_ms | 4.4 | 6.7 | 2.3 | 52.1% | -52.1% | [-15.4; 3.2] | không phân biệt được | 0.14 |
| rtt100-loss1: baseline → quic-reno | t_total_ms | 14 178 | 29 794 | 15 616 | 110.1% | -110.1% | [14 629; 17 809] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss1: baseline → quic-reno | t_setup_ms | 575.6 | 375.6 | -200.0 | -34.7% | 34.7% | [-200.3; -198.6] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss1: baseline → quic-reno | goodput_data_mbit | 12.8 | 5.8 | -7.0 | -54.7% | -54.7% | [-8.8; -6.5] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss1: baseline → quic-reno | cpu_s_per_gib_total | 21.77 | 106.90 | 85.13 | 391.0% | -391.0% | [79.40; 87.91] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss1: baseline → quic-reno | chunk_wait_p95_ms | 66.0 | 126.0 | 60.1 | 91.0% | -91.0% | [37.6; 73.0] | khác biệt: B kém hơn | 0.000183 |

## Kiểm tra mô phỏng mạng trước khi đo

| Batch / điểm | RTT danh định | RTT đo (min ping) | sai số | delay/chặng | iperf3 TCP (Mbit/s) | UDP mất (iperf3) | netem rơi |
|---|---|---|---|---|---|---|---|
| 20261217-024207 / workload=20MiB, rtt_ms=20, loss_pct=5, rate_mbit=100 | 20.0 | 20.134 | 0.67% | 5.0000 | 6.3 | 4.83% | 4.84% |
| 20261217-024207 / workload=20MiB, rtt_ms=20, loss_pct=0, rate_mbit=100 | 20.0 | 20.123 | 0.61% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261217-024207 / workload=20MiB, rtt_ms=20, loss_pct=0.5, rate_mbit=100 | 20.0 | 20.143 | 0.72% | 5.0000 | 54.5 | 0.45% | 0.45% |
| 20261217-024207 / workload=20MiB, rtt_ms=20, loss_pct=2, rate_mbit=100 | 20.0 | 20.146 | 0.73% | 5.0000 | 14.3 | 2.11% | 2.11% |
| 20261217-024207 / rtt100-loss0 | 100.0 | 100.153 | 0.15% | 25.0000 | 88.1 | 0.00% | 0.00% |
| 20261217-024207 / rtt100-loss1 | 100.0 | 100.147 | 0.15% | 25.0000 | 8.4 | 0.96% | 0.96% |
| 20261217-024207 / workload=20MiB, rtt_ms=20, loss_pct=1, rate_mbit=100 | 20.0 | 20.163 | 0.82% | 5.0000 | 25.5 | 1.02% | 1.02% |

