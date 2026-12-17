# OPT5 — Third round: packet loss on leg 2

*Sinh tự động bởi `benchmark/analysis/analyze.py` lúc 2026-12-17T14:55:34+00:00 từ batch 20261217-141303. Không sửa tay: chạy lại `make analyze`.*

Trung vị kèm khoảng tin cậy 95% bootstrap của trung vị (10 000 lần lấy mẫu lại). Lượt khởi động và lượt đo CPU profile không tính. Lượt lỗi được đếm nhưng không vào thống kê. Lượt bị máy chủ làm xáo trộn (đồng hồ, cấu hình ghi đĩa, nguồn điện) không tính vào cột thành công/đo và được liệt kê dưới bảng.

**Ghi chú cấu hình**

- Same operating points as E3 and OPT1, with netem dropping single packets for every system (lab.py, GSO_MAX_SEGS). Batches made before that change lost fewer packets than configured.
- quic-first is croc-quic as in E1 to E8, before any speed change. quic-prev is croc-quic at 2a783737, the state after the second round; quic is the build under test.

## Từng ô (điểm × hệ thống)

| Điểm | Hệ thống | thành công/đo | Tổng (ms) | CI95 | CV | Setup T0→T3 (ms) | CI95 | Goodput dữ liệu (Mbit/s) | CI95 | CPU tổng (CPU-s/GiB) | RSS nhận (MiB) | chờ chunk P95 (ms) |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| rtt20-loss0.5 | baseline | 10/10 | 3 400 | [3 031; 4 095] | 22.0% | 133.7 | [133.3; 134.4] | 53.0 | [43.5; 60.0] | 21.86 | 35.3 | 14.66 |
| rtt20-loss0.5 | quic | 10/10 | 1 839 | [1 838; 1 843] | 0.3% | 56.0 | [55.3; 57.1] | 94.7 | [94.6; 94.7] | 72.57 | 35.3 | 7.50 |
| rtt20-loss0.5 | quic-first | 10/10 | 6 425 | [6 084; 6 724] | 5.9% | 94.3 | [93.5; 95.4] | 26.9 | [25.5; 28.4] | 84.16 | 35.3 | 30.39 |
| rtt20-loss0.5 | quic-prev | 10/10 | 1 950 | [1 939; 1 990] | 3.6% | 75.5 | [75.0; 76.1] | 94.3 | [92.1; 94.7] | 72.16 | 35.3 | 7.14 |
| rtt20-loss1 | baseline | 10/10 | 5 059 | [4 820; 5 605] | 10.1% | 134.8 | [133.6; 135.6] | 34.9 | [31.2; 38.3] | 23.35 | 35.3 | 20.52 |
| rtt20-loss1 | quic | 10/10 | 1 838 | [1 837; 1 845] | 0.2% | 55.8 | [55.0; 56.6] | 94.7 | [94.4; 94.8] | 72.19 | 35.3 | 7.98 |
| rtt20-loss1 | quic-first | 10/10 | 9 093 | [8 701; 9 696] | 7.1% | 94.7 | [94.1; 95.1] | 18.8 | [17.6; 19.7] | 89.79 | 35.3 | 44.86 |
| rtt20-loss1 | quic-prev | 10/10 | 2 567 | [2 354; 2 600] | 5.0% | 75.3 | [74.9; 75.9] | 70.1 | [69.3; 76.7] | 73.97 | 35.3 | 10.06 |
| rtt20-loss2 | baseline | 10/10 | 7 379 | [6 827; 8 151] | 10.0% | 134.1 | [133.7; 151.6] | 23.5 | [21.3; 25.2] | 24.88 | 35.3 | 31.27 |
| rtt20-loss2 | quic | 10/10 | 1 846 | [1 844; 1 849] | 0.2% | 56.8 | [56.3; 57.5] | 94.3 | [94.2; 94.5] | 72.13 | 35.3 | 9.01 |
| rtt20-loss2 | quic-first | 10/10 | 13 820 | [13 357; 14 489] | 4.6% | 95.2 | [94.1; 101.7] | 12.3 | [11.7; 12.8] | 96.46 | 35.3 | 57.44 |
| rtt20-loss2 | quic-prev | 10/10 | 3 543 | [3 443; 3 651] | 4.6% | 75.3 | [74.8; 78.6] | 49.9 | [48.2; 51.4] | 77.20 | 35.3 | 13.88 |
| rtt20-loss5 | baseline | 10/10 | 13 520 | [12 647; 15 386] | 10.8% | 135.3 | [134.5; 150.5] | 12.6 | [11.1; 13.5] | 29.90 | 35.3 | 51.94 |
| rtt20-loss5 | quic | 10/10 | 1 847 | [1 846; 1 848] | 0.2% | 56.2 | [55.3; 56.8] | 94.3 | [94.2; 94.4] | 73.04 | 35.3 | 8.73 |
| rtt20-loss5 | quic-first | 10/10 | 23 443 | [23 260; 23 612] | 1.2% | 94.0 | [93.3; 116.1] | 7.2 | [7.2; 7.3] | 111.71 | 35.3 | 105.41 |
| rtt20-loss5 | quic-prev | 10/10 | 6 026 | [5 927; 6 090] | 1.9% | 75.3 | [74.9; 75.8] | 28.6 | [28.3; 29.1] | 85.97 | 35.3 | 26.08 |
| rtt100-loss0 | baseline | 10/10 | 3 254 | [3 222; 3 291] | 2.8% | 576.1 | [575.2; 576.3] | 75.6 | [74.4; 76.7] | 22.03 | 35.3 | 4.03 |
| rtt100-loss0 | quic | 10/10 | 2 161 | [2 161; 2 163] | 0.1% | 217.2 | [216.3; 217.5] | 88.6 | [88.6; 88.6] | 75.70 | 35.3 | 7.01 |
| rtt100-loss0 | quic-first | 10/10 | 2 697 | [2 697; 2 698] | 0.0% | 375.4 | [375.0; 376.2] | 87.8 | [87.8; 87.8] | 75.05 | 35.3 | 6.37 |
| rtt100-loss0 | quic-prev | 10/10 | 2 638 | [2 638; 2 639] | 0.0% | 316.2 | [315.8; 316.7] | 87.8 | [87.8; 87.8] | 74.50 | 35.3 | 6.27 |
| rtt100-loss1 | baseline | 10/10 | 19 865 | [18 642; 20 880] | 11.8% | 575.9 | [575.0; 609.2] | 9.0 | [8.6; 9.7] | 30.92 | 35.3 | 87.61 |
| rtt100-loss1 | quic | 10/10 | 2 201 | [2 192; 2 208] | 0.4% | 216.3 | [215.8; 216.8] | 86.8 | [86.5; 87.2] | 74.51 | 35.3 | 15.15 |
| rtt100-loss1 | quic-first | 10/10 | 45 641 | [44 683; 46 045] | 2.2% | 375.4 | [375.0; 376.0] | 3.7 | [3.7; 3.8] | 135.83 | 35.3 | 214.92 |
| rtt100-loss1 | quic-prev | 10/10 | 11 827 | [10 939; 12 145] | 10.6% | 315.8 | [315.4; 316.3] | 15.1 | [14.7; 16.4] | 98.69 | 35.3 | 46.88 |

