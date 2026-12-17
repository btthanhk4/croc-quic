# OPT6 — Third round: many files

*Sinh tự động bởi `benchmark/analysis/analyze.py` lúc 2026-12-17T15:42:51+00:00 từ batch 20261217-153747. Không sửa tay: chạy lại `make analyze`.*

Trung vị kèm khoảng tin cậy 95% bootstrap của trung vị (10 000 lần lấy mẫu lại). Lượt khởi động và lượt đo CPU profile không tính. Lượt lỗi được đếm nhưng không vào thống kê. Lượt bị máy chủ làm xáo trộn (đồng hồ, cấu hình ghi đĩa, nguồn điện) không tính vào cột thành công/đo và được liệt kê dưới bảng.

**Ghi chú cấu hình**

- quic-first is croc-quic as in E1 to E8, before any speed change; quic is the build under test.
- croc v11 already packs files of up to 1 MiB into bundles; between bundles and large files the two step-by-step systems wait a few round trips.
- 6 measured runs per cell after 1 warm-up, as in the mixed set of E8.

## Từng ô (điểm × hệ thống)

| Điểm | Hệ thống | thành công/đo | Tổng (ms) | CI95 | CV | Setup T0→T3 (ms) | CI95 | Goodput dữ liệu (Mbit/s) | CI95 | CPU tổng (CPU-s/GiB) | RSS nhận (MiB) | chờ chunk P95 (ms) |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 200x4KiB-rtt20 | baseline | 6/6 | 415.2 | [408.4; 417.9] | 1.4% | 133.6 | [132.3; 135.6] | 39.0 | [38.2; 40.9] | 217.32 | 34.1 | — |
| 200x4KiB-rtt20 | quic | 6/6 | 152.0 | [151.4; 153.7] | 0.7% | 57.1 | [56.5; 57.6] | 84.0 | [82.6; 85.1] | 185.20 | 34.1 | 7.62 |
| 200x4KiB-rtt20 | quic-first | 6/6 | 365.4 | [358.8; 367.5] | 1.5% | 95.2 | [94.3; 96.5] | 37.9 | [37.5; 39.1] | 272.63 | 34.1 | — |
| 100x100KiB-rtt100 | baseline | 6/6 | 2 445 | [2 402; 2 500] | 1.8% | 575.3 | [574.0; 575.7] | 60.6 | [58.1; 62.5] | 32.93 | 34.1 | — |
| 100x100KiB-rtt100 | quic | 6/6 | 1 263 | [1 261; 1 264] | 0.1% | 218.3 | [217.1; 220.8] | 82.9 | [82.7; 82.9] | 82.82 | 34.1 | 7.88 |
| 100x100KiB-rtt100 | quic-first | 6/6 | 1 959 | [1 957; 1 963] | 0.2% | 375.7 | [374.0; 376.5] | 70.3 | [70.0; 70.4] | 85.56 | 34.1 | — |

**CPU của cả máy trong lượt đo** (`host_cpu`: phần trăm thời gian CPU của mọi CPU cộng lại; iowait là lúc CPU rảnh mà còn I/O đĩa đang chờ; steal là lúc hypervisor giữ vCPU lại). Cột cuối chỉ kết luận khi mọi batch chạy với các nút dùng chung mọi CPU; khi mỗi nút có CPU riêng thì ghi —.

| Điểm | Hệ thống | bận, trung vị (%) | bận, lớn nhất (%) | iowait, trung vị (%) | steal, lớn nhất (%) | CPU là giới hạn (bận, trung vị ≥ 90%) |
|---|---|---|---|---|---|---|
| 200x4KiB-rtt20 | baseline | 15.7 | 16.9 | 6.4 | 0.00 | không |
| 200x4KiB-rtt20 | quic | 32.6 | 35.6 | 0.0 | 0.00 | không |
| 200x4KiB-rtt20 | quic-first | 23.9 | 25.3 | 8.5 | 0.00 | không |
| 100x100KiB-rtt100 | baseline | 7.3 | 8.8 | 0.9 | 0.00 | không |
| 100x100KiB-rtt100 | quic | 28.9 | 30.5 | 0.0 | 0.36 | không |
| 100x100KiB-rtt100 | quic-first | 19.2 | 22.8 | 1.1 | 0.23 | không |

## So sánh A → B

Δ = trung vị B − trung vị A; "lợi ích của B" theo quy ước của đặc tả (dương là B tốt hơn: Δt = (tA − tB)/tA với thời gian, Δg = (gB − gA)/gA với goodput). CI95 của Δ bằng bootstrap độc lập từng nhóm. "Khác biệt" khi CI loại trừ 0 và |Δ| ≥ 5% trung vị A. p Mann–Whitney chỉ để tham khảo.

