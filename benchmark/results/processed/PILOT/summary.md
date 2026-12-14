# PILOT — Harness smoke test: 10 MiB at the default operating point

*Sinh tự động bởi `benchmark/analysis/analyze.py` lúc 2026-12-14T15:16:24+00:00 từ batch 20261214-145758. Không sửa tay: chạy lại `make analyze`.*

Trung vị kèm khoảng tin cậy 95% bootstrap của trung vị (10 000 lần lấy mẫu lại). Lượt khởi động và lượt đo CPU profile không tính. Lượt lỗi được đếm nhưng không vào thống kê. Lượt bị máy chủ làm xáo trộn (đồng hồ, cấu hình ghi đĩa, nguồn điện) không tính vào cột thành công/đo và được liệt kê dưới bảng.

## Từng ô (điểm × hệ thống)

| Điểm | Hệ thống | thành công/đo | Tổng (ms) | CI95 | CV | Setup T0→T3 (ms) | CI95 | Goodput dữ liệu (Mbit/s) | CI95 | CPU tổng (CPU-s/GiB) | RSS nhận (MiB) | chờ chunk P95 (ms) |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 10MiB | baseline | 2/2 | 1 115 | [1 115; 1 116] | 0.1% | 134.9 | [134.6; 135.1] | 94.9 | [94.9; 94.9] | 19.18 | 34.6 | 3.72 |
| 10MiB | quic | 2/2 | 1 072 | [1 072; 1 073] | 0.1% | 92.7 | [92.3; 93.1] | 94.1 | [94.0; 94.1] | 38.55 | 34.6 | 7.31 |
| 10x1MiB | baseline | 2/2 | 1 167 | [1 167; 1 168] | 0.1% | 133.3 | [133.1; 133.4] | 89.8 | [89.8; 89.9] | 20.18 | 34.6 | — |
| 10x1MiB | quic | 2/2 | 1 131 | [1 131; 1 131] | 0.0% | 94.6 | [93.4; 95.7] | 88.9 | [88.8; 89.0] | 45.78 | 34.7 | — |

**CPU của cả máy trong lượt đo** (`host_cpu`: phần trăm thời gian CPU của mọi CPU cộng lại; iowait là lúc CPU rảnh mà còn I/O đĩa đang chờ; steal là lúc hypervisor giữ vCPU lại). Cột cuối chỉ kết luận khi mọi batch chạy với các nút dùng chung mọi CPU; khi mỗi nút có CPU riêng thì ghi —.

| Điểm | Hệ thống | bận, trung vị (%) | bận, lớn nhất (%) | iowait, trung vị (%) | steal, lớn nhất (%) | CPU là giới hạn (bận, trung vị ≥ 90%) |
|---|---|---|---|---|---|---|
| 10MiB | baseline | 9.0 | 9.4 | 0.0 | 0.39 | không |
| 10MiB | quic | 16.9 | 17.9 | 0.0 | 0.00 | không |
| 10x1MiB | baseline | 10.0 | 10.2 | 0.9 | 0.00 | không |
| 10x1MiB | quic | 19.3 | 20.4 | 1.2 | 0.00 | không |

## So sánh A → B

Δ = trung vị B − trung vị A; "lợi ích của B" theo quy ước của đặc tả (dương là B tốt hơn: Δt = (tA − tB)/tA với thời gian, Δg = (gB − gA)/gA với goodput). CI95 của Δ bằng bootstrap độc lập từng nhóm. "Khác biệt" khi CI loại trừ 0 và |Δ| ≥ 5% trung vị A. p Mann–Whitney chỉ để tham khảo.

| So sánh | Chỉ số | A | B | Δ = B − A | Δ% | lợi ích của B | CI95 của Δ | Kết luận | p (MW) |
|---|---|---|---|---|---|---|---|---|---|
| 10MiB: baseline → quic | t_total_ms | 1 115 | 1 072 | -43.3 | -3.9% | 3.9% | [-44.3; -42.2] | không phân biệt được | 0.245 |
| 10MiB: baseline → quic | t_setup_ms | 134.9 | 92.7 | -42.2 | -31.3% | 31.3% | [-42.8; -41.5] | khác biệt: B tốt hơn | 0.245 |
| 10MiB: baseline → quic | goodput_data_mbit | 94.9 | 94.1 | -0.8 | -0.9% | -0.9% | [-0.8; -0.8] | không phân biệt được | 0.245 |
| 10MiB: baseline → quic | cpu_s_per_gib_total | 19.18 | 38.55 | 19.37 | 101.0% | -101.0% | [17.13; 21.62] | khác biệt: B kém hơn | 0.245 |
| 10MiB: baseline → quic | chunk_wait_p95_ms | 3.7 | 7.3 | 3.6 | 96.5% | -96.5% | [3.3; 3.8] | khác biệt: B kém hơn | 0.245 |
| 10x1MiB: baseline → quic | t_total_ms | 1 167 | 1 131 | -36.3 | -3.1% | 3.1% | [-36.8; -35.8] | không phân biệt được | 0.245 |
| 10x1MiB: baseline → quic | t_setup_ms | 133.3 | 94.6 | -38.7 | -29.0% | 29.0% | [-40.0; -37.4] | khác biệt: B tốt hơn | 0.245 |
| 10x1MiB: baseline → quic | goodput_data_mbit | 89.8 | 88.9 | -0.9 | -1.1% | -1.1% | [-1.1; -0.8] | không phân biệt được | 0.245 |
| 10x1MiB: baseline → quic | cpu_s_per_gib_total | 20.18 | 45.78 | 25.59 | 126.8% | -126.8% | [24.38; 26.81] | khác biệt: B kém hơn | 0.245 |

## Kiểm tra mô phỏng mạng trước khi đo

| Batch / điểm | RTT danh định | RTT đo (min ping) | sai số | delay/chặng | iperf3 TCP (Mbit/s) | UDP mất (iperf3) | netem rơi |
|---|---|---|---|---|---|---|---|
| 20261214-145758 / workload=10x1MiB, rtt_ms=20, loss_pct=0, rate_mbit=100 | 20.0 | 20.130 | 0.65% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261214-145758 / workload=10MiB, rtt_ms=20, loss_pct=0, rate_mbit=100 | 20.0 | 20.109 | 0.55% | 5.0000 | 94.7 | 0.00% | 0.00% |

