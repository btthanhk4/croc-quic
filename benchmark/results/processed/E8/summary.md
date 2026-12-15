# E8 — Many files

*Sinh tự động bởi `benchmark/analysis/analyze.py` lúc 2026-12-15T03:10:34+00:00 từ batch 20261214-181803. Không sửa tay: chạy lại `make analyze`.*

Trung vị kèm khoảng tin cậy 95% bootstrap của trung vị (10 000 lần lấy mẫu lại). Lượt khởi động và lượt đo CPU profile không tính. Lượt lỗi được đếm nhưng không vào thống kê. Lượt bị máy chủ làm xáo trộn (đồng hồ, cấu hình ghi đĩa, nguồn điện) không tính vào cột thành công/đo và được liệt kê dưới bảng.

**Ghi chú cấu hình**

- D6 chunk interleaving is not implemented (a SHOULD in the spec); E8 compares croc v11 and croc-quic, both sequential.
- Scope: 1 GiB and the 200-file mixed set (827.6 MiB) run 1 warm-up + 6 runs.

## Từng ô (điểm × hệ thống)

| Điểm | Hệ thống | thành công/đo | Tổng (ms) | CI95 | CV | Setup T0→T3 (ms) | CI95 | Goodput dữ liệu (Mbit/s) | CI95 | CPU tổng (CPU-s/GiB) | RSS nhận (MiB) | chờ chunk P95 (ms) |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 1GiB | baseline | 6/6 | 90 466 | [90 462; 90 471] | 0.0% | 146.9 | [143.7; 151.0] | 95.5 | [95.5; 95.5] | 8.43 | 37.4 | 3.14 |
| 1GiB | quic | 6/6 | 90 634 | [90 631; 90 638] | 0.0% | 104.0 | [101.2; 105.7] | 95.3 | [95.3; 95.3] | 33.64 | 37.1 | 6.99 |
| 100x1MiB | baseline | 10/10 | 9 583 | [9 577; 9 694] | 0.7% | 137.6 | [135.2; 139.0] | 90.0 | [89.0; 90.1] | 11.45 | 37.2 | — |
| 100x1MiB | quic | 10/10 | 9 521 | [9 514; 9 528] | 0.1% | 95.3 | [94.9; 96.2] | 90.0 | [90.0; 90.1] | 34.62 | 37.2 | — |
| 1000x100KiB | baseline | 10/10 | 9 659 | [9 636; 9 729] | 0.8% | 143.6 | [142.0; 144.2] | 87.7 | [86.9; 87.9] | 14.11 | 37.1 | — |
| 1000x100KiB | quic | 10/10 | 9 559 | [9 553; 9 567] | 0.1% | 102.9 | [100.0; 104.6] | 88.0 | [87.9; 88.1] | 37.62 | 37.1 | — |
| mixed:200:1KiB:50MiB | baseline | 6/6 | 76 302 | [76 281; 76 329] | 0.0% | 146.9 | [143.7; 150.8] | 91.4 | [91.3; 91.4] | 8.27 | 37.1 | 5.45 |
| mixed:200:1KiB:50MiB | quic | 6/6 | 76 293 | [76 288; 76 327] | 0.0% | 104.8 | [104.4; 107.3] | 91.4 | [91.3; 91.4] | 33.43 | 37.2 | 7.14 |
| tree:3:4:5:1MiB | baseline | 10/10 | 10 090 | [10 049; 10 129] | 0.5% | 137.9 | [135.7; 138.9] | 89.7 | [89.3; 90.0] | 11.91 | 37.1 | — |
| tree:3:4:5:1MiB | quic | 10/10 | 9 993 | [9 978; 10 000] | 0.2% | 96.6 | [96.3; 97.3] | 90.0 | [89.9; 90.2] | 34.52 | 37.1 | — |

**CPU của cả máy trong lượt đo** (`host_cpu`: phần trăm thời gian CPU của mọi CPU cộng lại; iowait là lúc CPU rảnh mà còn I/O đĩa đang chờ; steal là lúc hypervisor giữ vCPU lại). Cột cuối chỉ kết luận khi mọi batch chạy với các nút dùng chung mọi CPU; khi mỗi nút có CPU riêng thì ghi —.

