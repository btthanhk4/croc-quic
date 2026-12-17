# OPT7 — Third round: fast network

*Sinh tự động bởi `benchmark/analysis/analyze.py` lúc 2026-12-17T15:28:17+00:00 từ batch 20261217-152211. Không sửa tay: chạy lại `make analyze`.*

Trung vị kèm khoảng tin cậy 95% bootstrap của trung vị (10 000 lần lấy mẫu lại). Lượt khởi động và lượt đo CPU profile không tính. Lượt lỗi được đếm nhưng không vào thống kê. Lượt bị máy chủ làm xáo trộn (đồng hồ, cấu hình ghi đĩa, nguồn điện) không tính vào cột thành công/đo và được liệt kê dưới bảng.

**Ghi chú cấu hình**

- The operating point gso-on of E7 with a smaller file.
- quic-first is croc-quic as in E1 to E8, before any speed change; quic is the build under test.
- The three nodes share 2 vCPUs, so goodput measures the CPU cost and not the link (see E7).

## Từng ô (điểm × hệ thống)

| Điểm | Hệ thống | thành công/đo | Tổng (ms) | CI95 | CV | Setup T0→T3 (ms) | CI95 | Goodput dữ liệu (Mbit/s) | CI95 | CPU tổng (CPU-s/GiB) | RSS nhận (MiB) | chờ chunk P95 (ms) |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| gso-on | baseline | 10/10 | 4 742 | [4 741; 4 743] | 0.0% | 43.7 | [42.0; 44.5] | 955.1 | [955.1; 955.1] | 2.90 | 35.6 | 0.56 |
| gso-on | quic | 10/10 | 4 555 | [4 547; 4 568] | 0.3% | 23.3 | [22.2; 24.8] | 949.0 | [945.0; 950.5] | 13.88 | 35.7 | 0.84 |
| gso-on | quic-first | 10/10 | 4 761 | [4 759; 4 793] | 0.6% | 38.2 | [36.7; 39.1] | 951.5 | [945.1; 951.9] | 17.79 | 35.6 | 0.90 |

**CPU của cả máy trong lượt đo** (`host_cpu`: phần trăm thời gian CPU của mọi CPU cộng lại; iowait là lúc CPU rảnh mà còn I/O đĩa đang chờ; steal là lúc hypervisor giữ vCPU lại). Cột cuối chỉ kết luận khi mọi batch chạy với các nút dùng chung mọi CPU; khi mỗi nút có CPU riêng thì ghi —.

| Điểm | Hệ thống | bận, trung vị (%) | bận, lớn nhất (%) | iowait, trung vị (%) | steal, lớn nhất (%) | CPU là giới hạn (bận, trung vị ≥ 90%) |
|---|---|---|---|---|---|---|
| gso-on | baseline | 15.8 | 17.7 | 16.1 | 0.11 | không |
| gso-on | quic | 77.6 | 81.3 | 3.9 | 0.11 | không |
| gso-on | quic-first | 94.5 | 95.3 | 1.6 | 0.10 | có |

## So sánh A → B

Δ = trung vị B − trung vị A; "lợi ích của B" theo quy ước của đặc tả (dương là B tốt hơn: Δt = (tA − tB)/tA với thời gian, Δg = (gB − gA)/gA với goodput). CI95 của Δ bằng bootstrap độc lập từng nhóm. "Khác biệt" khi CI loại trừ 0 và |Δ| ≥ 5% trung vị A. p Mann–Whitney chỉ để tham khảo.

| So sánh | Chỉ số | A | B | Δ = B − A | Δ% | lợi ích của B | CI95 của Δ | Kết luận | p (MW) |
|---|---|---|---|---|---|---|---|---|---|
| gso-on: quic-first → quic | t_total_ms | 4 761 | 4 555 | -206.3 | -4.3% | 4.3% | [-242.2; -194.6] | không phân biệt được | 0.000183 |
| gso-on: quic-first → quic | t_setup_ms | 38.2 | 23.3 | -14.9 | -39.1% | 39.1% | [-16.4; -13.1] | khác biệt: B tốt hơn | 0.000183 |
| gso-on: quic-first → quic | goodput_data_mbit | 951.5 | 949.0 | -2.5 | -0.3% | -0.3% | [-5.7; 2.6] | không phân biệt được | 0.186 |
| gso-on: quic-first → quic | cpu_s_per_gib_total | 17.79 | 13.88 | -3.91 | -22.0% | 22.0% | [-4.25; -3.64] | khác biệt: B tốt hơn | 0.000183 |
| gso-on: quic-first → quic | chunk_wait_p95_ms | 0.9 | 0.8 | -0.1 | -7.2% | 7.2% | [-0.1; -0.0] | khác biệt: B tốt hơn | 0.0211 |
| gso-on: baseline → quic | t_total_ms | 4 742 | 4 555 | -187.0 | -3.9% | 3.9% | [-195.7; -171.5] | không phân biệt được | 0.000183 |
| gso-on: baseline → quic | t_setup_ms | 43.7 | 23.3 | -20.4 | -46.7% | 46.7% | [-22.0; -18.4] | khác biệt: B tốt hơn | 0.000183 |
| gso-on: baseline → quic | goodput_data_mbit | 955.1 | 949.0 | -6.1 | -0.6% | -0.6% | [-8.9; -4.6] | không phân biệt được | 0.000183 |
| gso-on: baseline → quic | cpu_s_per_gib_total | 2.90 | 13.88 | 10.98 | 379.3% | -379.3% | [10.71; 11.26] | khác biệt: B kém hơn | 0.000183 |
| gso-on: baseline → quic | chunk_wait_p95_ms | 0.6 | 0.8 | 0.3 | 48.4% | -48.4% | [0.3; 0.3] | khác biệt: B kém hơn | 0.000183 |
| gso-on: baseline → quic-first | t_total_ms | 4 742 | 4 761 | 19.3 | 0.4% | -0.4% | [16.9; 51.7] | không phân biệt được | 0.000183 |
| gso-on: baseline → quic-first | t_setup_ms | 43.7 | 38.2 | -5.5 | -12.5% | 12.5% | [-7.0; -3.8] | khác biệt: B tốt hơn | 0.00283 |
| gso-on: baseline → quic-first | goodput_data_mbit | 955.1 | 951.5 | -3.6 | -0.4% | -0.4% | [-10.0; -3.2] | không phân biệt được | 0.000183 |
| gso-on: baseline → quic-first | cpu_s_per_gib_total | 2.90 | 17.79 | 14.89 | 514.3% | -514.3% | [14.78; 15.05] | khác biệt: B kém hơn | 0.000183 |
| gso-on: baseline → quic-first | chunk_wait_p95_ms | 0.6 | 0.9 | 0.3 | 59.9% | -59.9% | [0.3; 0.4] | khác biệt: B kém hơn | 0.000183 |

## Kiểm tra mô phỏng mạng trước khi đo

| Batch / điểm | RTT danh định | RTT đo (min ping) | sai số | delay/chặng | iperf3 TCP (Mbit/s) | UDP mất (iperf3) | netem rơi |
|---|---|---|---|---|---|---|---|
| 20261217-152211 / gso-on | 1.0 | 1.013 | 1.30% | 0.2300 | 955.9 | 0.06% | 0.00% |

