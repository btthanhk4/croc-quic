# PILOT — Harness smoke test: 10 MiB at the default operating point

*Sinh tự động bởi `benchmark/analysis/analyze.py` lúc 2026-12-14T07:32:42+00:00 từ batch 20261214-070633. Không sửa tay: chạy lại `make analyze`.*

Trung vị kèm khoảng tin cậy 95% bootstrap của trung vị (10 000 lần lấy mẫu lại). Lượt khởi động và lượt đo CPU profile không tính. Lượt lỗi được đếm nhưng không vào thống kê.

## Từng ô (điểm × hệ thống)

| Điểm | Hệ thống | thành công/đo | Tổng (ms) | CI95 | Setup T0→T3 (ms) | CI95 | Goodput dữ liệu (Mbit/s) | CI95 | CPU tổng (CPU-s/GiB) | RSS nhận (MiB) |
|---|---|---|---|---|---|---|---|---|---|---|
| 10MiB | baseline | 2/2 | 1 148 | [1 140; 1 156] | 147.1 | [138.4; 155.8] | 95.3 | [95.3; 95.3] | 27.09 | 26.8 |
| 10MiB | quic | 2/2 | 1 105 | [1 096; 1 114] | 104.8 | [99.0; 110.6] | 95.5 | [95.3; 95.6] | 62.43 | 26.8 |
| 10x1MiB | baseline | 2/2 | 1 233 | [1 220; 1 246] | 138.2 | [136.7; 139.8] | — | — | 24.72 | 26.8 |
| 10x1MiB | quic | 2/2 | 1 175 | [1 168; 1 182] | 94.7 | [93.6; 95.9] | — | — | 61.46 | 26.8 |

## So sánh A → B

Δ = trung vị B − trung vị A; CI95 của Δ bằng bootstrap độc lập từng nhóm. "Khác biệt" khi CI loại trừ 0 và |Δ| ≥ 5% trung vị A. p Mann–Whitney chỉ để tham khảo.

| So sánh | Chỉ số | A | B | Δ | Δ% | CI95 của Δ | Kết luận | p (MW) |
|---|---|---|---|---|---|---|---|---|
| 10MiB: baseline → quic | t_total_ms | 1 148 | 1 105 | -42.6 | -3.7 | [-59.8; -25.4] | không phân biệt được | 0.245 |
| 10MiB: baseline → quic | t_setup_ms | 147.1 | 104.8 | -42.3 | -28.8 | [-56.8; -27.8] | khác biệt: B tốt hơn | 0.245 |
| 10MiB: baseline → quic | goodput_data_mbit | 95.3 | 95.5 | 0.1 | 0.2 | [-0.0; 0.3] | không phân biệt được | 1 |
| 10MiB: baseline → quic | cpu_s_per_gib_total | 27.09 | 62.43 | 35.34 | 130.4 | [32.72; 37.96] | khác biệt: B kém hơn | 0.245 |
| 10x1MiB: baseline → quic | t_total_ms | 1 233 | 1 175 | -58.0 | -4.7 | [-77.7; -38.4] | không phân biệt được | 0.245 |
| 10x1MiB: baseline → quic | t_setup_ms | 138.2 | 94.7 | -43.5 | -31.5 | [-46.3; -40.8] | khác biệt: B tốt hơn | 0.245 |
| 10x1MiB: baseline → quic | cpu_s_per_gib_total | 24.72 | 61.46 | 36.73 | 148.6 | [33.89; 39.57] | khác biệt: B kém hơn | 0.245 |

## Kiểm tra mô phỏng mạng trước khi đo

| Batch / điểm | RTT danh định | RTT đo (min ping) | sai số | delay/chặng | iperf3 TCP (Mbit/s) | UDP mất (iperf3) | netem rơi |
|---|---|---|---|---|---|---|---|
| 20261214-070633 / workload=10x1MiB, rtt_ms=20, loss_pct=0, rate_mbit=100 | 20.0 | 20.405 | 2.03% | — | 94.7 | 0.09% | —% |
| 20261214-070633 / workload=10MiB, rtt_ms=20, loss_pct=0, rate_mbit=100 | 20.0 | 20.165 | 0.82% | — | 94.7 | 0% | —% |

