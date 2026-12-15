# E7 — Fast network: CPU cost with and without segmentation offload

*Sinh tự động bởi `benchmark/analysis/analyze.py` lúc 2026-12-15T03:10:28+00:00 từ batch 20261214-171000. Không sửa tay: chạy lại `make analyze`.*

Trung vị kèm khoảng tin cậy 95% bootstrap của trung vị (10 000 lần lấy mẫu lại). Lượt khởi động và lượt đo CPU profile không tính. Lượt lỗi được đếm nhưng không vào thống kê. Lượt bị máy chủ làm xáo trộn (đồng hồ, cấu hình ghi đĩa, nguồn điện) không tính vào cột thành công/đo và được liệt kê dưới bảng.

**Ghi chú cấu hình**

- veth pairs inside one Linux VM, not a physical NIC: offload results describe the kernel software path only.
- gso-on: TSO/GSO/GRO on the veths and quic-go UDP GSO enabled; gso-off: all off and QUIC_GO_DISABLE_GSO=true.
- profile_runs: after all timed runs, one extra run per cell with CROC_CPUPROFILE set on sender and receiver (pprof files in the batch's profiles/); these runs are excluded from every statistic.
- On a host where the three nodes share the CPUs (the AWS lab: 2 vCPUs, one core), 1 Gbit/s is beyond what the CPU sustains; runs record host_cpu, and goodput there measures CPU cost, not the link.

## Từng ô (điểm × hệ thống)

| Điểm | Hệ thống | thành công/đo | Tổng (ms) | CI95 | CV | Setup T0→T3 (ms) | CI95 | Goodput dữ liệu (Mbit/s) | CI95 | CPU tổng (CPU-s/GiB) | RSS nhận (MiB) | chờ chunk P95 (ms) |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| gso-on | baseline | 10/10 | 11 303 | [10 372; 11 330] | 7.1% | 39.1 | [38.0; 41.4] | 793.1 | [790.9; 874.9] | 2.67 | 36.4 | 0.56 |
| gso-on | quic | 10/10 | 9 970 | [9 485; 11 497] | 12.7% | 36.8 | [36.0; 38.2] | 906.5 | [778.8; 952.5] | 17.52 | 36.4 | 0.87 |
| gso-off | baseline | 10/10 | 10 865 | [9 473; 11 448] | 11.6% | 41.4 | [39.2; 42.5] | 827.0 | [782.3; 954.4] | 3.64 | 36.4 | 0.64 |
| gso-off | quic | 10/10 | 12 496 | [11 379; 15 449] | 15.3% | 35.6 | [34.7; 37.0] | 718.1 | [573.4; 786.9] | 22.01 | 36.4 | 1.25 |

**CPU của cả máy trong lượt đo** (`host_cpu`: phần trăm thời gian CPU của mọi CPU cộng lại; iowait là lúc CPU rảnh mà còn I/O đĩa đang chờ; steal là lúc hypervisor giữ vCPU lại). Cột cuối chỉ kết luận khi mọi batch chạy với các nút dùng chung mọi CPU; khi mỗi nút có CPU riêng thì ghi —.

| Điểm | Hệ thống | bận, trung vị (%) | bận, lớn nhất (%) | iowait, trung vị (%) | steal, lớn nhất (%) | CPU là giới hạn (bận, trung vị ≥ 90%) |
|---|---|---|---|---|---|---|
| gso-on | baseline | 12.7 | 15.1 | 21.4 | 0.05 | không |
| gso-on | quic | 89.7 | 94.2 | 5.0 | 0.05 | không |
| gso-off | baseline | 23.5 | 28.5 | 19.9 | 0.05 | không |
| gso-off | quic | 89.6 | 97.4 | 7.8 | 0.00 | không |

## So sánh A → B

Δ = trung vị B − trung vị A; "lợi ích của B" theo quy ước của đặc tả (dương là B tốt hơn: Δt = (tA − tB)/tA với thời gian, Δg = (gB − gA)/gA với goodput). CI95 của Δ bằng bootstrap độc lập từng nhóm. "Khác biệt" khi CI loại trừ 0 và |Δ| ≥ 5% trung vị A. p Mann–Whitney chỉ để tham khảo.

| So sánh | Chỉ số | A | B | Δ = B − A | Δ% | lợi ích của B | CI95 của Δ | Kết luận | p (MW) |
|---|---|---|---|---|---|---|---|---|---|
| gso-on: baseline → quic | t_total_ms | 11 303 | 9 970 | -1 333 | -11.8% | 11.8% | [-1 836; 208.4] | không phân biệt được | 0.678 |
| gso-on: baseline → quic | t_setup_ms | 39.1 | 36.8 | -2.4 | -6.1% | 6.1% | [-4.7; -0.3] | khác biệt: B tốt hơn | 0.0211 |
| gso-on: baseline → quic | goodput_data_mbit | 793.1 | 906.5 | 113.4 | 14.3% | 14.3% | [-15.3; 161.0] | không phân biệt được | 0.678 |
| gso-on: baseline → quic | cpu_s_per_gib_total | 2.67 | 17.52 | 14.86 | 557.2% | -557.2% | [14.79; 14.91] | khác biệt: B kém hơn | 0.000183 |
| gso-on: baseline → quic | chunk_wait_p95_ms | 0.6 | 0.9 | 0.3 | 55.1% | -55.1% | [0.3; 0.3] | khác biệt: B kém hơn | 0.000182 |
| gso-off: baseline → quic | t_total_ms | 10 865 | 12 496 | 1 631 | 15.0% | -15.0% | [36.1; 5 905] | khác biệt: B kém hơn | 0.0113 |
| gso-off: baseline → quic | t_setup_ms | 41.4 | 35.6 | -5.8 | -14.0% | 14.0% | [-6.9; -3.6] | khác biệt: B tốt hơn | 0.000583 |
| gso-off: baseline → quic | goodput_data_mbit | 827.0 | 718.1 | -108.9 | -13.2% | -13.2% | [-378.3; -2.8] | khác biệt: B kém hơn | 0.0113 |
| gso-off: baseline → quic | cpu_s_per_gib_total | 3.64 | 22.01 | 18.37 | 505.4% | -505.4% | [18.23; 18.57] | khác biệt: B kém hơn | 0.000183 |
| gso-off: baseline → quic | chunk_wait_p95_ms | 0.6 | 1.2 | 0.6 | 94.8% | -94.8% | [0.6; 0.6] | khác biệt: B kém hơn | 0.000183 |
| baseline: gso-off → gso-on | t_total_ms | 10 865 | 11 303 | 438.4 | 4.0% | -4.0% | [-179.8; 1 843] | không phân biệt được | 1 |
| baseline: gso-off → gso-on | t_setup_ms | 41.4 | 39.1 | -2.3 | -5.5% | 5.5% | [-3.7; 0.2] | không phân biệt được | 0.212 |
| baseline: gso-off → gso-on | goodput_data_mbit | 827.0 | 793.1 | -33.9 | -4.1% | -4.1% | [-162.4; 25.8] | không phân biệt được | 0.91 |
| baseline: gso-off → gso-on | cpu_s_per_gib_total | 3.64 | 2.67 | -0.97 | -26.7% | 26.7% | [-1.10; -0.89] | khác biệt: B tốt hơn | 0.000183 |
| baseline: gso-off → gso-on | chunk_wait_p95_ms | 0.6 | 0.6 | -0.1 | -12.7% | 12.7% | [-0.1; -0.1] | khác biệt: B tốt hơn | 0.000182 |
| quic: gso-off → gso-on | t_total_ms | 12 496 | 9 970 | -2 526 | -20.2% | 20.2% | [-5 926; -184.0] | khác biệt: B tốt hơn | 0.00728 |
| quic: gso-off → gso-on | t_setup_ms | 35.6 | 36.8 | 1.2 | 3.3% | -3.3% | [-0.2; 3.2] | không phân biệt được | 0.0757 |
| quic: gso-off → gso-on | goodput_data_mbit | 718.1 | 906.5 | 188.4 | 26.2% | 26.2% | [13.3; 377.7] | khác biệt: B tốt hơn | 0.00728 |
| quic: gso-off → gso-on | cpu_s_per_gib_total | 22.01 | 17.52 | -4.49 | -20.4% | 20.4% | [-4.69; -4.40] | khác biệt: B tốt hơn | 0.000183 |
| quic: gso-off → gso-on | chunk_wait_p95_ms | 1.2 | 0.9 | -0.4 | -30.5% | 30.5% | [-0.4; -0.4] | khác biệt: B tốt hơn | 0.000183 |

## Kiểm tra mô phỏng mạng trước khi đo

| Batch / điểm | RTT danh định | RTT đo (min ping) | sai số | delay/chặng | iperf3 TCP (Mbit/s) | UDP mất (iperf3) | netem rơi |
|---|---|---|---|---|---|---|---|
| 20261214-171000 / gso-on | 1.0 | 1.014 | 1.40% | 0.2328 | 955.5 | 0.06% | 0.00% |
| 20261214-171000 / gso-off | 1.0 | 1.040 | 4.00% | 0.2370 | 955.8 | 0.03% | 0.00% |

