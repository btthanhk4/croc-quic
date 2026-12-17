# OPT8 — Third round: packet loss on a path between continents

*Sinh tự động bởi `benchmark/analysis/analyze.py` lúc 2026-12-17T15:22:04+00:00 từ batch 20261217-145507. Không sửa tay: chạy lại `make analyze`.*

Trung vị kèm khoảng tin cậy 95% bootstrap của trung vị (10 000 lần lấy mẫu lại). Lượt khởi động và lượt đo CPU profile không tính. Lượt lỗi được đếm nhưng không vào thống kê. Lượt bị máy chủ làm xáo trộn (đồng hồ, cấu hình ghi đĩa, nguồn điện) không tính vào cột thành công/đo và được liệt kê dưới bảng.

**Ghi chú cấu hình**

- An end-to-end RTT of 290 ms is two clients in Vietnam and a relay in Sydney.
- quic-first is croc-quic as in E1 to E8, before any speed change; quic is the build under test.

## Từng ô (điểm × hệ thống)

| Điểm | Hệ thống | thành công/đo | Tổng (ms) | CI95 | CV | Setup T0→T3 (ms) | CI95 | Goodput dữ liệu (Mbit/s) | CI95 | CPU tổng (CPU-s/GiB) | RSS nhận (MiB) | chờ chunk P95 (ms) |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| rtt290-loss0 | baseline | 8/8 | 5 832 | [5 675; 5 975] | 2.9% | 1 330 | [1 329; 1 330] | 52.7 | [50.4; 55.4] | 22.65 | 35.2 | 3.81 |
| rtt290-loss0 | quic | 8/8 | 2 888 | [2 887; 2 889] | 0.1% | 596.8 | [596.4; 597.8] | 78.2 | [78.2; 78.3] | 77.06 | 35.2 | 7.59 |
| rtt290-loss0 | quic-first | 9/9 | 4 652 | [4 651; 4 657] | 0.1% | 1 041 | [1 040; 1 042] | 69.0 | [69.0; 69.0] | 81.10 | 35.2 | 6.89 |
| rtt290-loss1 | baseline | 6/6 | 56 528 | [42 649; 62 854] | 17.8% | 1 329 | [1 328; 1 330] | 3.1 | [2.8; 4.2] | 44.56 | 35.2 | 235.32 |
| rtt290-loss1 | quic | 8/8 | 3 021 | [3 017; 3 029] | 0.2% | 597.2 | [596.9; 598.0] | 73.6 | [73.4; 73.8] | 77.67 | 35.2 | 21.00 |
| rtt290-loss1 | quic-first | 5/5 | 124 855 | [114 278; 132 845] | 5.4% | 1 041 | [1 041; 1 042] | 1.4 | [1.3; 1.5] | 194.49 | 35.2 | 650.61 |

**CPU của cả máy trong lượt đo** (`host_cpu`: phần trăm thời gian CPU của mọi CPU cộng lại; iowait là lúc CPU rảnh mà còn I/O đĩa đang chờ; steal là lúc hypervisor giữ vCPU lại). Cột cuối chỉ kết luận khi mọi batch chạy với các nút dùng chung mọi CPU; khi mỗi nút có CPU riêng thì ghi —.

| Điểm | Hệ thống | bận, trung vị (%) | bận, lớn nhất (%) | iowait, trung vị (%) | steal, lớn nhất (%) | CPU là giới hạn (bận, trung vị ≥ 90%) |
|---|---|---|---|---|---|---|
| rtt290-loss0 | baseline | 4.6 | 6.5 | 0.0 | 0.08 | không |
| rtt290-loss0 | quic | 23.8 | 29.5 | 0.0 | 0.16 | không |
| rtt290-loss0 | quic-first | 15.1 | 19.9 | 0.0 | 0.10 | không |
| rtt290-loss1 | baseline | 1.1 | 1.7 | 0.1 | 0.01 | không |
| rtt290-loss1 | quic | 23.4 | 30.3 | 0.0 | 0.15 | không |
| rtt290-loss1 | quic-first | 1.9 | 2.1 | 0.0 | 0.01 | không |

**Mất gói thật sự trong lượt đo** (bộ đếm của netem trên relay → receiver: số lần rơi trên số gói). So sánh hai hệ thống chỉ công bằng khi tỉ lệ này bằng tỉ lệ cấu hình ở cả hai; tỉ lệ thấp hơn hẳn nghĩa là netem làm rơi cả lô gói như một gói (`benchmark/harness/lab.py`, `set_offload`).