| So sánh | Chỉ số | A | B | Δ = B − A | Δ% | lợi ích của B | CI95 của Δ | Kết luận | p (MW) |
|---|---|---|---|---|---|---|---|---|---|
| 200x4KiB-rtt20: quic-first → quic | t_total_ms | 365.4 | 152.0 | -213.4 | -58.4% | 58.4% | [-215.4; -206.8] | khác biệt: B tốt hơn | 0.00507 |
| 200x4KiB-rtt20: quic-first → quic | t_setup_ms | 95.2 | 57.1 | -38.1 | -40.0% | 40.0% | [-39.4; -37.0] | khác biệt: B tốt hơn | 0.00507 |
| 200x4KiB-rtt20: quic-first → quic | goodput_data_mbit | 37.9 | 84.0 | 46.2 | 121.9% | 121.9% | [44.5; 47.3] | khác biệt: B tốt hơn | 0.00507 |
| 200x4KiB-rtt20: quic-first → quic | cpu_s_per_gib_total | 272.63 | 185.20 | -87.43 | -32.1% | 32.1% | [-99.61; -73.92] | khác biệt: B tốt hơn | 0.00507 |
| 100x100KiB-rtt100: quic-first → quic | t_total_ms | 1 959 | 1 263 | -696.8 | -35.6% | 35.6% | [-700.6; -694.6] | khác biệt: B tốt hơn | 0.00507 |
| 100x100KiB-rtt100: quic-first → quic | t_setup_ms | 375.7 | 218.3 | -157.4 | -41.9% | 41.9% | [-158.7; -154.5] | khác biệt: B tốt hơn | 0.00507 |
| 100x100KiB-rtt100: quic-first → quic | goodput_data_mbit | 70.3 | 82.9 | 12.5 | 17.8% | 17.8% | [12.4; 12.9] | khác biệt: B tốt hơn | 0.00507 |
| 100x100KiB-rtt100: quic-first → quic | cpu_s_per_gib_total | 85.56 | 82.82 | -2.75 | -3.2% | 3.2% | [-4.87; -0.15] | không phân biệt được | 0.0306 |
| 200x4KiB-rtt20: baseline → quic | t_total_ms | 415.2 | 152.0 | -263.2 | -63.4% | 63.4% | [-266.0; -256.3] | khác biệt: B tốt hơn | 0.00507 |
| 200x4KiB-rtt20: baseline → quic | t_setup_ms | 133.6 | 57.1 | -76.5 | -57.3% | 57.3% | [-78.5; -75.2] | khác biệt: B tốt hơn | 0.00507 |
| 200x4KiB-rtt20: baseline → quic | goodput_data_mbit | 39.0 | 84.0 | 45.0 | 115.5% | 115.5% | [42.7; 46.5] | khác biệt: B tốt hơn | 0.00507 |
| 200x4KiB-rtt20: baseline → quic | cpu_s_per_gib_total | 217.32 | 185.20 | -32.11 | -14.8% | 14.8% | [-43.91; -20.97] | khác biệt: B tốt hơn | 0.00507 |
| 100x100KiB-rtt100: baseline → quic | t_total_ms | 2 445 | 1 263 | -1 182 | -48.4% | 48.4% | [-1 237; -1 139] | khác biệt: B tốt hơn | 0.00507 |
| 100x100KiB-rtt100: baseline → quic | t_setup_ms | 575.3 | 218.3 | -356.9 | -62.0% | 62.0% | [-358.1; -354.2] | khác biệt: B tốt hơn | 0.00507 |
| 100x100KiB-rtt100: baseline → quic | goodput_data_mbit | 60.6 | 82.9 | 22.3 | 36.8% | 36.8% | [20.4; 24.7] | khác biệt: B tốt hơn | 0.00507 |
| 100x100KiB-rtt100: baseline → quic | cpu_s_per_gib_total | 32.93 | 82.82 | 49.89 | 151.5% | -151.5% | [48.75; 51.51] | khác biệt: B kém hơn | 0.00507 |
| 200x4KiB-rtt20: baseline → quic-first | t_total_ms | 415.2 | 365.4 | -49.8 | -12.0% | 12.0% | [-57.1; -43.0] | khác biệt: B tốt hơn | 0.00507 |
| 200x4KiB-rtt20: baseline → quic-first | t_setup_ms | 133.6 | 95.2 | -38.4 | -28.8% | 28.8% | [-40.5; -36.8] | khác biệt: B tốt hơn | 0.00507 |
| 200x4KiB-rtt20: baseline → quic-first | goodput_data_mbit | 39.0 | 37.9 | -1.1 | -2.9% | -2.9% | [-3.1; 0.4] | không phân biệt được | 0.0453 |
| 200x4KiB-rtt20: baseline → quic-first | cpu_s_per_gib_total | 217.32 | 272.63 | 55.31 | 25.5% | -25.5% | [40.04; 69.47] | khác biệt: B kém hơn | 0.00507 |
| 100x100KiB-rtt100: baseline → quic-first | t_total_ms | 2 445 | 1 959 | -485.7 | -19.9% | 19.9% | [-540.2; -442.6] | khác biệt: B tốt hơn | 0.00507 |
| 100x100KiB-rtt100: baseline → quic-first | t_setup_ms | 575.3 | 375.7 | -199.6 | -34.7% | 34.7% | [-201.2; -198.0] | khác biệt: B tốt hơn | 0.00507 |
| 100x100KiB-rtt100: baseline → quic-first | goodput_data_mbit | 60.6 | 70.3 | 9.8 | 16.2% | 16.2% | [7.9; 12.2] | khác biệt: B tốt hơn | 0.00507 |
| 100x100KiB-rtt100: baseline → quic-first | cpu_s_per_gib_total | 32.93 | 85.56 | 52.63 | 159.8% | -159.8% | [49.73; 54.90] | khác biệt: B kém hơn | 0.00507 |

## Kiểm tra mô phỏng mạng trước khi đo

| Batch / điểm | RTT danh định | RTT đo (min ping) | sai số | delay/chặng | iperf3 TCP (Mbit/s) | UDP mất (iperf3) | netem rơi |
|---|---|---|---|---|---|---|---|
| 20261217-153747 / 100x100KiB-rtt100 | 100.0 | 100.144 | 0.14% | 25.0000 | 88.4 | 0.00% | 0.00% |
| 20261217-153747 / 200x4KiB-rtt20 | 20.0 | 20.106 | 0.53% | 5.0000 | 94.7 | 0.00% | 0.00% |

