# OPT10 — Third round: the delivered build against the measured one

*Sinh tự động bởi `benchmark/analysis/analyze.py` lúc 2026-12-17T15:31:04+00:00 từ batch 20261217-152817. Không sửa tay: chạy lại `make analyze`.*

Trung vị kèm khoảng tin cậy 95% bootstrap của trung vị (10 000 lần lấy mẫu lại). Lượt khởi động và lượt đo CPU profile không tính. Lượt lỗi được đếm nhưng không vào thống kê. Lượt bị máy chủ làm xáo trộn (đồng hồ, cấu hình ghi đĩa, nguồn điện) không tính vào cột thành công/đo và được liệt kê dưới bảng.

**Ghi chú cấu hình**

- OPT3 to OPT8 ran on the build of commit d759773e (quic-prev here). The delivered build (quic here) adds the two-round-trip join of the livestream, which touches the relay client in src/tcp but not the file transfer. This experiment checks that file transfers are the same.
- Expected: no difference in any cell.

## Từng ô (điểm × hệ thống)

| Điểm | Hệ thống | thành công/đo | Tổng (ms) | CI95 | CV | Setup T0→T3 (ms) | CI95 | Goodput dữ liệu (Mbit/s) | CI95 | CPU tổng (CPU-s/GiB) | RSS nhận (MiB) | chờ chunk P95 (ms) |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 64KiB-rtt100 | quic | 10/10 | 315.9 | [315.6; 316.3] | 0.1% | 214.5 | [214.2; 214.8] | 10.5 | [10.4; 10.5] | 1 254 | 34.7 | 14.95 |
| 64KiB-rtt100 | quic-prev | 10/10 | 316.2 | [315.6; 316.6] | 0.2% | 214.7 | [214.3; 215.0] | 10.5 | [10.4; 10.5] | 1 241 | 34.7 | 0.09 |
| 20MiB-rtt100-loss1 | quic | 10/10 | 2 201 | [2 194; 2 205] | 0.6% | 216.9 | [216.2; 217.6] | 86.8 | [86.7; 87.1] | 75.54 | 34.7 | 15.31 |
| 20MiB-rtt100-loss1 | quic-prev | 10/10 | 2 203 | [2 195; 2 208] | 0.8% | 217.2 | [216.6; 217.9] | 86.7 | [86.5; 87.1] | 74.57 | 34.7 | 15.98 |

**CPU của cả máy trong lượt đo** (`host_cpu`: phần trăm thời gian CPU của mọi CPU cộng lại; iowait là lúc CPU rảnh mà còn I/O đĩa đang chờ; steal là lúc hypervisor giữ vCPU lại). Cột cuối chỉ kết luận khi mọi batch chạy với các nút dùng chung mọi CPU; khi mỗi nút có CPU riêng thì ghi —.

| Điểm | Hệ thống | bận, trung vị (%) | bận, lớn nhất (%) | iowait, trung vị (%) | steal, lớn nhất (%) | CPU là giới hạn (bận, trung vị ≥ 90%) |
|---|---|---|---|---|---|---|
| 64KiB-rtt100 | quic | 8.7 | 9.0 | 0.0 | 0.00 | không |
| 64KiB-rtt100 | quic-prev | 8.9 | 9.7 | 0.0 | 1.00 | không |
| 20MiB-rtt100-loss1 | quic | 32.9 | 35.5 | 0.0 | 0.22 | không |
| 20MiB-rtt100-loss1 | quic-prev | 32.6 | 42.5 | 0.0 | 0.22 | không |

**Mất gói thật sự trong lượt đo** (bộ đếm của netem trên relay → receiver: số lần rơi trên số gói). So sánh hai hệ thống chỉ công bằng khi tỉ lệ này bằng tỉ lệ cấu hình ở cả hai; tỉ lệ thấp hơn hẳn nghĩa là netem làm rơi cả lô gói như một gói (`benchmark/harness/lab.py`, `set_offload`).