| Điểm | Hệ thống | bận, trung vị (%) | bận, lớn nhất (%) | iowait, trung vị (%) | steal, lớn nhất (%) | CPU là giới hạn (bận, trung vị ≥ 90%) |
|---|---|---|---|---|---|---|
| 1GiB | baseline | 6.3 | 7.1 | 1.6 | 0.06 | không |
| 1GiB | quic | 19.5 | 20.6 | 1.3 | 0.05 | không |
| 100x1MiB | baseline | 7.9 | 8.3 | 1.3 | 0.05 | không |
| 100x1MiB | quic | 18.4 | 19.5 | 1.3 | 0.05 | không |
| 1000x100KiB | baseline | 9.1 | 9.6 | 2.0 | 0.05 | không |
| 1000x100KiB | quic | 19.5 | 20.8 | 2.1 | 0.05 | không |
| mixed:200:1KiB:50MiB | baseline | 5.7 | 6.0 | 0.9 | 0.04 | không |
| mixed:200:1KiB:50MiB | quic | 18.6 | 19.3 | 1.0 | 0.04 | không |
| tree:3:4:5:1MiB | baseline | 8.2 | 8.8 | 1.3 | 0.05 | không |
| tree:3:4:5:1MiB | quic | 18.4 | 19.9 | 1.3 | 0.05 | không |

## So sánh A → B

Δ = trung vị B − trung vị A; "lợi ích của B" theo quy ước của đặc tả (dương là B tốt hơn: Δt = (tA − tB)/tA với thời gian, Δg = (gB − gA)/gA với goodput). CI95 của Δ bằng bootstrap độc lập từng nhóm. "Khác biệt" khi CI loại trừ 0 và |Δ| ≥ 5% trung vị A. p Mann–Whitney chỉ để tham khảo.