**CPU của cả máy trong lượt đo** (`host_cpu`: phần trăm thời gian CPU của mọi CPU cộng lại; iowait là lúc CPU rảnh mà còn I/O đĩa đang chờ; steal là lúc hypervisor giữ vCPU lại). Cột cuối chỉ kết luận khi mọi batch chạy với các nút dùng chung mọi CPU; khi mỗi nút có CPU riêng thì ghi —.

| Điểm | Hệ thống | bận, trung vị (%) | bận, lớn nhất (%) | iowait, trung vị (%) | steal, lớn nhất (%) | CPU là giới hạn (bận, trung vị ≥ 90%) |
|---|---|---|---|---|---|---|
| rtt20-loss0.5 | baseline | 7.7 | 9.5 | 0.0 | 0.09 | không |
| rtt20-loss0.5 | quic | 40.7 | 42.3 | 0.0 | 0.00 | không |
| rtt20-loss0.5 | quic-first | 13.9 | 17.3 | 0.0 | 0.09 | không |
| rtt20-loss0.5 | quic-prev | 36.9 | 48.4 | 0.0 | 0.26 | không |
| rtt20-loss1 | baseline | 5.4 | 6.1 | 0.0 | 0.11 | không |
| rtt20-loss1 | quic | 40.0 | 43.7 | 0.0 | 0.28 | không |
| rtt20-loss1 | quic-first | 9.7 | 12.0 | 0.0 | 0.06 | không |
| rtt20-loss1 | quic-prev | 29.6 | 32.4 | 0.0 | 0.22 | không |
| rtt20-loss2 | baseline | 3.8 | 6.9 | 0.0 | 0.07 | không |
| rtt20-loss2 | quic | 40.2 | 42.1 | 0.0 | 0.28 | không |
| rtt20-loss2 | quic-first | 7.2 | 8.1 | 0.0 | 0.04 | không |
| rtt20-loss2 | quic-prev | 22.7 | 28.2 | 0.0 | 0.14 | không |
| rtt20-loss5 | baseline | 2.8 | 3.8 | 0.1 | 0.04 | không |
| rtt20-loss5 | quic | 40.1 | 41.9 | 0.0 | 0.28 | không |
| rtt20-loss5 | quic-first | 4.8 | 5.4 | 0.0 | 0.04 | không |
| rtt20-loss5 | quic-prev | 14.2 | 18.1 | 0.0 | 0.09 | không |
| rtt100-loss0 | baseline | 8.3 | 9.4 | 0.0 | 0.14 | không |
| rtt100-loss0 | quic | 33.7 | 36.2 | 0.0 | 0.22 | không |
| rtt100-loss0 | quic-first | 26.1 | 28.1 | 0.0 | 0.18 | không |
| rtt100-loss0 | quic-prev | 26.9 | 34.6 | 0.0 | 0.18 | không |
| rtt100-loss1 | baseline | 1.8 | 2.9 | 0.1 | 0.03 | không |
| rtt100-loss1 | quic | 32.1 | 34.1 | 0.0 | 0.22 | không |
| rtt100-loss1 | quic-first | 3.2 | 3.5 | 0.1 | 0.02 | không |
| rtt100-loss1 | quic-prev | 8.2 | 10.5 | 0.1 | 0.09 | không |

**Mất gói thật sự trong lượt đo** (bộ đếm của netem trên relay → receiver: số lần rơi trên số gói). So sánh hai hệ thống chỉ công bằng khi tỉ lệ này bằng tỉ lệ cấu hình ở cả hai; tỉ lệ thấp hơn hẳn nghĩa là netem làm rơi cả lô gói như một gói (`benchmark/harness/lab.py`, `set_offload`).

| Điểm | Hệ thống | cấu hình (%) | đo được, trung vị (%) | nhỏ nhất–lớn nhất (%) | đạt (lệch ≤ 25%) |
|---|---|---|---|---|---|
| rtt20-loss0.5 | baseline | 0.5 | 0.492 | 0.431–0.642 | có |
| rtt20-loss0.5 | quic | 0.5 | 0.476 | 0.419–0.566 | có |
| rtt20-loss0.5 | quic-first | 0.5 | 0.528 | 0.462–0.595 | có |
| rtt20-loss0.5 | quic-prev | 0.5 | 0.515 | 0.402–0.627 | có |
| rtt20-loss1 | baseline | 1 | 0.990 | 0.831–1.047 | có |
| rtt20-loss1 | quic | 1 | 1.019 | 0.915–1.172 | có |
| rtt20-loss1 | quic-first | 1 | 0.939 | 0.846–1.137 | có |
| rtt20-loss1 | quic-prev | 1 | 0.980 | 0.900–1.117 | có |
| rtt20-loss2 | baseline | 2 | 1.977 | 1.828–2.191 | có |
| rtt20-loss2 | quic | 2 | 1.987 | 1.775–2.176 | có |
| rtt20-loss2 | quic-first | 2 | 2.034 | 1.841–2.131 | có |
| rtt20-loss2 | quic-prev | 2 | 1.993 | 1.796–2.242 | có |
| rtt20-loss5 | baseline | 5 | 4.914 | 4.840–5.150 | có |
| rtt20-loss5 | quic | 5 | 5.040 | 4.727–5.148 | có |
| rtt20-loss5 | quic-first | 5 | 5.020 | 4.822–5.361 | có |
| rtt20-loss5 | quic-prev | 5 | 5.103 | 4.764–5.247 | có |
| rtt100-loss1 | baseline | 1 | 1.000 | 0.973–1.121 | có |
| rtt100-loss1 | quic | 1 | 1.037 | 0.839–1.151 | có |
| rtt100-loss1 | quic-first | 1 | 1.024 | 0.971–1.076 | có |
| rtt100-loss1 | quic-prev | 1 | 0.980 | 0.865–1.088 | có |