| Điểm | Hệ thống | cấu hình (%) | đo được, trung vị (%) | nhỏ nhất–lớn nhất (%) | đạt (lệch ≤ 25%) |
|---|---|---|---|---|---|
| 20MiB-rtt100-loss1 | quic | 1 | 1.025 | 0.919–1.132 | có |
| 20MiB-rtt100-loss1 | quic-prev | 1 | 1.005 | 0.953–1.139 | có |

## So sánh A → B

Δ = trung vị B − trung vị A; "lợi ích của B" theo quy ước của đặc tả (dương là B tốt hơn: Δt = (tA − tB)/tA với thời gian, Δg = (gB − gA)/gA với goodput). CI95 của Δ bằng bootstrap độc lập từng nhóm. "Khác biệt" khi CI loại trừ 0 và |Δ| ≥ 5% trung vị A. p Mann–Whitney chỉ để tham khảo.

| So sánh | Chỉ số | A | B | Δ = B − A | Δ% | lợi ích của B | CI95 của Δ | Kết luận | p (MW) |
|---|---|---|---|---|---|---|---|---|---|
| 64KiB-rtt100: quic-prev → quic | t_total_ms | 316.2 | 315.9 | -0.3 | -0.1% | 0.1% | [-0.8; 0.3] | không phân biệt được | 0.307 |
| 64KiB-rtt100: quic-prev → quic | t_setup_ms | 214.7 | 214.5 | -0.1 | -0.1% | 0.1% | [-0.6; 0.3] | không phân biệt được | 0.521 |
| 64KiB-rtt100: quic-prev → quic | goodput_data_mbit | 10.5 | 10.5 | 0.0 | 0.0% | 0.0% | [-0.0; 0.0] | không phân biệt được | 0.762 |
| 64KiB-rtt100: quic-prev → quic | cpu_s_per_gib_total | 1 241 | 1 254 | 13.11 | 1.1% | -1.1% | [-114.69; 122.88] | không phân biệt được | 1 |
| 64KiB-rtt100: quic-prev → quic | chunk_wait_p95_ms | 0.1 | 15.0 | 14.9 | 15 984% | -15 984% | [-0.2; 31.7] | không phân biệt được | 0.064 |
| 20MiB-rtt100-loss1: quic-prev → quic | t_total_ms | 2 203 | 2 201 | -2.0 | -0.1% | 0.1% | [-10.3; 6.9] | không phân biệt được | 0.677 |
| 20MiB-rtt100-loss1: quic-prev → quic | t_setup_ms | 217.2 | 216.9 | -0.3 | -0.1% | 0.1% | [-1.4; 0.7] | không phân biệt được | 0.473 |
| 20MiB-rtt100-loss1: quic-prev → quic | goodput_data_mbit | 86.7 | 86.8 | 0.1 | 0.1% | 0.1% | [-0.4; 0.4] | không phân biệt được | 0.473 |
| 20MiB-rtt100-loss1: quic-prev → quic | cpu_s_per_gib_total | 74.57 | 75.54 | 0.98 | 1.3% | -1.3% | [-0.64; 1.84] | không phân biệt được | 0.29 |
| 20MiB-rtt100-loss1: quic-prev → quic | chunk_wait_p95_ms | 16.0 | 15.3 | -0.7 | -4.2% | 4.2% | [-2.3; 0.2] | không phân biệt được | 0.064 |

## Kiểm tra mô phỏng mạng trước khi đo

| Batch / điểm | RTT danh định | RTT đo (min ping) | sai số | delay/chặng | iperf3 TCP (Mbit/s) | UDP mất (iperf3) | netem rơi |
|---|---|---|---|---|---|---|---|
| 20261217-152817 / 20MiB-rtt100-loss1 | 100.0 | 100.139 | 0.14% | 25.0000 | 7.7 | 0.94% | 0.95% |
| 20261217-152817 / 64KiB-rtt100 | 100.0 | 100.136 | 0.14% | 25.0000 | 88.4 | 0.00% | 0.00% |

