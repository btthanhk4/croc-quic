# OPT2 — Speed changes of 17/12: session set-up by RTT

*Sinh tự động bởi `benchmark/analysis/analyze.py` lúc 2026-12-17T02:42:53+00:00 từ batch 20261217-023623. Không sửa tay: chạy lại `make analyze`.*

Trung vị kèm khoảng tin cậy 95% bootstrap của trung vị (10 000 lần lấy mẫu lại). Lượt khởi động và lượt đo CPU profile không tính. Lượt lỗi được đếm nhưng không vào thống kê. Lượt bị máy chủ làm xáo trộn (đồng hồ, cấu hình ghi đĩa, nguồn điện) không tính vào cột thành công/đo và được liệt kê dưới bảng.

**Ghi chú cấu hình**

- Session set-up T3-T0 as in E2, with a 10 MiB file so that the runs are short. quic-reno runs the PAKE handshake with the relay (croc v11's), quic the direct admission over TLS.

## Từng ô (điểm × hệ thống)

| Điểm | Hệ thống | thành công/đo | Tổng (ms) | CI95 | CV | Setup T0→T3 (ms) | CI95 | Goodput dữ liệu (Mbit/s) | CI95 | CPU tổng (CPU-s/GiB) | RSS nhận (MiB) | chờ chunk P95 (ms) |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| default | baseline | 10/10 | 1 116 | [1 115; 1 119] | 2.3% | 134.6 | [134.2; 135.4] | 94.9 | [94.6; 94.9] | 19.52 | 34.5 | 3.88 |
| default | quic | 10/10 | 1 055 | [1 054; 1 056] | 0.1% | 75.0 | [74.9; 75.3] | 94.1 | [94.1; 94.2] | 41.61 | 34.5 | 7.05 |
| default | quic-reno | 10/10 | 1 075 | [1 074; 1 076] | 0.1% | 94.8 | [93.9; 95.5] | 94.1 | [94.1; 94.2] | 44.00 | 34.5 | 6.92 |
| rtt_ms=100 | baseline | 10/10 | 2 402 | [2 241; 2 466] | 4.9% | 576.0 | [575.4; 576.9] | 61.3 | [58.5; 69.5] | 21.32 | 34.5 | 11.10 |
| rtt_ms=100 | quic | 10/10 | 1 756 | [1 755; 1 756] | 0.0% | 315.4 | [315.1; 315.9] | 81.5 | [81.4; 81.5] | 49.24 | 34.5 | 7.42 |
| rtt_ms=100 | quic-reno | 10/10 | 1 816 | [1 815; 1 816] | 0.1% | 375.8 | [375.5; 376.1] | 81.4 | [81.4; 81.5] | 51.48 | 34.5 | 7.48 |
| rtt_ms=200 | baseline | 10/10 | 3 725 | [3 456; 3 934] | 6.8% | 1 126 | [1 126; 1 127] | 49.6 | [44.3; 59.0] | 22.22 | 34.5 | 4.72 |
| rtt_ms=200 | quic | 10/10 | 2 715 | [2 714; 2 715] | 0.0% | 616.2 | [615.9; 616.6] | 65.1 | [65.1; 65.2] | 55.92 | 34.5 | 8.08 |
| rtt_ms=200 | quic-reno | 10/10 | 2 823 | [2 823; 2 824] | 0.0% | 725.6 | [724.9; 727.0] | 65.1 | [65.1; 65.1] | 56.74 | 34.5 | 8.50 |

**CPU của cả máy trong lượt đo** (`host_cpu`: phần trăm thời gian CPU của mọi CPU cộng lại; iowait là lúc CPU rảnh mà còn I/O đĩa đang chờ; steal là lúc hypervisor giữ vCPU lại). Cột cuối chỉ kết luận khi mọi batch chạy với các nút dùng chung mọi CPU; khi mỗi nút có CPU riêng thì ghi —.

| Điểm | Hệ thống | bận, trung vị (%) | bận, lớn nhất (%) | iowait, trung vị (%) | steal, lớn nhất (%) | CPU là giới hạn (bận, trung vị ≥ 90%) |
|---|---|---|---|---|---|---|
| default | baseline | 9.8 | 10.8 | 0.0 | 0.39 | không |
| default | quic | 18.9 | 19.8 | 0.0 | 0.45 | không |
| default | quic-reno | 19.3 | 20.7 | 0.0 | 0.43 | không |
| rtt_ms=100 | baseline | 4.8 | 5.5 | 0.0 | 0.18 | không |
| rtt_ms=100 | quic | 12.9 | 13.4 | 0.0 | 0.00 | không |
| rtt_ms=100 | quic-reno | 12.5 | 13.4 | 0.0 | 0.24 | không |
| rtt_ms=200 | baseline | 3.3 | 3.8 | 0.0 | 0.12 | không |
| rtt_ms=200 | quic | 9.3 | 9.7 | 0.0 | 0.16 | không |
| rtt_ms=200 | quic-reno | 8.9 | 9.4 | 0.0 | 0.00 | không |

## So sánh A → B

Δ = trung vị B − trung vị A; "lợi ích của B" theo quy ước của đặc tả (dương là B tốt hơn: Δt = (tA − tB)/tA với thời gian, Δg = (gB − gA)/gA với goodput). CI95 của Δ bằng bootstrap độc lập từng nhóm. "Khác biệt" khi CI loại trừ 0 và |Δ| ≥ 5% trung vị A. p Mann–Whitney chỉ để tham khảo.

| So sánh | Chỉ số | A | B | Δ = B − A | Δ% | lợi ích của B | CI95 của Δ | Kết luận | p (MW) |
|---|---|---|---|---|---|---|---|---|---|
| default: quic-reno → quic | t_total_ms | 1 075 | 1 055 | -19.1 | -1.8% | 1.8% | [-20.6; -17.9] | không phân biệt được | 0.000183 |
| default: quic-reno → quic | t_setup_ms | 94.8 | 75.0 | -19.8 | -20.9% | 20.9% | [-20.5; -18.8] | khác biệt: B tốt hơn | 0.000183 |
| default: quic-reno → quic | goodput_data_mbit | 94.1 | 94.1 | 0.0 | 0.0% | 0.0% | [-0.1; 0.1] | không phân biệt được | 1 |
| default: quic-reno → quic | cpu_s_per_gib_total | 44.00 | 41.61 | -2.39 | -5.4% | 5.4% | [-4.09; -0.90] | khác biệt: B tốt hơn | 0.00459 |
| default: quic-reno → quic | chunk_wait_p95_ms | 6.9 | 7.0 | 0.1 | 1.8% | -1.8% | [-0.9; 1.5] | không phân biệt được | 0.623 |
| rtt_ms=100: quic-reno → quic | t_total_ms | 1 816 | 1 756 | -60.1 | -3.3% | 3.3% | [-60.7; -58.9] | không phân biệt được | 0.000183 |
| rtt_ms=100: quic-reno → quic | t_setup_ms | 375.8 | 315.4 | -60.4 | -16.1% | 16.1% | [-60.8; -59.9] | khác biệt: B tốt hơn | 0.000183 |
| rtt_ms=100: quic-reno → quic | goodput_data_mbit | 81.4 | 81.5 | 0.1 | 0.1% | 0.1% | [-0.0; 0.1] | không phân biệt được | 0.256 |
| rtt_ms=100: quic-reno → quic | cpu_s_per_gib_total | 51.48 | 49.24 | -2.23 | -4.3% | 4.3% | [-4.09; -0.87] | không phân biệt được | 0.00131 |
| rtt_ms=100: quic-reno → quic | chunk_wait_p95_ms | 7.5 | 7.4 | -0.1 | -0.7% | 0.7% | [-1.0; 0.9] | không phân biệt được | 1 |
| rtt_ms=200: quic-reno → quic | t_total_ms | 2 823 | 2 715 | -108.6 | -3.8% | 3.8% | [-109.9; -108.0] | không phân biệt được | 0.000183 |
| rtt_ms=200: quic-reno → quic | t_setup_ms | 725.6 | 616.2 | -109.4 | -15.1% | 15.1% | [-110.8; -108.7] | khác biệt: B tốt hơn | 0.000182 |
| rtt_ms=200: quic-reno → quic | goodput_data_mbit | 65.1 | 65.1 | -0.0 | -0.0% | -0.0% | [-0.1; 0.0] | không phân biệt được | 0.734 |
| rtt_ms=200: quic-reno → quic | cpu_s_per_gib_total | 56.74 | 55.92 | -0.82 | -1.4% | 1.4% | [-2.54; -0.01] | không phân biệt được | 0.0311 |
| rtt_ms=200: quic-reno → quic | chunk_wait_p95_ms | 8.5 | 8.1 | -0.4 | -5.0% | 5.0% | [-1.3; 0.5] | không phân biệt được | 0.273 |
| default: baseline → quic | t_total_ms | 1 116 | 1 055 | -60.7 | -5.4% | 5.4% | [-63.4; -59.4] | khác biệt: B tốt hơn | 0.000183 |
| default: baseline → quic | t_setup_ms | 134.6 | 75.0 | -59.6 | -44.3% | 44.3% | [-60.4; -59.1] | khác biệt: B tốt hơn | 0.000183 |
| default: baseline → quic | goodput_data_mbit | 94.9 | 94.1 | -0.7 | -0.8% | -0.8% | [-0.8; -0.4] | không phân biệt được | 0.00281 |
| default: baseline → quic | cpu_s_per_gib_total | 19.52 | 41.61 | 22.09 | 113.1% | -113.1% | [21.50; 22.43] | khác biệt: B kém hơn | 0.000182 |
| default: baseline → quic | chunk_wait_p95_ms | 3.9 | 7.0 | 3.2 | 81.5% | -81.5% | [2.6; 4.2] | khác biệt: B kém hơn | 0.000183 |
| rtt_ms=100: baseline → quic | t_total_ms | 2 402 | 1 756 | -646.5 | -26.9% | 26.9% | [-710.6; -484.9] | khác biệt: B tốt hơn | 0.000183 |
| rtt_ms=100: baseline → quic | t_setup_ms | 576.0 | 315.4 | -260.6 | -45.2% | 45.2% | [-261.6; -259.9] | khác biệt: B tốt hơn | 0.000183 |
| rtt_ms=100: baseline → quic | goodput_data_mbit | 61.3 | 81.5 | 20.2 | 32.9% | 32.9% | [12.0; 22.9] | khác biệt: B tốt hơn | 0.000183 |
| rtt_ms=100: baseline → quic | cpu_s_per_gib_total | 21.32 | 49.24 | 27.92 | 130.9% | -130.9% | [26.73; 29.72] | khác biệt: B kém hơn | 0.000183 |
| rtt_ms=100: baseline → quic | chunk_wait_p95_ms | 11.1 | 7.4 | -3.7 | -33.1% | 33.1% | [-8.9; 2.2] | không phân biệt được | 0.427 |
| rtt_ms=200: baseline → quic | t_total_ms | 3 725 | 2 715 | -1 010 | -27.1% | 27.1% | [-1 219; -741.4] | khác biệt: B tốt hơn | 0.000183 |
| rtt_ms=200: baseline → quic | t_setup_ms | 1 126 | 616.2 | -510.0 | -45.3% | 45.3% | [-510.6; -509.3] | khác biệt: B tốt hơn | 0.000183 |
| rtt_ms=200: baseline → quic | goodput_data_mbit | 49.6 | 65.1 | 15.5 | 31.2% | 31.2% | [6.1; 20.9] | khác biệt: B tốt hơn | 0.000183 |
| rtt_ms=200: baseline → quic | cpu_s_per_gib_total | 22.22 | 55.92 | 33.70 | 151.7% | -151.7% | [32.08; 34.88] | khác biệt: B kém hơn | 0.000183 |
| rtt_ms=200: baseline → quic | chunk_wait_p95_ms | 4.7 | 8.1 | 3.4 | 71.2% | -71.2% | [-10.2; 4.1] | không phân biệt được | 0.473 |
| default: baseline → quic-reno | t_total_ms | 1 116 | 1 075 | -41.6 | -3.7% | 3.7% | [-44.3; -39.9] | không phân biệt được | 0.000183 |
| default: baseline → quic-reno | t_setup_ms | 134.6 | 94.8 | -39.8 | -29.6% | 29.6% | [-41.1; -39.0] | khác biệt: B tốt hơn | 0.000183 |
| default: baseline → quic-reno | goodput_data_mbit | 94.9 | 94.1 | -0.8 | -0.8% | -0.8% | [-0.8; -0.5] | không phân biệt được | 0.00282 |
| default: baseline → quic-reno | cpu_s_per_gib_total | 19.52 | 44.00 | 24.47 | 125.4% | -125.4% | [22.81; 26.05] | khác biệt: B kém hơn | 0.000182 |
| default: baseline → quic-reno | chunk_wait_p95_ms | 3.9 | 6.9 | 3.0 | 78.3% | -78.3% | [1.9; 4.0] | khác biệt: B kém hơn | 0.00033 |
| rtt_ms=100: baseline → quic-reno | t_total_ms | 2 402 | 1 816 | -586.4 | -24.4% | 24.4% | [-650.5; -424.8] | khác biệt: B tốt hơn | 0.000183 |
| rtt_ms=100: baseline → quic-reno | t_setup_ms | 576.0 | 375.8 | -200.2 | -34.8% | 34.8% | [-201.2; -199.6] | khác biệt: B tốt hơn | 0.000183 |
| rtt_ms=100: baseline → quic-reno | goodput_data_mbit | 61.3 | 81.4 | 20.1 | 32.8% | 32.8% | [11.9; 22.9] | khác biệt: B tốt hơn | 0.000182 |
| rtt_ms=100: baseline → quic-reno | cpu_s_per_gib_total | 21.32 | 51.48 | 30.15 | 141.4% | -141.4% | [29.70; 31.89] | khác biệt: B kém hơn | 0.000182 |
| rtt_ms=100: baseline → quic-reno | chunk_wait_p95_ms | 11.1 | 7.5 | -3.6 | -32.6% | 32.6% | [-9.0; 2.4] | không phân biệt được | 0.385 |
| rtt_ms=200: baseline → quic-reno | t_total_ms | 3 725 | 2 823 | -901.4 | -24.2% | 24.2% | [-1 110; -632.9] | khác biệt: B tốt hơn | 0.000183 |
| rtt_ms=200: baseline → quic-reno | t_setup_ms | 1 126 | 725.6 | -400.6 | -35.6% | 35.6% | [-401.3; -399.1] | khác biệt: B tốt hơn | 0.000182 |
| rtt_ms=200: baseline → quic-reno | goodput_data_mbit | 49.6 | 65.1 | 15.5 | 31.2% | 31.2% | [6.2; 20.9] | khác biệt: B tốt hơn | 0.000182 |
| rtt_ms=200: baseline → quic-reno | cpu_s_per_gib_total | 22.22 | 56.74 | 34.52 | 155.3% | -155.3% | [33.47; 36.13] | khác biệt: B kém hơn | 0.000182 |
| rtt_ms=200: baseline → quic-reno | chunk_wait_p95_ms | 4.7 | 8.5 | 3.8 | 80.3% | -80.3% | [-9.9; 4.7] | không phân biệt được | 0.473 |

## Kiểm tra mô phỏng mạng trước khi đo

| Batch / điểm | RTT danh định | RTT đo (min ping) | sai số | delay/chặng | iperf3 TCP (Mbit/s) | UDP mất (iperf3) | netem rơi |
|---|---|---|---|---|---|---|---|
| 20261217-023623 / workload=10MiB, rtt_ms=200, loss_pct=0, rate_mbit=100 | 200.0 | 200.114 | 0.06% | 50.0000 | 77.9 | 0.00% | 0.00% |
| 20261217-023623 / workload=10MiB, rtt_ms=20, loss_pct=0, rate_mbit=100 | 20.0 | 20.116 | 0.58% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261217-023623 / workload=10MiB, rtt_ms=100, loss_pct=0, rate_mbit=100 | 100.0 | 100.139 | 0.14% | 25.0000 | 87.7 | 0.00% | 0.00% |