**Lượt bị loại vì đồng hồ bị xáo trộn** (giữ trong dữ liệu thô, không tính vào thành công/đo và thống kê; xem `benchmark/harness/lab.py`, phần Clock)

- rtt20-loss1 / quic-prev: lượt #247 (20261217-141303): MONOTONIC/RAW = 1.000001, bước nhảy giờ thực 1.04 ms, lệch so với host [None, None] ms

Có 1 lượt đo lặp lại thay cho lượt bị loại ở trên (trường `replaces` trong `runs.jsonl`); chúng được tính như lượt đo thường.

## So sánh A → B

Δ = trung vị B − trung vị A; "lợi ích của B" theo quy ước của đặc tả (dương là B tốt hơn: Δt = (tA − tB)/tA với thời gian, Δg = (gB − gA)/gA với goodput). CI95 của Δ bằng bootstrap độc lập từng nhóm. "Khác biệt" khi CI loại trừ 0 và |Δ| ≥ 5% trung vị A. p Mann–Whitney chỉ để tham khảo.

| So sánh | Chỉ số | A | B | Δ = B − A | Δ% | lợi ích của B | CI95 của Δ | Kết luận | p (MW) |
|---|---|---|---|---|---|---|---|---|---|
| rtt20-loss0.5: quic-prev → quic | t_total_ms | 1 950 | 1 839 | -110.8 | -5.7% | 5.7% | [-151.0; -100.2] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss0.5: quic-prev → quic | t_setup_ms | 75.5 | 56.0 | -19.4 | -25.7% | 25.7% | [-20.6; -18.1] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss0.5: quic-prev → quic | goodput_data_mbit | 94.3 | 94.7 | 0.4 | 0.5% | 0.5% | [0.0; 2.6] | không phân biệt được | 0.0211 |
| rtt20-loss0.5: quic-prev → quic | cpu_s_per_gib_total | 72.16 | 72.57 | 0.41 | 0.6% | -0.6% | [-2.03; 2.40] | không phân biệt được | 0.91 |
| rtt20-loss0.5: quic-prev → quic | chunk_wait_p95_ms | 7.1 | 7.5 | 0.4 | 5.0% | -5.0% | [-2.1; 2.3] | không phân biệt được | 0.791 |
| rtt20-loss1: quic-prev → quic | t_total_ms | 2 567 | 1 838 | -728.6 | -28.4% | 28.4% | [-762.8; -515.5] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss1: quic-prev → quic | t_setup_ms | 75.3 | 55.8 | -19.5 | -25.8% | 25.8% | [-20.4; -18.6] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss1: quic-prev → quic | goodput_data_mbit | 70.1 | 94.7 | 24.7 | 35.2% | 35.2% | [18.0; 25.4] | khác biệt: B tốt hơn | 0.000182 |
| rtt20-loss1: quic-prev → quic | cpu_s_per_gib_total | 73.97 | 72.19 | -1.78 | -2.4% | 2.4% | [-3.20; 0.74] | không phân biệt được | 0.162 |
| rtt20-loss1: quic-prev → quic | chunk_wait_p95_ms | 10.1 | 8.0 | -2.1 | -20.6% | 20.6% | [-2.9; -1.5] | khác biệt: B tốt hơn | 0.00033 |
| rtt20-loss2: quic-prev → quic | t_total_ms | 3 543 | 1 846 | -1 697 | -47.9% | 47.9% | [-1 805; -1 597] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss2: quic-prev → quic | t_setup_ms | 75.3 | 56.8 | -18.5 | -24.6% | 24.6% | [-21.4; -17.7] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss2: quic-prev → quic | goodput_data_mbit | 49.9 | 94.3 | 44.5 | 89.2% | 89.2% | [43.0; 46.2] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss2: quic-prev → quic | cpu_s_per_gib_total | 77.20 | 72.13 | -5.07 | -6.6% | 6.6% | [-6.74; -2.49] | khác biệt: B tốt hơn | 0.000769 |
| rtt20-loss2: quic-prev → quic | chunk_wait_p95_ms | 13.9 | 9.0 | -4.9 | -35.1% | 35.1% | [-6.3; -3.1] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss5: quic-prev → quic | t_total_ms | 6 026 | 1 847 | -4 180 | -69.4% | 69.4% | [-4 243; -4 080] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss5: quic-prev → quic | t_setup_ms | 75.3 | 56.2 | -19.2 | -25.5% | 25.5% | [-20.2; -18.5] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss5: quic-prev → quic | goodput_data_mbit | 28.6 | 94.3 | 65.7 | 229.3% | 229.3% | [65.1; 66.0] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss5: quic-prev → quic | cpu_s_per_gib_total | 85.97 | 73.04 | -12.93 | -15.0% | 15.0% | [-14.33; -11.56] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss5: quic-prev → quic | chunk_wait_p95_ms | 26.1 | 8.7 | -17.3 | -66.5% | 66.5% | [-17.8; -12.7] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss0: quic-prev → quic | t_total_ms | 2 638 | 2 161 | -476.9 | -18.1% | 18.1% | [-477.7; -475.6] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss0: quic-prev → quic | t_setup_ms | 316.2 | 217.2 | -98.9 | -31.3% | 31.3% | [-100.0; -98.4] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss0: quic-prev → quic | goodput_data_mbit | 87.8 | 88.6 | 0.8 | 0.9% | 0.9% | [0.8; 0.8] | không phân biệt được | 0.000182 |
| rtt100-loss0: quic-prev → quic | cpu_s_per_gib_total | 74.50 | 75.70 | 1.20 | 1.6% | -1.6% | [-0.28; 2.70] | không phân biệt được | 0.0312 |
| rtt100-loss0: quic-prev → quic | chunk_wait_p95_ms | 6.3 | 7.0 | 0.7 | 11.7% | -11.7% | [-1.5; 2.2] | không phân biệt được | 0.473 |
| rtt100-loss1: quic-prev → quic | t_total_ms | 11 827 | 2 201 | -9 626 | -81.4% | 81.4% | [-9 947; -8 732] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss1: quic-prev → quic | t_setup_ms | 315.8 | 216.3 | -99.5 | -31.5% | 31.5% | [-100.3; -98.7] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss1: quic-prev → quic | goodput_data_mbit | 15.1 | 86.8 | 71.6 | 473.7% | 473.7% | [70.2; 72.2] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss1: quic-prev → quic | cpu_s_per_gib_total | 98.69 | 74.51 | -24.18 | -24.5% | 24.5% | [-26.89; -20.71] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss1: quic-prev → quic | chunk_wait_p95_ms | 46.9 | 15.2 | -31.7 | -67.7% | 67.7% | [-37.1; -26.6] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss0.5: quic-first → quic | t_total_ms | 6 425 | 1 839 | -4 586 | -71.4% | 71.4% | [-4 921; -4 245] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss0.5: quic-first → quic | t_setup_ms | 94.3 | 56.0 | -38.3 | -40.6% | 40.6% | [-39.6; -36.8] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss0.5: quic-first → quic | goodput_data_mbit | 26.9 | 94.7 | 67.8 | 252.1% | 252.1% | [66.3; 69.2] | khác biệt: B tốt hơn | 0.000182 |
| rtt20-loss0.5: quic-first → quic | cpu_s_per_gib_total | 84.16 | 72.57 | -11.59 | -13.8% | 13.8% | [-14.00; -9.56] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss0.5: quic-first → quic | chunk_wait_p95_ms | 30.4 | 7.5 | -22.9 | -75.3% | 75.3% | [-24.0; -18.0] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss1: quic-first → quic | t_total_ms | 9 093 | 1 838 | -7 255 | -79.8% | 79.8% | [-7 858; -6 864] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss1: quic-first → quic | t_setup_ms | 94.7 | 55.8 | -38.9 | -41.1% | 41.1% | [-39.8; -37.8] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss1: quic-first → quic | goodput_data_mbit | 18.8 | 94.7 | 75.9 | 402.9% | 402.9% | [75.0; 77.1] | khác biệt: B tốt hơn | 0.000182 |
| rtt20-loss1: quic-first → quic | cpu_s_per_gib_total | 89.79 | 72.19 | -17.61 | -19.6% | 19.6% | [-19.24; -14.66] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss1: quic-first → quic | chunk_wait_p95_ms | 44.9 | 8.0 | -36.9 | -82.2% | 82.2% | [-43.4; -27.8] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss2: quic-first → quic | t_total_ms | 13 820 | 1 846 | -11 974 | -86.6% | 86.6% | [-12 643; -11 510] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss2: quic-first → quic | t_setup_ms | 95.2 | 56.8 | -38.4 | -40.3% | 40.3% | [-44.8; -37.1] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss2: quic-first → quic | goodput_data_mbit | 12.3 | 94.3 | 82.0 | 666.6% | 666.6% | [81.5; 82.6] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss2: quic-first → quic | cpu_s_per_gib_total | 96.46 | 72.13 | -24.33 | -25.2% | 25.2% | [-27.81; -21.69] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss2: quic-first → quic | chunk_wait_p95_ms | 57.4 | 9.0 | -48.4 | -84.3% | 84.3% | [-53.5; -43.5] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss5: quic-first → quic | t_total_ms | 23 443 | 1 847 | -21 597 | -92.1% | 92.1% | [-21 765; -21 426] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss5: quic-first → quic | t_setup_ms | 94.0 | 56.2 | -37.9 | -40.3% | 40.3% | [-59.9; -37.0] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss5: quic-first → quic | goodput_data_mbit | 7.2 | 94.3 | 87.1 | 1 207% | 1 207% | [86.9; 87.2] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss5: quic-first → quic | cpu_s_per_gib_total | 111.71 | 73.04 | -38.67 | -34.6% | 34.6% | [-40.33; -36.97] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss5: quic-first → quic | chunk_wait_p95_ms | 105.4 | 8.7 | -96.7 | -91.7% | 91.7% | [-125.9; -84.9] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss0: quic-first → quic | t_total_ms | 2 697 | 2 161 | -535.7 | -19.9% | 19.9% | [-536.3; -534.3] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss0: quic-first → quic | t_setup_ms | 375.4 | 217.2 | -158.1 | -42.1% | 42.1% | [-159.5; -157.6] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss0: quic-first → quic | goodput_data_mbit | 87.8 | 88.6 | 0.8 | 0.9% | 0.9% | [0.8; 0.8] | không phân biệt được | 0.000182 |
| rtt100-loss0: quic-first → quic | cpu_s_per_gib_total | 75.05 | 75.70 | 0.65 | 0.9% | -0.9% | [-1.66; 1.94] | không phân biệt được | 0.678 |
| rtt100-loss0: quic-first → quic | chunk_wait_p95_ms | 6.4 | 7.0 | 0.6 | 10.0% | -10.0% | [-0.8; 1.5] | không phân biệt được | 0.385 |
| rtt100-loss1: quic-first → quic | t_total_ms | 45 641 | 2 201 | -43 440 | -95.2% | 95.2% | [-43 876; -42 549] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss1: quic-first → quic | t_setup_ms | 375.4 | 216.3 | -159.1 | -42.4% | 42.4% | [-159.9; -158.4] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss1: quic-first → quic | goodput_data_mbit | 3.7 | 86.8 | 83.0 | 2 219% | 2 219% | [82.7; 83.5] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss1: quic-first → quic | cpu_s_per_gib_total | 135.83 | 74.51 | -61.32 | -45.1% | 45.1% | [-63.95; -60.27] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss1: quic-first → quic | chunk_wait_p95_ms | 214.9 | 15.2 | -199.8 | -92.9% | 92.9% | [-237.1; -160.4] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss0.5: baseline → quic | t_total_ms | 3 400 | 1 839 | -1 561 | -45.9% | 45.9% | [-2 257; -1 192] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss0.5: baseline → quic | t_setup_ms | 133.7 | 56.0 | -77.6 | -58.1% | 58.1% | [-78.7; -76.5] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss0.5: baseline → quic | goodput_data_mbit | 53.0 | 94.7 | 41.7 | 78.8% | 78.8% | [34.7; 51.3] | khác biệt: B tốt hơn | 0.000182 |
| rtt20-loss0.5: baseline → quic | cpu_s_per_gib_total | 21.86 | 72.57 | 50.72 | 232.0% | -232.0% | [49.38; 52.77] | khác biệt: B kém hơn | 0.000183 |
| rtt20-loss0.5: baseline → quic | chunk_wait_p95_ms | 14.7 | 7.5 | -7.2 | -48.9% | 48.9% | [-12.0; -4.3] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss1: baseline → quic | t_total_ms | 5 059 | 1 838 | -3 220 | -63.7% | 63.7% | [-3 768; -2 982] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss1: baseline → quic | t_setup_ms | 134.8 | 55.8 | -79.0 | -58.6% | 58.6% | [-80.2; -77.4] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss1: baseline → quic | goodput_data_mbit | 34.9 | 94.7 | 59.8 | 171.5% | 171.5% | [56.4; 63.5] | khác biệt: B tốt hơn | 0.000182 |
| rtt20-loss1: baseline → quic | cpu_s_per_gib_total | 23.35 | 72.19 | 48.83 | 209.1% | -209.1% | [47.59; 51.55] | khác biệt: B kém hơn | 0.000183 |
| rtt20-loss1: baseline → quic | chunk_wait_p95_ms | 20.5 | 8.0 | -12.5 | -61.1% | 61.1% | [-17.8; -11.3] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss2: baseline → quic | t_total_ms | 7 379 | 1 846 | -5 533 | -75.0% | 75.0% | [-6 305; -4 982] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss2: baseline → quic | t_setup_ms | 134.1 | 56.8 | -77.3 | -57.7% | 57.7% | [-95.1; -76.5] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss2: baseline → quic | goodput_data_mbit | 23.5 | 94.3 | 70.8 | 300.6% | 300.6% | [69.0; 73.0] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss2: baseline → quic | cpu_s_per_gib_total | 24.88 | 72.13 | 47.25 | 189.9% | -189.9% | [45.60; 49.95] | khác biệt: B kém hơn | 0.000183 |
| rtt20-loss2: baseline → quic | chunk_wait_p95_ms | 31.3 | 9.0 | -22.3 | -71.2% | 71.2% | [-26.3; -20.8] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss5: baseline → quic | t_total_ms | 13 520 | 1 847 | -11 674 | -86.3% | 86.3% | [-13 540; -10 800] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss5: baseline → quic | t_setup_ms | 135.3 | 56.2 | -79.1 | -58.5% | 58.5% | [-94.6; -78.0] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss5: baseline → quic | goodput_data_mbit | 12.6 | 94.3 | 81.7 | 645.7% | 645.7% | [80.7; 83.3] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss5: baseline → quic | cpu_s_per_gib_total | 29.90 | 73.04 | 43.14 | 144.3% | -144.3% | [41.53; 44.06] | khác biệt: B kém hơn | 0.000183 |
| rtt20-loss5: baseline → quic | chunk_wait_p95_ms | 51.9 | 8.7 | -43.2 | -83.2% | 83.2% | [-60.4; -42.0] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss0: baseline → quic | t_total_ms | 3 254 | 2 161 | -1 093 | -33.6% | 33.6% | [-1 126; -1 060] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss0: baseline → quic | t_setup_ms | 576.1 | 217.2 | -358.9 | -62.3% | 62.3% | [-359.8; -357.9] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss0: baseline → quic | goodput_data_mbit | 75.6 | 88.6 | 13.0 | 17.2% | 17.2% | [11.9; 14.0] | khác biệt: B tốt hơn | 0.000182 |
| rtt100-loss0: baseline → quic | cpu_s_per_gib_total | 22.03 | 75.70 | 53.67 | 243.6% | -243.6% | [52.59; 54.46] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss0: baseline → quic | chunk_wait_p95_ms | 4.0 | 7.0 | 3.0 | 73.7% | -73.7% | [2.3; 3.8] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss1: baseline → quic | t_total_ms | 19 865 | 2 201 | -17 664 | -88.9% | 88.9% | [-18 682; -16 444] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss1: baseline → quic | t_setup_ms | 575.9 | 216.3 | -359.6 | -62.4% | 62.4% | [-392.8; -358.5] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss1: baseline → quic | goodput_data_mbit | 9.0 | 86.8 | 77.8 | 866.5% | 866.5% | [76.9; 78.4] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss1: baseline → quic | cpu_s_per_gib_total | 30.92 | 74.51 | 43.59 | 141.0% | -141.0% | [42.14; 45.10] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss1: baseline → quic | chunk_wait_p95_ms | 87.6 | 15.2 | -72.5 | -82.7% | 82.7% | [-79.9; -63.0] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss0.5: quic-first → quic-prev | t_total_ms | 6 425 | 1 950 | -4 475 | -69.7% | 69.7% | [-4 787; -4 132] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss0.5: quic-first → quic-prev | t_setup_ms | 94.3 | 75.5 | -18.9 | -20.0% | 20.0% | [-20.0; -17.7] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss0.5: quic-first → quic-prev | goodput_data_mbit | 26.9 | 94.3 | 67.4 | 250.4% | 250.4% | [65.4; 68.8] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss0.5: quic-first → quic-prev | cpu_s_per_gib_total | 84.16 | 72.16 | -12.00 | -14.3% | 14.3% | [-13.96; -9.95] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss0.5: quic-first → quic-prev | chunk_wait_p95_ms | 30.4 | 7.1 | -23.3 | -76.5% | 76.5% | [-24.8; -18.3] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss1: quic-first → quic-prev | t_total_ms | 9 093 | 2 567 | -6 526 | -71.8% | 71.8% | [-7 238; -6 244] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss1: quic-first → quic-prev | t_setup_ms | 94.7 | 75.3 | -19.5 | -20.5% | 20.5% | [-20.0; -18.6] | khác biệt: B tốt hơn | 0.00283 |
| rtt20-loss1: quic-first → quic-prev | goodput_data_mbit | 18.8 | 70.1 | 51.2 | 271.9% | 271.9% | [50.2; 58.1] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss1: quic-first → quic-prev | cpu_s_per_gib_total | 89.79 | 73.97 | -15.82 | -17.6% | 17.6% | [-17.33; -13.77] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss1: quic-first → quic-prev | chunk_wait_p95_ms | 44.9 | 10.1 | -34.8 | -77.6% | 77.6% | [-41.4; -25.8] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss2: quic-first → quic-prev | t_total_ms | 13 820 | 3 543 | -10 277 | -74.4% | 74.4% | [-10 944; -9 768] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss2: quic-first → quic-prev | t_setup_ms | 95.2 | 75.3 | -19.9 | -20.9% | 20.9% | [-26.0; -16.8] | khác biệt: B tốt hơn | 0.0022 |
| rtt20-loss2: quic-first → quic-prev | goodput_data_mbit | 12.3 | 49.9 | 37.6 | 305.3% | 305.3% | [35.9; 39.1] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss2: quic-first → quic-prev | cpu_s_per_gib_total | 96.46 | 77.20 | -19.26 | -20.0% | 20.0% | [-22.72; -17.97] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss2: quic-first → quic-prev | chunk_wait_p95_ms | 57.4 | 13.9 | -43.6 | -75.8% | 75.8% | [-49.6; -38.1] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss5: quic-first → quic-prev | t_total_ms | 23 443 | 6 026 | -17 417 | -74.3% | 74.3% | [-17 599; -17 248] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss5: quic-first → quic-prev | t_setup_ms | 94.0 | 75.3 | -18.7 | -19.9% | 19.9% | [-40.8; -17.8] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss5: quic-first → quic-prev | goodput_data_mbit | 7.2 | 28.6 | 21.4 | 296.7% | 296.7% | [21.1; 21.9] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss5: quic-first → quic-prev | cpu_s_per_gib_total | 111.71 | 85.97 | -25.74 | -23.0% | 23.0% | [-27.29; -23.93] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss5: quic-first → quic-prev | chunk_wait_p95_ms | 105.4 | 26.1 | -79.3 | -75.3% | 75.3% | [-108.6; -67.7] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss0: quic-first → quic-prev | t_total_ms | 2 697 | 2 638 | -58.8 | -2.2% | 2.2% | [-59.4; -58.2] | không phân biệt được | 0.000183 |
| rtt100-loss0: quic-first → quic-prev | t_setup_ms | 375.4 | 316.2 | -59.2 | -15.8% | 15.8% | [-60.2; -58.6] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss0: quic-first → quic-prev | goodput_data_mbit | 87.8 | 87.8 | -0.0 | -0.0% | -0.0% | [-0.0; 0.0] | không phân biệt được | 0.226 |
| rtt100-loss0: quic-first → quic-prev | cpu_s_per_gib_total | 75.05 | 74.50 | -0.55 | -0.7% | 0.7% | [-2.89; 0.91] | không phân biệt được | 0.186 |
| rtt100-loss0: quic-first → quic-prev | chunk_wait_p95_ms | 6.4 | 6.3 | -0.1 | -1.6% | 1.6% | [-1.9; 2.1] | không phân biệt được | 0.91 |
| rtt100-loss1: quic-first → quic-prev | t_total_ms | 45 641 | 11 827 | -33 814 | -74.1% | 74.1% | [-34 959; -32 803] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss1: quic-first → quic-prev | t_setup_ms | 375.4 | 315.8 | -59.6 | -15.9% | 15.9% | [-60.3; -58.9] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss1: quic-first → quic-prev | goodput_data_mbit | 3.7 | 15.1 | 11.4 | 304.3% | 304.3% | [10.9; 12.7] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss1: quic-first → quic-prev | cpu_s_per_gib_total | 135.83 | 98.69 | -37.14 | -27.3% | 27.3% | [-41.12; -34.40] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss1: quic-first → quic-prev | chunk_wait_p95_ms | 214.9 | 46.9 | -168.0 | -78.2% | 78.2% | [-205.9; -127.4] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss0.5: baseline → quic-prev | t_total_ms | 3 400 | 1 950 | -1 450 | -42.7% | 42.7% | [-2 153; -1 078] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss0.5: baseline → quic-prev | t_setup_ms | 133.7 | 75.5 | -58.2 | -43.5% | 43.5% | [-59.1; -57.4] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss0.5: baseline → quic-prev | goodput_data_mbit | 53.0 | 94.3 | 41.3 | 77.9% | 77.9% | [34.1; 50.9] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss0.5: baseline → quic-prev | cpu_s_per_gib_total | 21.86 | 72.16 | 50.30 | 230.1% | -230.1% | [49.42; 52.35] | khác biệt: B kém hơn | 0.000183 |
| rtt20-loss0.5: baseline → quic-prev | chunk_wait_p95_ms | 14.7 | 7.1 | -7.5 | -51.3% | 51.3% | [-12.5; -4.4] | khác biệt: B tốt hơn | 0.00033 |
| rtt20-loss1: baseline → quic-prev | t_total_ms | 5 059 | 2 567 | -2 491 | -49.3% | 49.3% | [-3 132; -2 287] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss1: baseline → quic-prev | t_setup_ms | 134.8 | 75.3 | -59.5 | -44.2% | 44.2% | [-60.4; -58.2] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss1: baseline → quic-prev | goodput_data_mbit | 34.9 | 70.1 | 35.2 | 100.8% | 100.8% | [31.8; 42.7] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss1: baseline → quic-prev | cpu_s_per_gib_total | 23.35 | 73.97 | 50.62 | 216.7% | -216.7% | [49.27; 51.62] | khác biệt: B kém hơn | 0.000183 |
| rtt20-loss1: baseline → quic-prev | chunk_wait_p95_ms | 20.5 | 10.1 | -10.5 | -51.0% | 51.0% | [-15.7; -9.1] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss2: baseline → quic-prev | t_total_ms | 7 379 | 3 543 | -3 835 | -52.0% | 52.0% | [-4 580; -3 305] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss2: baseline → quic-prev | t_setup_ms | 134.1 | 75.3 | -58.8 | -43.9% | 43.9% | [-76.4; -55.8] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss2: baseline → quic-prev | goodput_data_mbit | 23.5 | 49.9 | 26.3 | 111.8% | 111.8% | [24.0; 28.7] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss2: baseline → quic-prev | cpu_s_per_gib_total | 24.88 | 77.20 | 52.33 | 210.3% | -210.3% | [50.76; 53.71] | khác biệt: B kém hơn | 0.000183 |
| rtt20-loss2: baseline → quic-prev | chunk_wait_p95_ms | 31.3 | 13.9 | -17.4 | -55.6% | 55.6% | [-22.0; -15.3] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss5: baseline → quic-prev | t_total_ms | 13 520 | 6 026 | -7 494 | -55.4% | 55.4% | [-9 380; -6 607] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss5: baseline → quic-prev | t_setup_ms | 135.3 | 75.3 | -59.9 | -44.3% | 44.3% | [-75.3; -58.8] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss5: baseline → quic-prev | goodput_data_mbit | 12.6 | 28.6 | 16.0 | 126.4% | 126.4% | [15.0; 17.6] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss5: baseline → quic-prev | cpu_s_per_gib_total | 29.90 | 85.97 | 56.07 | 187.5% | -187.5% | [54.58; 57.09] | khác biệt: B kém hơn | 0.000183 |
| rtt20-loss5: baseline → quic-prev | chunk_wait_p95_ms | 51.9 | 26.1 | -25.9 | -49.8% | 49.8% | [-43.9; -24.8] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss0: baseline → quic-prev | t_total_ms | 3 254 | 2 638 | -615.9 | -18.9% | 18.9% | [-653.1; -583.8] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss0: baseline → quic-prev | t_setup_ms | 576.1 | 316.2 | -259.9 | -45.1% | 45.1% | [-260.4; -258.8] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss0: baseline → quic-prev | goodput_data_mbit | 75.6 | 87.8 | 12.2 | 16.1% | 16.1% | [11.1; 13.2] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss0: baseline → quic-prev | cpu_s_per_gib_total | 22.03 | 74.50 | 52.47 | 238.1% | -238.1% | [51.14; 53.47] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss0: baseline → quic-prev | chunk_wait_p95_ms | 4.0 | 6.3 | 2.2 | 55.5% | -55.5% | [1.2; 4.4] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss1: baseline → quic-prev | t_total_ms | 19 865 | 11 827 | -8 038 | -40.5% | 40.5% | [-9 429; -6 678] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss1: baseline → quic-prev | t_setup_ms | 575.9 | 315.8 | -260.1 | -45.2% | 45.2% | [-293.1; -259.0] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss1: baseline → quic-prev | goodput_data_mbit | 9.0 | 15.1 | 6.1 | 68.5% | 68.5% | [5.3; 7.6] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss1: baseline → quic-prev | cpu_s_per_gib_total | 30.92 | 98.69 | 67.77 | 219.2% | -219.2% | [64.18; 70.52] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss1: baseline → quic-prev | chunk_wait_p95_ms | 87.6 | 46.9 | -40.7 | -46.5% | 46.5% | [-48.7; -30.8] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss0.5: baseline → quic-first | t_total_ms | 3 400 | 6 425 | 3 025 | 89.0% | -89.0% | [2 209; 3 535] | khác biệt: B kém hơn | 0.000183 |
| rtt20-loss0.5: baseline → quic-first | t_setup_ms | 133.7 | 94.3 | -39.3 | -29.4% | 29.4% | [-40.4; -38.2] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss0.5: baseline → quic-first | goodput_data_mbit | 53.0 | 26.9 | -26.1 | -49.2% | -49.2% | [-33.3; -16.3] | khác biệt: B kém hơn | 0.000183 |
| rtt20-loss0.5: baseline → quic-first | cpu_s_per_gib_total | 21.86 | 84.16 | 62.31 | 285.1% | -285.1% | [61.40; 64.38] | khác biệt: B kém hơn | 0.000183 |
| rtt20-loss0.5: baseline → quic-first | chunk_wait_p95_ms | 14.7 | 30.4 | 15.7 | 107.3% | -107.3% | [9.2; 18.3] | khác biệt: B kém hơn | 0.000183 |
| rtt20-loss1: baseline → quic-first | t_total_ms | 5 059 | 9 093 | 4 035 | 79.8% | -79.8% | [3 401; 4 667] | khác biệt: B kém hơn | 0.000183 |
| rtt20-loss1: baseline → quic-first | t_setup_ms | 134.8 | 94.7 | -40.1 | -29.7% | 29.7% | [-41.2; -38.7] | khác biệt: B tốt hơn | 0.000183 |
| rtt20-loss1: baseline → quic-first | goodput_data_mbit | 34.9 | 18.8 | -16.1 | -46.0% | -46.0% | [-19.7; -12.2] | khác biệt: B kém hơn | 0.000183 |
| rtt20-loss1: baseline → quic-first | cpu_s_per_gib_total | 23.35 | 89.79 | 66.44 | 284.5% | -284.5% | [64.42; 67.78] | khác biệt: B kém hơn | 0.000183 |
| rtt20-loss1: baseline → quic-first | chunk_wait_p95_ms | 20.5 | 44.9 | 24.3 | 118.6% | -118.6% | [13.2; 30.9] | khác biệt: B kém hơn | 0.000183 |
| rtt20-loss2: baseline → quic-first | t_total_ms | 7 379 | 13 820 | 6 442 | 87.3% | -87.3% | [5 648; 7 303] | khác biệt: B kém hơn | 0.000183 |
| rtt20-loss2: baseline → quic-first | t_setup_ms | 134.1 | 95.2 | -38.9 | -29.0% | 29.0% | [-56.7; -32.6] | khác biệt: B tốt hơn | 0.00131 |
| rtt20-loss2: baseline → quic-first | goodput_data_mbit | 23.5 | 12.3 | -11.2 | -47.7% | -47.7% | [-13.1; -9.1] | khác biệt: B kém hơn | 0.000183 |
| rtt20-loss2: baseline → quic-first | cpu_s_per_gib_total | 24.88 | 96.46 | 71.59 | 287.7% | -287.7% | [70.09; 75.09] | khác biệt: B kém hơn | 0.000183 |
| rtt20-loss2: baseline → quic-first | chunk_wait_p95_ms | 31.3 | 57.4 | 26.2 | 83.7% | -83.7% | [19.1; 31.6] | khác biệt: B kém hơn | 0.000183 |
| rtt20-loss5: baseline → quic-first | t_total_ms | 13 520 | 23 443 | 9 923 | 73.4% | -73.4% | [8 012; 10 840] | khác biệt: B kém hơn | 0.000183 |
| rtt20-loss5: baseline → quic-first | t_setup_ms | 135.3 | 94.0 | -41.3 | -30.5% | 30.5% | [-56.7; -19.2] | khác biệt: B tốt hơn | 0.00728 |
| rtt20-loss5: baseline → quic-first | goodput_data_mbit | 12.6 | 7.2 | -5.4 | -42.9% | -42.9% | [-6.3; -3.8] | khác biệt: B kém hơn | 0.000183 |
| rtt20-loss5: baseline → quic-first | cpu_s_per_gib_total | 29.90 | 111.71 | 81.81 | 273.6% | -273.6% | [80.00; 83.12] | khác biệt: B kém hơn | 0.000183 |
| rtt20-loss5: baseline → quic-first | chunk_wait_p95_ms | 51.9 | 105.4 | 53.5 | 102.9% | -102.9% | [29.8; 82.7] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss0: baseline → quic-first | t_total_ms | 3 254 | 2 697 | -557.1 | -17.1% | 17.1% | [-594.0; -524.8] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss0: baseline → quic-first | t_setup_ms | 576.1 | 375.4 | -200.7 | -34.8% | 34.8% | [-201.2; -199.4] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss0: baseline → quic-first | goodput_data_mbit | 75.6 | 87.8 | 12.2 | 16.1% | 16.1% | [11.1; 13.4] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss0: baseline → quic-first | cpu_s_per_gib_total | 22.03 | 75.05 | 53.02 | 240.6% | -240.6% | [51.94; 55.02] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss0: baseline → quic-first | chunk_wait_p95_ms | 4.0 | 6.4 | 2.3 | 58.0% | -58.0% | [1.9; 3.7] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss1: baseline → quic-first | t_total_ms | 19 865 | 45 641 | 25 776 | 129.8% | -129.8% | [24 248; 27 315] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss1: baseline → quic-first | t_setup_ms | 575.9 | 375.4 | -200.5 | -34.8% | 34.8% | [-233.4; -199.4] | khác biệt: B tốt hơn | 0.000183 |
| rtt100-loss1: baseline → quic-first | goodput_data_mbit | 9.0 | 3.7 | -5.2 | -58.3% | -58.3% | [-6.1; -4.8] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss1: baseline → quic-first | cpu_s_per_gib_total | 30.92 | 135.83 | 104.91 | 339.3% | -339.3% | [104.15; 107.80] | khác biệt: B kém hơn | 0.000183 |
| rtt100-loss1: baseline → quic-first | chunk_wait_p95_ms | 87.6 | 214.9 | 127.3 | 145.3% | -145.3% | [87.1; 165.2] | khác biệt: B kém hơn | 0.000183 |

## Kiểm tra mô phỏng mạng trước khi đo

| Batch / điểm | RTT danh định | RTT đo (min ping) | sai số | delay/chặng | iperf3 TCP (Mbit/s) | UDP mất (iperf3) | netem rơi |
|---|---|---|---|---|---|---|---|
| 20261217-141303 / rtt100-loss0 | 100.0 | 100.129 | 0.13% | 25.0000 | 88.4 | 0.00% | 0.00% |
| 20261217-141303 / rtt20-loss0.5 | 20.0 | 20.102 | 0.51% | 5.0000 | 18.9 | 0.47% | 0.47% |
| 20261217-141303 / rtt20-loss1 | 20.0 | 20.105 | 0.53% | 5.0000 | 15.0 | 0.98% | 0.98% |
| 20261217-141303 / rtt100-loss1 | 100.0 | 100.134 | 0.13% | 25.0000 | 5.6 | 1.06% | 1.07% |
| 20261217-141303 / rtt20-loss5 | 20.0 | 20.113 | 0.56% | 5.0000 | 3.8 | 4.95% | 4.96% |
| 20261217-141303 / rtt20-loss2 | 20.0 | 20.106 | 0.53% | 5.0000 | 8.4 | 2.00% | 2.00% |