| Điểm | Hệ thống | cấu hình (%) | đo được, trung vị (%) | nhỏ nhất–lớn nhất (%) | đạt (lệch ≤ 25%) |
|---|---|---|---|---|---|
| rtt290-loss1 | baseline | 1 | 1.033 | 0.946–1.147 | có |
| rtt290-loss1 | quic | 1 | 1.008 | 0.927–1.137 | có |
| rtt290-loss1 | quic-first | 1 | 0.964 | 0.877–1.036 | có |

## So sánh A → B

Δ = trung vị B − trung vị A; "lợi ích của B" theo quy ước của đặc tả (dương là B tốt hơn: Δt = (tA − tB)/tA với thời gian, Δg = (gB − gA)/gA với goodput). CI95 của Δ bằng bootstrap độc lập từng nhóm. "Khác biệt" khi CI loại trừ 0 và |Δ| ≥ 5% trung vị A. p Mann–Whitney chỉ để tham khảo.

| So sánh | Chỉ số | A | B | Δ = B − A | Δ% | lợi ích của B | CI95 của Δ | Kết luận | p (MW) |
|---|---|---|---|---|---|---|---|---|---|
| rtt290-loss0: quic-first → quic | t_total_ms | 4 652 | 2 888 | -1 764 | -37.9% | 37.9% | [-1 769; -1 763] | khác biệt: B tốt hơn | 0.000636 |
| rtt290-loss0: quic-first → quic | t_setup_ms | 1 041 | 596.8 | -443.9 | -42.7% | 42.7% | [-445.1; -442.8] | khác biệt: B tốt hơn | 0.000636 |
| rtt290-loss0: quic-first → quic | goodput_data_mbit | 69.0 | 78.2 | 9.3 | 13.4% | 13.4% | [9.2; 9.3] | khác biệt: B tốt hơn | 0.000636 |
| rtt290-loss0: quic-first → quic | cpu_s_per_gib_total | 81.10 | 77.06 | -4.04 | -5.0% | 5.0% | [-5.59; -2.32] | không phân biệt được | 0.000636 |
| rtt290-loss0: quic-first → quic | chunk_wait_p95_ms | 6.9 | 7.6 | 0.7 | 10.3% | -10.3% | [-0.8; 1.3] | không phân biệt được | 0.47 |
| rtt290-loss1: quic-first → quic | t_total_ms | 124 855 | 3 021 | -121 834 | -97.6% | 97.6% | [-129 824; -111 256] | khác biệt: B tốt hơn | 0.00431 |
| rtt290-loss1: quic-first → quic | t_setup_ms | 1 041 | 597.2 | -443.8 | -42.6% | 42.6% | [-444.8; -443.0] | khác biệt: B tốt hơn | 0.00431 |
| rtt290-loss1: quic-first → quic | goodput_data_mbit | 1.4 | 73.6 | 72.3 | 5 271% | 5 271% | [72.0; 72.5] | khác biệt: B tốt hơn | 0.00431 |
| rtt290-loss1: quic-first → quic | cpu_s_per_gib_total | 194.49 | 77.67 | -116.82 | -60.1% | 60.1% | [-136.63; -102.73] | khác biệt: B tốt hơn | 0.00431 |
| rtt290-loss1: quic-first → quic | chunk_wait_p95_ms | 650.6 | 21.0 | -629.6 | -96.8% | 96.8% | [-730.7; -479.7] | khác biệt: B tốt hơn | 0.00431 |
| rtt290-loss0: baseline → quic | t_total_ms | 5 832 | 2 888 | -2 944 | -50.5% | 50.5% | [-3 087; -2 788] | khác biệt: B tốt hơn | 0.000939 |
| rtt290-loss0: baseline → quic | t_setup_ms | 1 330 | 596.8 | -732.7 | -55.1% | 55.1% | [-733.6; -731.6] | khác biệt: B tốt hơn | 0.000939 |
| rtt290-loss0: baseline → quic | goodput_data_mbit | 52.7 | 78.2 | 25.6 | 48.5% | 48.5% | [22.9; 27.9] | khác biệt: B tốt hơn | 0.000939 |
| rtt290-loss0: baseline → quic | cpu_s_per_gib_total | 22.65 | 77.06 | 54.42 | 240.3% | -240.3% | [52.83; 55.51] | khác biệt: B kém hơn | 0.000939 |
| rtt290-loss0: baseline → quic | chunk_wait_p95_ms | 3.8 | 7.6 | 3.8 | 99.1% | -99.1% | [2.9; 4.6] | khác biệt: B kém hơn | 0.000939 |
| rtt290-loss1: baseline → quic | t_total_ms | 56 528 | 3 021 | -53 506 | -94.7% | 94.7% | [-59 830; -39 630] | khác biệt: B tốt hơn | 0.00241 |
| rtt290-loss1: baseline → quic | t_setup_ms | 1 329 | 597.2 | -732.2 | -55.1% | 55.1% | [-733.2; -730.7] | khác biệt: B tốt hơn | 0.00241 |
| rtt290-loss1: baseline → quic | goodput_data_mbit | 3.1 | 73.6 | 70.5 | 2 250% | 2 250% | [69.4; 71.0] | khác biệt: B tốt hơn | 0.00241 |
| rtt290-loss1: baseline → quic | cpu_s_per_gib_total | 44.56 | 77.67 | 33.11 | 74.3% | -74.3% | [29.83; 39.23] | khác biệt: B kém hơn | 0.00241 |
| rtt290-loss1: baseline → quic | chunk_wait_p95_ms | 235.3 | 21.0 | -214.3 | -91.1% | 91.1% | [-265.2; -152.9] | khác biệt: B tốt hơn | 0.00241 |
| rtt290-loss0: baseline → quic-first | t_total_ms | 5 832 | 4 652 | -1 180 | -20.2% | 20.2% | [-1 323; -1 024] | khác biệt: B tốt hơn | 0.000636 |
| rtt290-loss0: baseline → quic-first | t_setup_ms | 1 330 | 1 041 | -288.8 | -21.7% | 21.7% | [-289.8; -287.6] | khác biệt: B tốt hơn | 0.000636 |
| rtt290-loss0: baseline → quic-first | goodput_data_mbit | 52.7 | 69.0 | 16.3 | 30.9% | 30.9% | [13.6; 18.6] | khác biệt: B tốt hơn | 0.000636 |
| rtt290-loss0: baseline → quic-first | cpu_s_per_gib_total | 22.65 | 81.10 | 58.45 | 258.1% | -258.1% | [56.90; 58.87] | khác biệt: B kém hơn | 0.000636 |
| rtt290-loss0: baseline → quic-first | chunk_wait_p95_ms | 3.8 | 6.9 | 3.1 | 80.6% | -80.6% | [2.4; 4.5] | khác biệt: B kém hơn | 0.000636 |
| rtt290-loss1: baseline → quic-first | t_total_ms | 56 528 | 124 855 | 68 327 | 120.9% | -120.9% | [57 750; 83 377] | khác biệt: B kém hơn | 0.00811 |
| rtt290-loss1: baseline → quic-first | t_setup_ms | 1 329 | 1 041 | -288.5 | -21.7% | 21.7% | [-289.4; -287.0] | khác biệt: B tốt hơn | 0.00811 |
| rtt290-loss1: baseline → quic-first | goodput_data_mbit | 3.1 | 1.4 | -1.8 | -56.2% | -56.2% | [-2.8; -1.4] | khác biệt: B kém hơn | 0.00811 |
| rtt290-loss1: baseline → quic-first | cpu_s_per_gib_total | 44.56 | 194.49 | 149.93 | 336.4% | -336.4% | [135.84; 170.80] | khác biệt: B kém hơn | 0.00811 |
| rtt290-loss1: baseline → quic-first | chunk_wait_p95_ms | 235.3 | 650.6 | 415.3 | 176.5% | -176.5% | [229.0; 541.9] | khác biệt: B kém hơn | 0.00811 |

## Kiểm tra mô phỏng mạng trước khi đo

| Batch / điểm | RTT danh định | RTT đo (min ping) | sai số | delay/chặng | iperf3 TCP (Mbit/s) | UDP mất (iperf3) | netem rơi |
|---|---|---|---|---|---|---|---|
| 20261217-145507 / rtt290-loss0 | 290.0 | 290.121 | 0.04% | 72.5000 | 66.0 | 0.00% | 0.00% |
| 20261217-145507 / rtt290-loss1 | 290.0 | 290.117 | 0.04% | 72.5000 | 4.2 | 1.05% | 1.08% |