| So sánh | Chỉ số | A | B | Δ = B − A | Δ% | lợi ích của B | CI95 của Δ | Kết luận | p (MW) |
|---|---|---|---|---|---|---|---|---|---|
| 1GiB: baseline → quic | t_total_ms | 90 466 | 90 634 | 167.4 | 0.2% | -0.2% | [161.1; 173.9] | không phân biệt được | 0.00507 |
| 1GiB: baseline → quic | t_setup_ms | 146.9 | 104.0 | -42.9 | -29.2% | 29.2% | [-47.6; -39.4] | khác biệt: B tốt hơn | 0.00507 |
| 1GiB: baseline → quic | goodput_data_mbit | 95.5 | 95.3 | -0.2 | -0.2% | -0.2% | [-0.2; -0.2] | không phân biệt được | 0.0047 |
| 1GiB: baseline → quic | cpu_s_per_gib_total | 8.43 | 33.64 | 25.21 | 299.0% | -299.0% | [24.00; 26.23] | khác biệt: B kém hơn | 0.00507 |
| 1GiB: baseline → quic | chunk_wait_p95_ms | 3.1 | 7.0 | 3.9 | 122.5% | -122.5% | [3.6; 4.0] | khác biệt: B kém hơn | 0.00507 |
| 100x1MiB: baseline → quic | t_total_ms | 9 583 | 9 521 | -61.7 | -0.6% | 0.6% | [-172.4; -51.5] | không phân biệt được | 0.000183 |
| 100x1MiB: baseline → quic | t_setup_ms | 137.6 | 95.3 | -42.3 | -30.7% | 30.7% | [-43.7; -39.6] | khác biệt: B tốt hơn | 0.000183 |
| 100x1MiB: baseline → quic | goodput_data_mbit | 90.0 | 90.0 | 0.0 | 0.1% | 0.1% | [-0.0; 1.1] | không phân biệt được | 0.212 |
| 100x1MiB: baseline → quic | cpu_s_per_gib_total | 11.45 | 34.62 | 23.18 | 202.5% | -202.5% | [22.72; 23.99] | khác biệt: B kém hơn | 0.000183 |
| 1000x100KiB: baseline → quic | t_total_ms | 9 659 | 9 559 | -100.0 | -1.0% | 1.0% | [-178.8; -76.1] | không phân biệt được | 0.000183 |
| 1000x100KiB: baseline → quic | t_setup_ms | 143.6 | 102.9 | -40.7 | -28.3% | 28.3% | [-43.8; -38.2] | khác biệt: B tốt hơn | 0.000183 |
| 1000x100KiB: baseline → quic | goodput_data_mbit | 87.7 | 88.0 | 0.3 | 0.4% | 0.4% | [0.1; 1.1] | không phân biệt được | 0.00171 |
| 1000x100KiB: baseline → quic | cpu_s_per_gib_total | 14.11 | 37.62 | 23.52 | 166.7% | -166.7% | [22.77; 23.98] | khác biệt: B kém hơn | 0.000183 |
| mixed:200:1KiB:50MiB: baseline → quic | t_total_ms | 76 302 | 76 293 | -9.2 | -0.0% | 0.0% | [-35.4; 29.8] | không phân biệt được | 0.81 |
| mixed:200:1KiB:50MiB: baseline → quic | t_setup_ms | 146.9 | 104.8 | -42.1 | -28.6% | 28.6% | [-45.7; -38.6] | khác biệt: B tốt hơn | 0.00507 |
| mixed:200:1KiB:50MiB: baseline → quic | goodput_data_mbit | 91.4 | 91.4 | 0.0 | 0.0% | 0.0% | [-0.0; 0.0] | không phân biệt được | 0.936 |
| mixed:200:1KiB:50MiB: baseline → quic | cpu_s_per_gib_total | 8.27 | 33.43 | 25.16 | 304.3% | -304.3% | [24.06; 26.38] | khác biệt: B kém hơn | 0.00507 |
| mixed:200:1KiB:50MiB: baseline → quic | chunk_wait_p95_ms | 5.5 | 7.1 | 1.7 | 31.0% | -31.0% | [1.5; 1.9] | khác biệt: B kém hơn | 0.00507 |
| tree:3:4:5:1MiB: baseline → quic | t_total_ms | 10 090 | 9 993 | -96.2 | -1.0% | 1.0% | [-137.5; -53.5] | không phân biệt được | 0.000183 |
| tree:3:4:5:1MiB: baseline → quic | t_setup_ms | 137.9 | 96.6 | -41.3 | -30.0% | 30.0% | [-42.3; -38.9] | khác biệt: B tốt hơn | 0.000183 |
| tree:3:4:5:1MiB: baseline → quic | goodput_data_mbit | 89.7 | 90.0 | 0.3 | 0.4% | 0.4% | [-0.0; 0.7] | không phân biệt được | 0.0257 |
| tree:3:4:5:1MiB: baseline → quic | cpu_s_per_gib_total | 11.91 | 34.52 | 22.61 | 189.8% | -189.8% | [21.99; 24.07] | khác biệt: B kém hơn | 0.000183 |

## Kiểm tra mô phỏng mạng trước khi đo

| Batch / điểm | RTT danh định | RTT đo (min ping) | sai số | delay/chặng | iperf3 TCP (Mbit/s) | UDP mất (iperf3) | netem rơi |
|---|---|---|---|---|---|---|---|
| 20261214-181803 / workload=1000x100KiB, rtt_ms=20, loss_pct=0, rate_mbit=100 | 20.0 | 20.140 | 0.70% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261214-181803 / workload=100x1MiB, rtt_ms=20, loss_pct=0, rate_mbit=100 | 20.0 | 20.109 | 0.55% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261214-181803 / workload=tree:3:4:5:1MiB, rtt_ms=20, loss_pct=0, rate_mbit=100 | 20.0 | 20.107 | 0.53% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261214-181803 / workload=1GiB, rtt_ms=20, loss_pct=0, rate_mbit=100 | 20.0 | 20.113 | 0.56% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261214-181803 / workload=mixed:200:1KiB:50MiB, rtt_ms=20, loss_pct=0, rate_mbit=100 | 20.0 | 20.105 | 0.53% | 5.0000 | 94.7 | 0.00% | 0.00% |

