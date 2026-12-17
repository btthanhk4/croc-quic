# OPT4 — Third round: the whole time of a small transfer

*Sinh tự động bởi `benchmark/analysis/analyze.py` lúc 2026-12-17T14:14:05+00:00 từ batch 20261217-134455. Không sửa tay: chạy lại `make analyze`.*

Trung vị kèm khoảng tin cậy 95% bootstrap của trung vị (10 000 lần lấy mẫu lại). Lượt khởi động và lượt đo CPU profile không tính. Lượt lỗi được đếm nhưng không vào thống kê. Lượt bị máy chủ làm xáo trộn (đồng hồ, cấu hình ghi đĩa, nguồn điện) không tính vào cột thành công/đo và được liệt kê dưới bảng.

**Ghi chú cấu hình**

- quic-first is croc-quic as in E1 to E8, before any speed change. quic-prev is croc-quic at 2a783737, the state after the second round (OPT1 to OPT3); quic is the build under test.
- t_total_ms ends when the receiver has verified the file, t_sender_exit_ms and t_receiver_exit_ms when the commands return; T0 is the dial of the party that comes second.
- Points with first = snd: the sender waits in its room and the receiver comes later, as in real use. The others keep the order of E1 to E8.

## Từng ô (điểm × hệ thống)

| Điểm | Hệ thống | thành công/đo | Tổng (ms) | CI95 | CV | Setup T0→T3 (ms) | CI95 | Goodput dữ liệu (Mbit/s) | CI95 | CPU tổng (CPU-s/GiB) | RSS nhận (MiB) | chờ chunk P95 (ms) |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 64KiB-rtt20 | baseline | 10/10 | 241.3 | [240.4; 241.8] | 0.5% | 133.8 | [133.3; 134.6] | 39.8 | [39.7; 39.9] | 1 561 | 35.5 | 1.48 |
| 64KiB-rtt20 | quic | 10/10 | 76.6 | [76.2; 77.1] | 0.7% | 53.4 | [52.9; 53.9] | 43.4 | [42.8; 43.7] | 1 048 | 35.5 | 0.33 |
| 64KiB-rtt20 | quic-first | 10/10 | 190.3 | [189.9; 191.3] | 0.4% | 92.7 | [92.3; 93.9] | 41.8 | [41.5; 42.1] | 1 416 | 35.5 | 0.45 |
| 64KiB-rtt20 | quic-prev | 10/10 | 171.4 | [170.5; 172.3] | 0.6% | 73.4 | [72.9; 73.9] | 42.1 | [41.9; 42.2] | 1 076 | 35.5 | 0.42 |
| 64KiB-rtt100 | baseline | 10/10 | 1 085 | [1 084; 1 132] | 2.1% | 576.1 | [574.9; 576.3] | 9.9 | [5.1; 9.9] | 1 672 | 35.5 | 1.46 |
| 64KiB-rtt100 | quic | 10/10 | 315.6 | [315.1; 316.6] | 0.3% | 214.5 | [213.8; 215.1] | 10.5 | [10.4; 10.5] | 1 199 | 35.5 | 0.13 |
| 64KiB-rtt100 | quic-first | 10/10 | 838.2 | [836.4; 839.0] | 0.2% | 374.1 | [373.3; 374.9] | 9.1 | [9.1; 9.2] | 1 635 | 35.5 | 5.40 |
| 64KiB-rtt100 | quic-prev | 10/10 | 777.8 | [777.3; 778.4] | 0.1% | 314.4 | [314.1; 314.6] | 9.3 | [9.2; 9.3] | 1 356 | 35.5 | 5.02 |
| 64KiB-rtt300 | baseline | 10/10 | 2 883 | [2 883; 3 032] | 2.5% | 1 375 | [1 374; 1 375] | 3.4 | [1.7; 3.4] | 1 774 | 35.5 | 1.48 |
| 64KiB-rtt300 | quic | 10/10 | 788.3 | [788.0; 788.6] | 0.1% | 614.3 | [614.1; 614.7] | 23.1 | [22.7; 23.7] | 1 207 | 35.5 | 0.99 |
| 64KiB-rtt300 | quic-first | 10/10 | 2 451 | [2 450; 2 452] | 0.0% | 1 074 | [1 074; 1 075] | 3.1 | [3.1; 3.1] | 1 805 | 35.5 | 16.01 |
| 64KiB-rtt300 | quic-prev | 10/10 | 2 291 | [2 290; 2 292] | 0.1% | 914.8 | [914.6; 915.7] | 3.1 | [3.1; 3.1] | 1 479 | 35.5 | 16.84 |
| 1MiB-rtt20 | baseline | 10/10 | 321.9 | [321.4; 323.5] | 1.6% | 133.9 | [133.3; 135.4] | 89.7 | [89.4; 89.7] | 113.66 | 35.5 | 3.86 |
| 1MiB-rtt20 | quic | 10/10 | 164.4 | [164.0; 165.2] | 0.4% | 54.0 | [53.6; 54.3] | 85.7 | [85.5; 85.8] | 135.78 | 35.5 | 6.40 |
| 1MiB-rtt20 | quic-first | 10/10 | 276.3 | [275.9; 277.1] | 0.4% | 92.3 | [92.0; 93.2] | 85.0 | [84.9; 85.3] | 161.48 | 35.5 | 6.64 |
| 1MiB-rtt20 | quic-prev | 10/10 | 257.4 | [256.6; 257.8] | 0.3% | 73.1 | [73.0; 73.8] | 85.2 | [85.0; 85.2] | 133.58 | 35.5 | 6.12 |
| 1MiB-rtt100 | baseline | 10/10 | 1 301 | [1 259; 1 311] | 2.0% | 575.5 | [574.9; 576.2] | 31.1 | [30.0; 36.8] | 121.96 | 35.5 | 34.95 |
| 1MiB-rtt100 | quic | 10/10 | 484.4 | [483.6; 484.7] | 0.1% | 214.9 | [214.4; 215.1] | 38.8 | [38.6; 38.8] | 158.00 | 35.5 | 23.08 |
| 1MiB-rtt100 | quic-first | 10/10 | 1 019 | [1 018; 1 019] | 0.1% | 374.3 | [373.9; 374.8] | 35.2 | [35.2; 35.3] | 180.33 | 35.5 | 24.61 |
| 1MiB-rtt100 | quic-prev | 10/10 | 959.1 | [958.7; 960.4] | 0.1% | 314.6 | [314.4; 314.9] | 35.3 | [35.3; 35.3] | 164.66 | 35.5 | 24.43 |
| 1MiB-rtt300 | baseline | 10/10 | 3 358 | [3 354; 3 360] | 0.1% | 1 374 | [1 374; 1 375] | 13.4 | [13.3; 13.4] | 124.06 | 35.5 | 127.40 |
| 1MiB-rtt300 | quic | 10/10 | 1 163 | [1 162; 1 163] | 0.0% | 614.8 | [614.7; 615.5] | 21.2 | [21.2; 21.3] | 175.72 | 35.5 | 53.11 |
| 1MiB-rtt300 | quic-first | 10/10 | 2 971 | [2 970; 2 972] | 0.0% | 1 074 | [1 074; 1 075] | 12.2 | [12.2; 12.2] | 233.47 | 35.5 | 78.96 |
| 1MiB-rtt300 | quic-prev | 10/10 | 2 813 | [2 812; 2 814] | 0.0% | 915.1 | [914.7; 915.8] | 12.2 | [12.1; 12.2] | 214.27 | 35.5 | 76.70 |
| 10MiB-rtt20 | baseline | 10/10 | 1 114 | [1 114; 1 115] | 0.1% | 134.1 | [133.3; 134.6] | 94.9 | [94.9; 94.9] | 25.64 | 35.5 | 3.77 |
| 10MiB-rtt20 | quic | 10/10 | 956.5 | [956.0; 957.2] | 0.1% | 54.9 | [54.4; 55.4] | 94.2 | [94.2; 94.2] | 74.63 | 35.5 | 6.28 |
| 10MiB-rtt20 | quic-first | 10/10 | 1 073 | [1 072; 1 074] | 0.3% | 94.3 | [93.7; 94.7] | 94.2 | [94.1; 94.2] | 78.40 | 35.5 | 6.13 |
| 10MiB-rtt20 | quic-prev | 10/10 | 1 053 | [1 053; 1 054] | 0.1% | 74.5 | [74.3; 74.7] | 94.2 | [94.1; 94.2] | 75.84 | 35.5 | 5.45 |
| 10MiB-rtt100 | baseline | 10/10 | 2 285 | [2 265; 2 311] | 2.1% | 575.3 | [574.9; 576.0] | 67.1 | [65.4; 68.1] | 26.97 | 35.5 | 4.86 |
| 10MiB-rtt100 | quic | 10/10 | 1 279 | [1 278; 1 281] | 0.1% | 216.1 | [215.3; 216.8] | 82.9 | [82.8; 82.9] | 78.93 | 35.5 | 6.76 |
| 10MiB-rtt100 | quic-first | 10/10 | 1 815 | [1 814; 1 816] | 0.0% | 375.7 | [375.4; 376.1] | 81.4 | [81.4; 81.4] | 81.29 | 35.5 | 6.22 |
| 10MiB-rtt100 | quic-prev | 10/10 | 1 756 | [1 755; 1 756] | 0.1% | 315.6 | [315.2; 316.0] | 81.4 | [81.4; 81.4] | 80.23 | 35.5 | 5.86 |
| 10MiB-rtt300 | baseline | 10/10 | 4 874 | [4 749; 4 966] | 2.8% | 1 374 | [1 373; 1 375] | 39.2 | [37.5; 41.6] | 28.92 | 35.5 | 4.38 |
| 10MiB-rtt300 | quic | 10/10 | 2 050 | [2 050; 2 050] | 0.0% | 615.7 | [615.4; 616.3] | 65.4 | [65.4; 65.4] | 82.67 | 35.5 | 8.84 |
| 10MiB-rtt300 | quic-first | 10/10 | 3 871 | [3 870; 3 872] | 0.0% | 1 076 | [1 075; 1 077] | 52.9 | [52.9; 52.9] | 87.98 | 35.5 | 9.30 |
| 10MiB-rtt300 | quic-prev | 10/10 | 3 712 | [3 711; 3 713] | 0.0% | 915.9 | [915.5; 916.3] | 52.9 | [52.9; 52.9] | 85.89 | 35.5 | 9.19 |
| 64KiB-rtt100-sender-waits | baseline | 10/10 | 1 134 | [1 133; 1 134] | 1.4% | 675.2 | [674.8; 675.7] | 9.8 | [9.8; 9.9] | 1 659 | 35.5 | 1.47 |
| 64KiB-rtt100-sender-waits | quic | 10/10 | 316.0 | [315.5; 316.5] | 0.2% | 264.8 | [264.6; 265.4] | 10.4 | [10.4; 10.4] | 1 269 | 35.5 | 32.37 |
| 64KiB-rtt100-sender-waits | quic-first | 10/10 | 885.7 | [885.0; 886.3] | 0.1% | 473.3 | [473.0; 474.2] | 9.3 | [9.3; 9.3] | 1 713 | 35.5 | 1.01 |
| 64KiB-rtt100-sender-waits | quic-prev | 10/10 | 827.1 | [826.4; 828.5] | 0.2% | 414.3 | [414.0; 414.7] | 9.3 | [9.2; 9.3] | 1 399 | 35.5 | 4.66 |
| 64KiB-rtt300-sender-waits | baseline | 10/10 | 3 335 | [3 335; 3 409] | 1.9% | 1 977 | [1 976; 1 978] | 3.4 | [2.6; 3.4] | 1 728 | 35.5 | 1.43 |
| 64KiB-rtt300-sender-waits | quic | 10/10 | 788.7 | [788.1; 789.4] | 0.1% | 765.3 | [764.8; 765.8] | 23.3 | [22.9; 23.6] | 1 233 | 35.5 | 2.69 |
| 64KiB-rtt300-sender-waits | quic-first | 10/10 | 2 598 | [2 598; 2 599] | 0.1% | 1 375 | [1 374; 1 375] | 3.1 | [3.1; 3.2] | 1 983 | 35.5 | 15.12 |
| 64KiB-rtt300-sender-waits | quic-prev | 10/10 | 2 438 | [2 438; 2 439] | 0.0% | 1 215 | [1 214; 1 215] | 3.1 | [3.1; 3.2] | 1 505 | 35.5 | 1.05 |
| 1MiB-rtt100-sender-waits | baseline | 10/10 | 1 351 | [1 311; 1 356] | 1.7% | 675.5 | [674.8; 675.8] | 30.9 | [30.3; 36.5] | 121.86 | 35.5 | 38.04 |
| 1MiB-rtt100-sender-waits | quic | 10/10 | 483.5 | [482.9; 484.6] | 0.5% | 265.0 | [264.6; 265.5] | 38.8 | [38.5; 38.8] | 159.69 | 35.5 | 22.64 |
| 1MiB-rtt100-sender-waits | quic-first | 10/10 | 1 066 | [1 065; 1 067] | 0.1% | 473.9 | [473.5; 474.6] | 35.5 | [35.4; 35.5] | 193.69 | 35.5 | 25.50 |
| 1MiB-rtt100-sender-waits | quic-prev | 10/10 | 1 008 | [1 007; 1 008] | 0.1% | 414.1 | [413.7; 414.6] | 35.4 | [35.3; 35.5] | 162.66 | 35.5 | 25.77 |
| 1MiB-rtt300-sender-waits | baseline | 10/10 | 3 811 | [3 807; 3 816] | 0.1% | 1 977 | [1 976; 1 977] | 13.4 | [13.2; 13.4] | 132.10 | 35.5 | 128.58 |
| 1MiB-rtt300-sender-waits | quic | 10/10 | 1 162 | [1 161; 1 162] | 0.1% | 765.2 | [764.7; 765.5] | 21.3 | [21.3; 21.3] | 195.28 | 35.5 | 50.56 |
| 1MiB-rtt300-sender-waits | quic-first | 10/10 | 3 119 | [3 119; 3 120] | 0.0% | 1 374 | [1 373; 1 374] | 12.2 | [12.2; 12.2] | 250.88 | 35.5 | 76.29 |
| 1MiB-rtt300-sender-waits | quic-prev | 10/10 | 2 960 | [2 960; 2 961] | 0.0% | 1 214 | [1 214; 1 214] | 12.2 | [12.2; 12.2] | 218.88 | 35.5 | 76.46 |

**CPU của cả máy trong lượt đo** (`host_cpu`: phần trăm thời gian CPU của mọi CPU cộng lại; iowait là lúc CPU rảnh mà còn I/O đĩa đang chờ; steal là lúc hypervisor giữ vCPU lại). Cột cuối chỉ kết luận khi mọi batch chạy với các nút dùng chung mọi CPU; khi mỗi nút có CPU riêng thì ghi —.

| Điểm | Hệ thống | bận, trung vị (%) | bận, lớn nhất (%) | iowait, trung vị (%) | steal, lớn nhất (%) | CPU là giới hạn (bận, trung vị ≥ 90%) |
|---|---|---|---|---|---|---|
| 64KiB-rtt20 | baseline | 11.4 | 17.9 | 0.0 | 0.00 | không |
| 64KiB-rtt20 | quic | 23.3 | 27.6 | 0.0 | 0.00 | không |
| 64KiB-rtt20 | quic-first | 16.8 | 20.0 | 0.0 | 0.00 | không |
| 64KiB-rtt20 | quic-prev | 15.1 | 18.9 | 0.0 | 0.00 | không |
| 64KiB-rtt100 | baseline | 3.8 | 4.5 | 0.0 | 0.00 | không |
| 64KiB-rtt100 | quic | 8.4 | 9.9 | 0.0 | 0.00 | không |
| 64KiB-rtt100 | quic-first | 5.3 | 5.7 | 0.0 | 0.00 | không |
| 64KiB-rtt100 | quic-prev | 4.4 | 4.9 | 0.0 | 0.00 | không |
| 64KiB-rtt300 | baseline | 1.7 | 3.2 | 0.0 | 0.13 | không |
| 64KiB-rtt300 | quic | 3.5 | 4.3 | 0.0 | 0.00 | không |
| 64KiB-rtt300 | quic-first | 2.0 | 2.3 | 0.0 | 0.00 | không |
| 64KiB-rtt300 | quic-prev | 1.9 | 2.0 | 0.0 | 0.17 | không |
| 1MiB-rtt20 | baseline | 13.1 | 39.5 | 0.0 | 0.00 | không |
| 1MiB-rtt20 | quic | 29.7 | 31.2 | 0.0 | 0.00 | không |
| 1MiB-rtt20 | quic-first | 22.4 | 23.7 | 0.0 | 0.00 | không |
| 1MiB-rtt20 | quic-prev | 20.7 | 22.1 | 0.0 | 0.00 | không |
| 1MiB-rtt100 | baseline | 4.1 | 14.3 | 0.0 | 0.00 | không |
| 1MiB-rtt100 | quic | 12.4 | 13.3 | 0.0 | 0.74 | không |
| 1MiB-rtt100 | quic-first | 7.2 | 8.1 | 0.0 | 0.38 | không |
| 1MiB-rtt100 | quic-prev | 6.9 | 7.5 | 0.0 | 0.42 | không |
| 1MiB-rtt300 | baseline | 1.8 | 6.1 | 0.0 | 0.00 | không |
| 1MiB-rtt300 | quic | 5.9 | 6.4 | 0.0 | 0.00 | không |
| 1MiB-rtt300 | quic-first | 3.2 | 7.9 | 0.1 | 0.13 | không |
| 1MiB-rtt300 | quic-prev | 3.1 | 3.5 | 0.0 | 0.15 | không |
| 10MiB-rtt20 | baseline | 12.7 | 13.2 | 0.0 | 0.40 | không |
| 10MiB-rtt20 | quic | 39.1 | 40.0 | 0.0 | 0.52 | không |
| 10MiB-rtt20 | quic-first | 35.9 | 54.2 | 0.0 | 0.45 | không |
| 10MiB-rtt20 | quic-prev | 35.4 | 36.3 | 0.0 | 0.46 | không |
| 10MiB-rtt100 | baseline | 6.5 | 12.6 | 0.0 | 0.19 | không |
| 10MiB-rtt100 | quic | 28.1 | 41.8 | 0.0 | 0.36 | không |
| 10MiB-rtt100 | quic-first | 19.7 | 22.7 | 0.0 | 0.25 | không |
| 10MiB-rtt100 | quic-prev | 20.5 | 22.2 | 0.0 | 0.26 | không |
| 10MiB-rtt300 | baseline | 3.0 | 3.5 | 0.0 | 0.09 | không |
| 10MiB-rtt300 | quic | 16.9 | 17.3 | 0.0 | 0.20 | không |
| 10MiB-rtt300 | quic-first | 9.6 | 13.7 | 0.0 | 0.11 | không |
| 10MiB-rtt300 | quic-prev | 9.9 | 13.5 | 0.0 | 0.00 | không |
| 64KiB-rtt100-sender-waits | baseline | 2.4 | 2.8 | 0.0 | 0.00 | không |
| 64KiB-rtt100-sender-waits | quic | 3.1 | 3.7 | 0.0 | 0.00 | không |
| 64KiB-rtt100-sender-waits | quic-first | 2.8 | 3.0 | 0.0 | 0.00 | không |
| 64KiB-rtt100-sender-waits | quic-prev | 2.4 | 5.0 | 0.0 | 0.00 | không |
| 64KiB-rtt300-sender-waits | baseline | 1.2 | 4.1 | 0.0 | 0.00 | không |
| 64KiB-rtt300-sender-waits | quic | 1.8 | 7.8 | 0.0 | 0.00 | không |
| 64KiB-rtt300-sender-waits | quic-first | 1.4 | 5.6 | 0.0 | 0.00 | không |
| 64KiB-rtt300-sender-waits | quic-prev | 1.2 | 2.5 | 0.0 | 0.00 | không |
| 1MiB-rtt100-sender-waits | baseline | 2.7 | 4.9 | 0.0 | 0.00 | không |
| 1MiB-rtt100-sender-waits | quic | 5.8 | 16.7 | 0.0 | 0.00 | không |
| 1MiB-rtt100-sender-waits | quic-first | 4.7 | 7.2 | 0.0 | 0.00 | không |
| 1MiB-rtt100-sender-waits | quic-prev | 4.1 | 4.8 | 0.0 | 0.00 | không |
| 1MiB-rtt300-sender-waits | baseline | 1.2 | 4.0 | 0.0 | 0.08 | không |
| 1MiB-rtt300-sender-waits | quic | 3.3 | 8.6 | 0.0 | 0.00 | không |
| 1MiB-rtt300-sender-waits | quic-first | 2.5 | 5.6 | 0.0 | 0.09 | không |
| 1MiB-rtt300-sender-waits | quic-prev | 2.2 | 2.4 | 0.0 | 0.00 | không |

## So sánh A → B

Δ = trung vị B − trung vị A; "lợi ích của B" theo quy ước của đặc tả (dương là B tốt hơn: Δt = (tA − tB)/tA với thời gian, Δg = (gB − gA)/gA với goodput). CI95 của Δ bằng bootstrap độc lập từng nhóm. "Khác biệt" khi CI loại trừ 0 và |Δ| ≥ 5% trung vị A. p Mann–Whitney chỉ để tham khảo.

| So sánh | Chỉ số | A | B | Δ = B − A | Δ% | lợi ích của B | CI95 của Δ | Kết luận | p (MW) |
|---|---|---|---|---|---|---|---|---|---|
| 64KiB-rtt20: quic-first → quic | t_total_ms | 190.3 | 76.6 | -113.6 | -59.7% | 59.7% | [-114.6; -112.9] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt20: quic-first → quic | t_setup_ms | 92.7 | 53.4 | -39.3 | -42.4% | 42.4% | [-40.6; -38.5] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt20: quic-first → quic | goodput_data_mbit | 41.8 | 43.4 | 1.7 | 4.0% | 4.0% | [0.8; 2.0] | không phân biệt được | 0.00033 |
| 64KiB-rtt20: quic-first → quic | cpu_s_per_gib_total | 1 416 | 1 048 | -367.82 | -26.0% | 26.0% | [-489.06; -285.08] | khác biệt: B tốt hơn | 0.000182 |
| 64KiB-rtt20: quic-first → quic | chunk_wait_p95_ms | 0.4 | 0.3 | -0.1 | -25.5% | 25.5% | [-0.9; 0.7] | không phân biệt được | 0.91 |
| 64KiB-rtt100: quic-first → quic | t_total_ms | 838.2 | 315.6 | -522.6 | -62.3% | 62.3% | [-523.6; -520.7] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt100: quic-first → quic | t_setup_ms | 374.1 | 214.5 | -159.6 | -42.7% | 42.7% | [-160.6; -158.6] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt100: quic-first → quic | goodput_data_mbit | 9.1 | 10.5 | 1.4 | 15.3% | 15.3% | [1.3; 1.4] | khác biệt: B tốt hơn | 0.000182 |
| 64KiB-rtt100: quic-first → quic | cpu_s_per_gib_total | 1 635 | 1 199 | -435.81 | -26.7% | 26.7% | [-554.60; -231.01] | khác biệt: B tốt hơn | 0.000437 |
| 64KiB-rtt100: quic-first → quic | chunk_wait_p95_ms | 5.4 | 0.1 | -5.3 | -97.6% | 97.6% | [-5.9; 26.3] | không phân biệt được | 0.571 |
| 64KiB-rtt300: quic-first → quic | t_total_ms | 2 451 | 788.3 | -1 663 | -67.8% | 67.8% | [-1 664; -1 662] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt300: quic-first → quic | t_setup_ms | 1 074 | 614.3 | -459.7 | -42.8% | 42.8% | [-460.7; -459.2] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt300: quic-first → quic | goodput_data_mbit | 3.1 | 23.1 | 20.1 | 649.5% | 649.5% | [19.6; 20.6] | khác biệt: B tốt hơn | 0.000181 |
| 64KiB-rtt300: quic-first → quic | cpu_s_per_gib_total | 1 805 | 1 207 | -598.02 | -33.1% | 33.1% | [-735.64; -529.20] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt300: quic-first → quic | chunk_wait_p95_ms | 16.0 | 1.0 | -15.0 | -93.8% | 93.8% | [-16.1; 0.0] | không phân biệt được | 0.0539 |
| 1MiB-rtt20: quic-first → quic | t_total_ms | 276.3 | 164.4 | -111.9 | -40.5% | 40.5% | [-112.8; -111.0] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt20: quic-first → quic | t_setup_ms | 92.3 | 54.0 | -38.3 | -41.5% | 41.5% | [-39.3; -37.9] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt20: quic-first → quic | goodput_data_mbit | 85.0 | 85.7 | 0.6 | 0.8% | 0.8% | [0.4; 0.8] | không phân biệt được | 0.00283 |
| 1MiB-rtt20: quic-first → quic | cpu_s_per_gib_total | 161.48 | 135.78 | -25.70 | -15.9% | 15.9% | [-31.95; -15.97] | khác biệt: B tốt hơn | 0.000328 |
| 1MiB-rtt20: quic-first → quic | chunk_wait_p95_ms | 6.6 | 6.4 | -0.2 | -3.6% | 3.6% | [-1.2; 1.5] | không phân biệt được | 0.91 |
| 1MiB-rtt100: quic-first → quic | t_total_ms | 1 019 | 484.4 | -534.9 | -52.5% | 52.5% | [-535.6; -534.1] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt100: quic-first → quic | t_setup_ms | 374.3 | 214.9 | -159.5 | -42.6% | 42.6% | [-160.2; -159.0] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt100: quic-first → quic | goodput_data_mbit | 35.2 | 38.8 | 3.6 | 10.1% | 10.1% | [3.4; 3.6] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt100: quic-first → quic | cpu_s_per_gib_total | 180.33 | 158.00 | -22.32 | -12.4% | 12.4% | [-37.63; -13.57] | khác biệt: B tốt hơn | 0.000182 |
| 1MiB-rtt100: quic-first → quic | chunk_wait_p95_ms | 24.6 | 23.1 | -1.5 | -6.2% | 6.2% | [-2.8; 0.6] | không phân biệt được | 0.104 |
| 1MiB-rtt300: quic-first → quic | t_total_ms | 2 971 | 1 163 | -1 808 | -60.9% | 60.9% | [-1 809; -1 807] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt300: quic-first → quic | t_setup_ms | 1 074 | 614.8 | -459.4 | -42.8% | 42.8% | [-459.8; -458.6] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt300: quic-first → quic | goodput_data_mbit | 12.2 | 21.2 | 9.1 | 74.6% | 74.6% | [9.1; 9.1] | khác biệt: B tốt hơn | 0.000181 |
| 1MiB-rtt300: quic-first → quic | cpu_s_per_gib_total | 233.47 | 175.72 | -57.75 | -24.7% | 24.7% | [-68.40; -51.30] | khác biệt: B tốt hơn | 0.000182 |
| 1MiB-rtt300: quic-first → quic | chunk_wait_p95_ms | 79.0 | 53.1 | -25.8 | -32.7% | 32.7% | [-29.6; -21.2] | khác biệt: B tốt hơn | 0.000183 |
| 10MiB-rtt20: quic-first → quic | t_total_ms | 1 073 | 956.5 | -116.5 | -10.9% | 10.9% | [-117.1; -115.2] | khác biệt: B tốt hơn | 0.000183 |
| 10MiB-rtt20: quic-first → quic | t_setup_ms | 94.3 | 54.9 | -39.4 | -41.8% | 41.8% | [-40.0; -38.6] | khác biệt: B tốt hơn | 0.000183 |
| 10MiB-rtt20: quic-first → quic | goodput_data_mbit | 94.2 | 94.2 | 0.0 | 0.0% | 0.0% | [0.0; 0.1] | không phân biệt được | 0.0493 |
| 10MiB-rtt20: quic-first → quic | cpu_s_per_gib_total | 78.40 | 74.63 | -3.77 | -4.8% | 4.8% | [-6.58; -2.04] | không phân biệt được | 0.000769 |
| 10MiB-rtt20: quic-first → quic | chunk_wait_p95_ms | 6.1 | 6.3 | 0.2 | 2.5% | -2.5% | [-2.3; 1.3] | không phân biệt được | 0.571 |
| 10MiB-rtt100: quic-first → quic | t_total_ms | 1 815 | 1 279 | -535.5 | -29.5% | 29.5% | [-537.3; -534.0] | khác biệt: B tốt hơn | 0.000183 |
| 10MiB-rtt100: quic-first → quic | t_setup_ms | 375.7 | 216.1 | -159.7 | -42.5% | 42.5% | [-160.6; -158.9] | khác biệt: B tốt hơn | 0.000183 |
| 10MiB-rtt100: quic-first → quic | goodput_data_mbit | 81.4 | 82.9 | 1.4 | 1.8% | 1.8% | [1.4; 1.5] | không phân biệt được | 0.000182 |
| 10MiB-rtt100: quic-first → quic | cpu_s_per_gib_total | 81.29 | 78.93 | -2.36 | -2.9% | 2.9% | [-3.82; -1.02] | không phân biệt được | 0.00459 |
| 10MiB-rtt100: quic-first → quic | chunk_wait_p95_ms | 6.2 | 6.8 | 0.5 | 8.7% | -8.7% | [-1.7; 2.5] | không phân biệt được | 0.623 |
| 10MiB-rtt300: quic-first → quic | t_total_ms | 3 871 | 2 050 | -1 821 | -47.0% | 47.0% | [-1 822; -1 819] | khác biệt: B tốt hơn | 0.000183 |
| 10MiB-rtt300: quic-first → quic | t_setup_ms | 1 076 | 615.7 | -460.3 | -42.8% | 42.8% | [-460.8; -459.2] | khác biệt: B tốt hơn | 0.000183 |
| 10MiB-rtt300: quic-first → quic | goodput_data_mbit | 52.9 | 65.4 | 12.5 | 23.6% | 23.6% | [12.4; 12.5] | khác biệt: B tốt hơn | 0.000183 |
| 10MiB-rtt300: quic-first → quic | cpu_s_per_gib_total | 87.98 | 82.67 | -5.31 | -6.0% | 6.0% | [-8.52; -3.06] | khác biệt: B tốt hơn | 0.000183 |
| 10MiB-rtt300: quic-first → quic | chunk_wait_p95_ms | 9.3 | 8.8 | -0.5 | -4.9% | 4.9% | [-1.0; 0.5] | không phân biệt được | 0.307 |
| 64KiB-rtt100-sender-waits: quic-first → quic | t_total_ms | 885.7 | 316.0 | -569.8 | -64.3% | 64.3% | [-570.4; -568.8] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt100-sender-waits: quic-first → quic | t_setup_ms | 473.3 | 264.8 | -208.5 | -44.0% | 44.0% | [-209.4; -207.8] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt100-sender-waits: quic-first → quic | goodput_data_mbit | 9.3 | 10.4 | 1.1 | 12.2% | 12.2% | [1.1; 1.2] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt100-sender-waits: quic-first → quic | cpu_s_per_gib_total | 1 713 | 1 269 | -444.01 | -25.9% | 25.9% | [-543.13; -284.26] | khác biệt: B tốt hơn | 0.000245 |
| 64KiB-rtt100-sender-waits: quic-first → quic | chunk_wait_p95_ms | 1.0 | 32.4 | 31.4 | 3 119% | -3 119% | [-0.9; 32.0] | không phân biệt được | 0.089 |
| 64KiB-rtt300-sender-waits: quic-first → quic | t_total_ms | 2 598 | 788.7 | -1 809 | -69.6% | 69.6% | [-1 810; -1 809] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt300-sender-waits: quic-first → quic | t_setup_ms | 1 375 | 765.3 | -609.3 | -44.3% | 44.3% | [-610.2; -608.7] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt300-sender-waits: quic-first → quic | goodput_data_mbit | 3.1 | 23.3 | 20.2 | 642.3% | 642.3% | [19.7; 20.4] | khác biệt: B tốt hơn | 0.000182 |
| 64KiB-rtt300-sender-waits: quic-first → quic | cpu_s_per_gib_total | 1 983 | 1 233 | -750.39 | -37.8% | 37.8% | [-799.54; -564.43] | khác biệt: B tốt hơn | 0.000182 |
| 64KiB-rtt300-sender-waits: quic-first → quic | chunk_wait_p95_ms | 15.1 | 2.7 | -12.4 | -82.2% | 82.2% | [-14.2; 0.3] | không phân biệt được | 0.0312 |
| 1MiB-rtt100-sender-waits: quic-first → quic | t_total_ms | 1 066 | 483.5 | -582.7 | -54.7% | 54.7% | [-584.0; -581.5] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt100-sender-waits: quic-first → quic | t_setup_ms | 473.9 | 265.0 | -208.9 | -44.1% | 44.1% | [-209.7; -208.4] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt100-sender-waits: quic-first → quic | goodput_data_mbit | 35.5 | 38.8 | 3.3 | 9.4% | 9.4% | [3.1; 3.4] | khác biệt: B tốt hơn | 0.000182 |
| 1MiB-rtt100-sender-waits: quic-first → quic | cpu_s_per_gib_total | 193.69 | 159.69 | -34.00 | -17.6% | 17.6% | [-44.44; -22.22] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt100-sender-waits: quic-first → quic | chunk_wait_p95_ms | 25.5 | 22.6 | -2.9 | -11.2% | 11.2% | [-4.8; -1.8] | khác biệt: B tốt hơn | 0.000769 |
| 1MiB-rtt300-sender-waits: quic-first → quic | t_total_ms | 3 119 | 1 162 | -1 958 | -62.8% | 62.8% | [-1 959; -1 957] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt300-sender-waits: quic-first → quic | t_setup_ms | 1 374 | 765.2 | -608.5 | -44.3% | 44.3% | [-609.6; -607.9] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt300-sender-waits: quic-first → quic | goodput_data_mbit | 12.2 | 21.3 | 9.1 | 74.8% | 74.8% | [9.1; 9.1] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt300-sender-waits: quic-first → quic | cpu_s_per_gib_total | 250.88 | 195.28 | -55.60 | -22.2% | 22.2% | [-62.98; -48.54] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt300-sender-waits: quic-first → quic | chunk_wait_p95_ms | 76.3 | 50.6 | -25.7 | -33.7% | 33.7% | [-27.2; -23.3] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt20: quic-prev → quic | t_total_ms | 171.4 | 76.6 | -94.8 | -55.3% | 55.3% | [-95.7; -93.7] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt20: quic-prev → quic | t_setup_ms | 73.4 | 53.4 | -20.0 | -27.3% | 27.3% | [-20.8; -19.3] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt20: quic-prev → quic | goodput_data_mbit | 42.1 | 43.4 | 1.3 | 3.0% | 3.0% | [0.6; 1.6] | không phân biệt được | 0.00033 |
| 64KiB-rtt20: quic-prev → quic | cpu_s_per_gib_total | 1 076 | 1 048 | -28.67 | -2.7% | 2.7% | [-119.60; 120.42] | không phân biệt được | 1 |
| 64KiB-rtt20: quic-prev → quic | chunk_wait_p95_ms | 0.4 | 0.3 | -0.1 | -20.4% | 20.4% | [-0.6; 0.7] | không phân biệt được | 0.791 |
| 64KiB-rtt100: quic-prev → quic | t_total_ms | 777.8 | 315.6 | -462.2 | -59.4% | 59.4% | [-463.0; -461.1] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt100: quic-prev → quic | t_setup_ms | 314.4 | 214.5 | -99.9 | -31.8% | 31.8% | [-100.6; -99.2] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt100: quic-prev → quic | goodput_data_mbit | 9.3 | 10.5 | 1.2 | 13.3% | 13.3% | [1.2; 1.3] | khác biệt: B tốt hơn | 0.000182 |
| 64KiB-rtt100: quic-prev → quic | cpu_s_per_gib_total | 1 356 | 1 199 | -156.47 | -11.5% | 11.5% | [-194.97; 64.72] | không phân biệt được | 0.162 |
| 64KiB-rtt100: quic-prev → quic | chunk_wait_p95_ms | 5.0 | 0.1 | -4.9 | -97.4% | 97.4% | [-5.0; 26.7] | không phân biệt được | 0.473 |
| 64KiB-rtt300: quic-prev → quic | t_total_ms | 2 291 | 788.3 | -1 503 | -65.6% | 65.6% | [-1 504; -1 502] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt300: quic-prev → quic | t_setup_ms | 914.8 | 614.3 | -300.5 | -32.9% | 32.9% | [-301.4; -300.1] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt300: quic-prev → quic | goodput_data_mbit | 3.1 | 23.1 | 20.0 | 642.9% | 642.9% | [19.6; 20.6] | khác biệt: B tốt hơn | 0.000178 |
| 64KiB-rtt300: quic-prev → quic | cpu_s_per_gib_total | 1 479 | 1 207 | -271.97 | -18.4% | 18.4% | [-407.14; -170.39] | khác biệt: B tốt hơn | 0.000583 |
| 64KiB-rtt300: quic-prev → quic | chunk_wait_p95_ms | 16.8 | 1.0 | -15.9 | -94.1% | 94.1% | [-16.2; -9.9] | khác biệt: B tốt hơn | 0.000583 |
| 1MiB-rtt20: quic-prev → quic | t_total_ms | 257.4 | 164.4 | -93.0 | -36.1% | 36.1% | [-93.6; -91.6] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt20: quic-prev → quic | t_setup_ms | 73.1 | 54.0 | -19.1 | -26.2% | 26.2% | [-19.9; -18.8] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt20: quic-prev → quic | goodput_data_mbit | 85.2 | 85.7 | 0.5 | 0.6% | 0.6% | [0.4; 0.7] | không phân biệt được | 0.00283 |
| 1MiB-rtt20: quic-prev → quic | cpu_s_per_gib_total | 133.58 | 135.78 | 2.20 | 1.6% | -1.6% | [-3.89; 11.57] | không phân biệt được | 0.212 |
| 1MiB-rtt20: quic-prev → quic | chunk_wait_p95_ms | 6.1 | 6.4 | 0.3 | 4.6% | -4.6% | [-1.1; 1.5] | không phân biệt được | 0.91 |
| 1MiB-rtt100: quic-prev → quic | t_total_ms | 959.1 | 484.4 | -474.7 | -49.5% | 49.5% | [-476.2; -474.2] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt100: quic-prev → quic | t_setup_ms | 314.6 | 214.9 | -99.8 | -31.7% | 31.7% | [-100.3; -99.5] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt100: quic-prev → quic | goodput_data_mbit | 35.3 | 38.8 | 3.5 | 9.9% | 9.9% | [3.3; 3.5] | khác biệt: B tốt hơn | 0.000182 |
| 1MiB-rtt100: quic-prev → quic | cpu_s_per_gib_total | 164.66 | 158.00 | -6.66 | -4.0% | 4.0% | [-19.15; 3.17] | không phân biệt được | 0.212 |
| 1MiB-rtt100: quic-prev → quic | chunk_wait_p95_ms | 24.4 | 23.1 | -1.4 | -5.5% | 5.5% | [-3.1; 1.3] | không phân biệt được | 0.345 |
| 1MiB-rtt300: quic-prev → quic | t_total_ms | 2 813 | 1 163 | -1 650 | -58.7% | 58.7% | [-1 651; -1 649] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt300: quic-prev → quic | t_setup_ms | 915.1 | 614.8 | -300.2 | -32.8% | 32.8% | [-300.9; -299.5] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt300: quic-prev → quic | goodput_data_mbit | 12.2 | 21.2 | 9.1 | 74.7% | 74.7% | [9.1; 9.1] | khác biệt: B tốt hơn | 0.00018 |
| 1MiB-rtt300: quic-prev → quic | cpu_s_per_gib_total | 214.27 | 175.72 | -38.55 | -18.0% | 18.0% | [-44.85; -33.08] | khác biệt: B tốt hơn | 0.000182 |
| 1MiB-rtt300: quic-prev → quic | chunk_wait_p95_ms | 76.7 | 53.1 | -23.6 | -30.8% | 30.8% | [-26.9; -18.8] | khác biệt: B tốt hơn | 0.000183 |
| 10MiB-rtt20: quic-prev → quic | t_total_ms | 1 053 | 956.5 | -96.6 | -9.2% | 9.2% | [-97.7; -95.8] | khác biệt: B tốt hơn | 0.000183 |
| 10MiB-rtt20: quic-prev → quic | t_setup_ms | 74.5 | 54.9 | -19.6 | -26.4% | 26.4% | [-20.1; -19.1] | khác biệt: B tốt hơn | 0.000183 |
| 10MiB-rtt20: quic-prev → quic | goodput_data_mbit | 94.2 | 94.2 | 0.0 | 0.0% | 0.0% | [0.0; 0.1] | không phân biệt được | 0.017 |
| 10MiB-rtt20: quic-prev → quic | cpu_s_per_gib_total | 75.84 | 74.63 | -1.21 | -1.6% | 1.6% | [-4.06; 1.06] | không phân biệt được | 0.186 |
| 10MiB-rtt20: quic-prev → quic | chunk_wait_p95_ms | 5.5 | 6.3 | 0.8 | 15.2% | -15.2% | [-1.8; 2.3] | không phân biệt được | 0.678 |
| 10MiB-rtt100: quic-prev → quic | t_total_ms | 1 756 | 1 279 | -476.2 | -27.1% | 27.1% | [-477.4; -474.6] | khác biệt: B tốt hơn | 0.000182 |
| 10MiB-rtt100: quic-prev → quic | t_setup_ms | 315.6 | 216.1 | -99.5 | -31.5% | 31.5% | [-100.4; -98.7] | khác biệt: B tốt hơn | 0.000183 |
| 10MiB-rtt100: quic-prev → quic | goodput_data_mbit | 81.4 | 82.9 | 1.5 | 1.8% | 1.8% | [1.4; 1.5] | không phân biệt được | 0.000181 |
| 10MiB-rtt100: quic-prev → quic | cpu_s_per_gib_total | 80.23 | 78.93 | -1.30 | -1.6% | 1.6% | [-2.19; 0.52] | không phân biệt được | 0.186 |
| 10MiB-rtt100: quic-prev → quic | chunk_wait_p95_ms | 5.9 | 6.8 | 0.9 | 15.3% | -15.3% | [-0.6; 2.7] | không phân biệt được | 0.273 |
| 10MiB-rtt300: quic-prev → quic | t_total_ms | 3 712 | 2 050 | -1 662 | -44.8% | 44.8% | [-1 663; -1 661] | khác biệt: B tốt hơn | 0.000183 |
| 10MiB-rtt300: quic-prev → quic | t_setup_ms | 915.9 | 615.7 | -300.3 | -32.8% | 32.8% | [-300.7; -299.4] | khác biệt: B tốt hơn | 0.000183 |
| 10MiB-rtt300: quic-prev → quic | goodput_data_mbit | 52.9 | 65.4 | 12.5 | 23.6% | 23.6% | [12.5; 12.5] | khác biệt: B tốt hơn | 0.000183 |
| 10MiB-rtt300: quic-prev → quic | cpu_s_per_gib_total | 85.89 | 82.67 | -3.22 | -3.7% | 3.7% | [-4.34; -1.26] | không phân biệt được | 0.00131 |
| 10MiB-rtt300: quic-prev → quic | chunk_wait_p95_ms | 9.2 | 8.8 | -0.3 | -3.7% | 3.7% | [-0.7; 0.4] | không phân biệt được | 0.241 |
| 64KiB-rtt100-sender-waits: quic-prev → quic | t_total_ms | 827.1 | 316.0 | -511.1 | -61.8% | 61.8% | [-512.6; -510.2] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt100-sender-waits: quic-prev → quic | t_setup_ms | 414.3 | 264.8 | -149.5 | -36.1% | 36.1% | [-149.9; -148.8] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt100-sender-waits: quic-prev → quic | goodput_data_mbit | 9.3 | 10.4 | 1.2 | 12.5% | 12.5% | [1.1; 1.2] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt100-sender-waits: quic-prev → quic | cpu_s_per_gib_total | 1 399 | 1 269 | -130.25 | -9.3% | 9.3% | [-253.13; 40.14] | không phân biệt được | 0.0312 |
| 64KiB-rtt100-sender-waits: quic-prev → quic | chunk_wait_p95_ms | 4.7 | 32.4 | 27.7 | 593.9% | -593.9% | [-4.6; 32.3] | không phân biệt được | 0.0539 |
| 64KiB-rtt300-sender-waits: quic-prev → quic | t_total_ms | 2 438 | 788.7 | -1 650 | -67.7% | 67.7% | [-1 650; -1 649] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt300-sender-waits: quic-prev → quic | t_setup_ms | 1 215 | 765.3 | -449.3 | -37.0% | 37.0% | [-450.0; -448.7] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt300-sender-waits: quic-prev → quic | goodput_data_mbit | 3.1 | 23.3 | 20.2 | 642.6% | 642.6% | [19.7; 20.4] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt300-sender-waits: quic-prev → quic | cpu_s_per_gib_total | 1 505 | 1 233 | -271.97 | -18.1% | 18.1% | [-425.98; -140.08] | khác biệt: B tốt hơn | 0.000182 |
| 64KiB-rtt300-sender-waits: quic-prev → quic | chunk_wait_p95_ms | 1.1 | 2.7 | 1.6 | 155.8% | -155.8% | [-10.5; 4.3] | không phân biệt được | 0.427 |
| 1MiB-rtt100-sender-waits: quic-prev → quic | t_total_ms | 1 008 | 483.5 | -524.1 | -52.0% | 52.0% | [-525.0; -523.1] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt100-sender-waits: quic-prev → quic | t_setup_ms | 414.1 | 265.0 | -149.1 | -36.0% | 36.0% | [-149.7; -148.5] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt100-sender-waits: quic-prev → quic | goodput_data_mbit | 35.4 | 38.8 | 3.4 | 9.5% | 9.5% | [3.2; 3.5] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt100-sender-waits: quic-prev → quic | cpu_s_per_gib_total | 162.66 | 159.69 | -2.97 | -1.8% | 1.8% | [-15.87; 10.04] | không phân biệt được | 0.571 |
| 1MiB-rtt100-sender-waits: quic-prev → quic | chunk_wait_p95_ms | 25.8 | 22.6 | -3.1 | -12.2% | 12.2% | [-5.1; -1.7] | khác biệt: B tốt hơn | 0.000246 |
| 1MiB-rtt300-sender-waits: quic-prev → quic | t_total_ms | 2 960 | 1 162 | -1 799 | -60.8% | 60.8% | [-1 799; -1 798] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt300-sender-waits: quic-prev → quic | t_setup_ms | 1 214 | 765.2 | -449.0 | -37.0% | 37.0% | [-449.6; -448.6] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt300-sender-waits: quic-prev → quic | goodput_data_mbit | 12.2 | 21.3 | 9.1 | 74.8% | 74.8% | [9.1; 9.1] | khác biệt: B tốt hơn | 0.000181 |
| 1MiB-rtt300-sender-waits: quic-prev → quic | cpu_s_per_gib_total | 218.88 | 195.28 | -23.60 | -10.8% | 10.8% | [-36.97; -17.56] | khác biệt: B tốt hơn | 0.000182 |
| 1MiB-rtt300-sender-waits: quic-prev → quic | chunk_wait_p95_ms | 76.5 | 50.6 | -25.9 | -33.9% | 33.9% | [-27.8; -23.4] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt20: baseline → quic | t_total_ms | 241.3 | 76.6 | -164.6 | -68.2% | 68.2% | [-165.3; -163.4] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt20: baseline → quic | t_setup_ms | 133.8 | 53.4 | -80.4 | -60.1% | 60.1% | [-81.5; -79.7] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt20: baseline → quic | goodput_data_mbit | 39.8 | 43.4 | 3.6 | 9.1% | 9.1% | [3.0; 3.9] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt20: baseline → quic | cpu_s_per_gib_total | 1 561 | 1 048 | -512.82 | -32.9% | 32.9% | [-622.59; -325.22] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt20: baseline → quic | chunk_wait_p95_ms | 1.5 | 0.3 | -1.1 | -77.4% | 77.4% | [-1.3; -0.3] | khác biệt: B tốt hơn | 0.014 |
| 64KiB-rtt100: baseline → quic | t_total_ms | 1 085 | 315.6 | -769.2 | -70.9% | 70.9% | [-816.4; -768.1] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt100: baseline → quic | t_setup_ms | 576.1 | 214.5 | -361.6 | -62.8% | 62.8% | [-362.2; -360.3] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt100: baseline → quic | goodput_data_mbit | 9.9 | 10.5 | 0.6 | 6.4% | 6.4% | [0.6; 5.4] | khác biệt: B tốt hơn | 0.000181 |
| 64KiB-rtt100: baseline → quic | cpu_s_per_gib_total | 1 672 | 1 199 | -472.68 | -28.3% | 28.3% | [-512.82; -237.57] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt100: baseline → quic | chunk_wait_p95_ms | 1.5 | 0.1 | -1.3 | -90.9% | 90.9% | [-50.3; 30.2] | không phân biệt được | 0.0312 |
| 64KiB-rtt300: baseline → quic | t_total_ms | 2 883 | 788.3 | -2 095 | -72.7% | 72.7% | [-2 243; -2 094] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt300: baseline → quic | t_setup_ms | 1 375 | 614.3 | -760.3 | -55.3% | 55.3% | [-760.6; -759.6] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt300: baseline → quic | goodput_data_mbit | 3.4 | 23.1 | 19.7 | 576.9% | 576.9% | [19.3; 21.3] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt300: baseline → quic | cpu_s_per_gib_total | 1 774 | 1 207 | -566.89 | -32.0% | 32.0% | [-695.50; -436.59] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt300: baseline → quic | chunk_wait_p95_ms | 1.5 | 1.0 | -0.5 | -33.5% | 33.5% | [-149.4; 2.8] | không phân biệt được | 0.104 |
| 1MiB-rtt20: baseline → quic | t_total_ms | 321.9 | 164.4 | -157.5 | -48.9% | 48.9% | [-159.1; -156.6] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt20: baseline → quic | t_setup_ms | 133.9 | 54.0 | -79.9 | -59.7% | 59.7% | [-81.4; -79.3] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt20: baseline → quic | goodput_data_mbit | 89.7 | 85.7 | -4.0 | -4.5% | -4.5% | [-4.2; -3.7] | không phân biệt được | 0.000183 |
| 1MiB-rtt20: baseline → quic | cpu_s_per_gib_total | 113.66 | 135.78 | 22.12 | 19.5% | -19.5% | [14.49; 36.51] | khác biệt: B kém hơn | 0.00131 |
| 1MiB-rtt20: baseline → quic | chunk_wait_p95_ms | 3.9 | 6.4 | 2.5 | 65.8% | -65.8% | [1.7; 3.9] | khác biệt: B kém hơn | 0.000246 |
| 1MiB-rtt100: baseline → quic | t_total_ms | 1 301 | 484.4 | -817.0 | -62.8% | 62.8% | [-827.0; -774.6] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt100: baseline → quic | t_setup_ms | 575.5 | 214.9 | -360.7 | -62.7% | 62.7% | [-361.5; -360.0] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt100: baseline → quic | goodput_data_mbit | 31.1 | 38.8 | 7.7 | 24.7% | 24.7% | [2.0; 8.7] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt100: baseline → quic | cpu_s_per_gib_total | 121.96 | 158.00 | 36.04 | 29.6% | -29.6% | [23.09; 46.08] | khác biệt: B kém hơn | 0.000183 |
| 1MiB-rtt100: baseline → quic | chunk_wait_p95_ms | 34.9 | 23.1 | -11.9 | -34.0% | 34.0% | [-15.7; -5.0] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt300: baseline → quic | t_total_ms | 3 358 | 1 163 | -2 195 | -65.4% | 65.4% | [-2 198; -2 192] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt300: baseline → quic | t_setup_ms | 1 374 | 614.8 | -759.4 | -55.3% | 55.3% | [-759.9; -758.4] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt300: baseline → quic | goodput_data_mbit | 13.4 | 21.2 | 7.9 | 58.9% | 58.9% | [7.8; 8.0] | khác biệt: B tốt hơn | 0.000181 |
| 1MiB-rtt300: baseline → quic | cpu_s_per_gib_total | 124.06 | 175.72 | 51.66 | 41.6% | -41.6% | [39.63; 57.50] | khác biệt: B kém hơn | 0.000182 |
| 1MiB-rtt300: baseline → quic | chunk_wait_p95_ms | 127.4 | 53.1 | -74.3 | -58.3% | 58.3% | [-76.3; -72.2] | khác biệt: B tốt hơn | 0.000183 |
| 10MiB-rtt20: baseline → quic | t_total_ms | 1 114 | 956.5 | -158.0 | -14.2% | 14.2% | [-158.9; -157.2] | khác biệt: B tốt hơn | 0.000183 |
| 10MiB-rtt20: baseline → quic | t_setup_ms | 134.1 | 54.9 | -79.2 | -59.1% | 59.1% | [-80.0; -78.2] | khác biệt: B tốt hơn | 0.000183 |
| 10MiB-rtt20: baseline → quic | goodput_data_mbit | 94.9 | 94.2 | -0.7 | -0.7% | -0.7% | [-0.7; -0.7] | không phân biệt được | 0.000182 |
| 10MiB-rtt20: baseline → quic | cpu_s_per_gib_total | 25.64 | 74.63 | 48.99 | 191.1% | -191.1% | [46.12; 50.59] | khác biệt: B kém hơn | 0.000183 |
| 10MiB-rtt20: baseline → quic | chunk_wait_p95_ms | 3.8 | 6.3 | 2.5 | 66.7% | -66.7% | [0.9; 4.3] | khác biệt: B kém hơn | 0.000769 |
| 10MiB-rtt100: baseline → quic | t_total_ms | 2 285 | 1 279 | -1 005 | -44.0% | 44.0% | [-1 035; -986.3] | khác biệt: B tốt hơn | 0.000183 |
| 10MiB-rtt100: baseline → quic | t_setup_ms | 575.3 | 216.1 | -359.2 | -62.4% | 62.4% | [-360.3; -358.4] | khác biệt: B tốt hơn | 0.000183 |
| 10MiB-rtt100: baseline → quic | goodput_data_mbit | 67.1 | 82.9 | 15.8 | 23.5% | 23.5% | [14.7; 17.5] | khác biệt: B tốt hơn | 0.000182 |
| 10MiB-rtt100: baseline → quic | cpu_s_per_gib_total | 26.97 | 78.93 | 51.96 | 192.6% | -192.6% | [50.86; 53.13] | khác biệt: B kém hơn | 0.000183 |
| 10MiB-rtt100: baseline → quic | chunk_wait_p95_ms | 4.9 | 6.8 | 1.9 | 39.1% | -39.1% | [0.5; 3.6] | khác biệt: B kém hơn | 0.00283 |
| 10MiB-rtt300: baseline → quic | t_total_ms | 4 874 | 2 050 | -2 824 | -57.9% | 57.9% | [-2 916; -2 699] | khác biệt: B tốt hơn | 0.000183 |
| 10MiB-rtt300: baseline → quic | t_setup_ms | 1 374 | 615.7 | -758.0 | -55.2% | 55.2% | [-759.0; -757.2] | khác biệt: B tốt hơn | 0.000183 |
| 10MiB-rtt300: baseline → quic | goodput_data_mbit | 39.2 | 65.4 | 26.2 | 66.9% | 66.9% | [23.8; 27.9] | khác biệt: B tốt hơn | 0.000183 |
| 10MiB-rtt300: baseline → quic | cpu_s_per_gib_total | 28.92 | 82.67 | 53.75 | 185.8% | -185.8% | [52.80; 54.82] | khác biệt: B kém hơn | 0.000182 |
| 10MiB-rtt300: baseline → quic | chunk_wait_p95_ms | 4.4 | 8.8 | 4.5 | 102.1% | -102.1% | [3.8; 5.3] | khác biệt: B kém hơn | 0.000183 |
| 64KiB-rtt100-sender-waits: baseline → quic | t_total_ms | 1 134 | 316.0 | -817.6 | -72.1% | 72.1% | [-818.2; -816.7] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt100-sender-waits: baseline → quic | t_setup_ms | 675.2 | 264.8 | -410.4 | -60.8% | 60.8% | [-410.9; -409.6] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt100-sender-waits: baseline → quic | goodput_data_mbit | 9.8 | 10.4 | 0.6 | 5.8% | 5.8% | [0.5; 0.6] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt100-sender-waits: baseline → quic | cpu_s_per_gib_total | 1 659 | 1 269 | -389.94 | -23.5% | 23.5% | [-502.17; -173.67] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt100-sender-waits: baseline → quic | chunk_wait_p95_ms | 1.5 | 32.4 | 30.9 | 2 106% | -2 106% | [-1.4; 31.5] | không phân biệt được | 0.345 |
| 64KiB-rtt300-sender-waits: baseline → quic | t_total_ms | 3 335 | 788.7 | -2 547 | -76.4% | 76.4% | [-2 620; -2 546] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt300-sender-waits: baseline → quic | t_setup_ms | 1 977 | 765.3 | -1 212 | -61.3% | 61.3% | [-1 212; -1 210] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt300-sender-waits: baseline → quic | goodput_data_mbit | 3.4 | 23.3 | 19.9 | 581.9% | 581.9% | [19.5; 20.4] | khác biệt: B tốt hơn | 0.00018 |
| 64KiB-rtt300-sender-waits: baseline → quic | cpu_s_per_gib_total | 1 728 | 1 233 | -494.80 | -28.6% | 28.6% | [-628.33; -368.64] | khác biệt: B tốt hơn | 0.000182 |
| 64KiB-rtt300-sender-waits: baseline → quic | chunk_wait_p95_ms | 1.4 | 2.7 | 1.3 | 87.5% | -87.5% | [-72.8; 4.0] | không phân biệt được | 0.385 |
| 1MiB-rtt100-sender-waits: baseline → quic | t_total_ms | 1 351 | 483.5 | -868.0 | -64.2% | 64.2% | [-873.2; -827.8] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt100-sender-waits: baseline → quic | t_setup_ms | 675.5 | 265.0 | -410.5 | -60.8% | 60.8% | [-410.9; -409.7] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt100-sender-waits: baseline → quic | goodput_data_mbit | 30.9 | 38.8 | 7.9 | 25.6% | 25.6% | [2.3; 8.5] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt100-sender-waits: baseline → quic | cpu_s_per_gib_total | 121.86 | 159.69 | 37.84 | 31.1% | -31.1% | [25.80; 50.69] | khác biệt: B kém hơn | 0.000182 |
| 1MiB-rtt100-sender-waits: baseline → quic | chunk_wait_p95_ms | 38.0 | 22.6 | -15.4 | -40.5% | 40.5% | [-17.3; -5.2] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt300-sender-waits: baseline → quic | t_total_ms | 3 811 | 1 162 | -2 649 | -69.5% | 69.5% | [-2 654; -2 646] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt300-sender-waits: baseline → quic | t_setup_ms | 1 977 | 765.2 | -1 212 | -61.3% | 61.3% | [-1 212; -1 211] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt300-sender-waits: baseline → quic | goodput_data_mbit | 13.4 | 21.3 | 7.9 | 59.3% | 59.3% | [7.9; 8.0] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt300-sender-waits: baseline → quic | cpu_s_per_gib_total | 132.10 | 195.28 | 63.18 | 47.8% | -47.8% | [57.34; 69.99] | khác biệt: B kém hơn | 0.000183 |
| 1MiB-rtt300-sender-waits: baseline → quic | chunk_wait_p95_ms | 128.6 | 50.6 | -78.0 | -60.7% | 60.7% | [-81.4; -75.5] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt20: baseline → quic-first | t_total_ms | 241.3 | 190.3 | -51.0 | -21.1% | 21.1% | [-51.7; -49.6] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt20: baseline → quic-first | t_setup_ms | 133.8 | 92.7 | -41.2 | -30.8% | 30.8% | [-42.1; -39.8] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt20: baseline → quic-first | goodput_data_mbit | 39.8 | 41.8 | 2.0 | 4.9% | 4.9% | [1.7; 2.4] | không phân biệt được | 0.000183 |
| 64KiB-rtt20: baseline → quic-first | cpu_s_per_gib_total | 1 561 | 1 416 | -145.00 | -9.3% | 9.3% | [-197.43; 33.59] | không phân biệt được | 0.14 |
| 64KiB-rtt20: baseline → quic-first | chunk_wait_p95_ms | 1.5 | 0.4 | -1.0 | -69.6% | 69.6% | [-1.4; -0.0] | khác biệt: B tốt hơn | 0.0312 |
| 64KiB-rtt100: baseline → quic-first | t_total_ms | 1 085 | 838.2 | -246.6 | -22.7% | 22.7% | [-293.8; -245.5] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt100: baseline → quic-first | t_setup_ms | 576.1 | 374.1 | -202.0 | -35.1% | 35.1% | [-202.8; -200.5] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt100: baseline → quic-first | goodput_data_mbit | 9.9 | 9.1 | -0.8 | -7.7% | -7.7% | [-0.8; 4.0] | không phân biệt được | 0.14 |
| 64KiB-rtt100: baseline → quic-first | cpu_s_per_gib_total | 1 672 | 1 635 | -36.86 | -2.2% | 2.2% | [-149.91; 190.87] | không phân biệt được | 0.384 |
| 64KiB-rtt100: baseline → quic-first | chunk_wait_p95_ms | 1.5 | 5.4 | 3.9 | 270.5% | -270.5% | [-45.1; 4.6] | không phân biệt được | 0.678 |
| 64KiB-rtt300: baseline → quic-first | t_total_ms | 2 883 | 2 451 | -432.2 | -15.0% | 15.0% | [-580.2; -430.9] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt300: baseline → quic-first | t_setup_ms | 1 375 | 1 074 | -300.6 | -21.9% | 21.9% | [-300.9; -299.5] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt300: baseline → quic-first | goodput_data_mbit | 3.4 | 3.1 | -0.3 | -9.7% | -9.7% | [-0.3; 1.4] | không phân biệt được | 0.14 |
| 64KiB-rtt300: baseline → quic-first | cpu_s_per_gib_total | 1 774 | 1 805 | 31.13 | 1.8% | -1.8% | [-83.56; 222.82] | không phân biệt được | 0.623 |
| 64KiB-rtt300: baseline → quic-first | chunk_wait_p95_ms | 1.5 | 16.0 | 14.5 | 981.2% | -981.2% | [-134.4; 15.5] | không phân biệt được | 0.678 |
| 1MiB-rtt20: baseline → quic-first | t_total_ms | 321.9 | 276.3 | -45.5 | -14.1% | 14.1% | [-47.2; -44.7] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt20: baseline → quic-first | t_setup_ms | 133.9 | 92.3 | -41.7 | -31.1% | 31.1% | [-43.1; -40.6] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt20: baseline → quic-first | goodput_data_mbit | 89.7 | 85.0 | -4.6 | -5.2% | -5.2% | [-4.8; -4.4] | khác biệt: B kém hơn | 0.000183 |
| 1MiB-rtt20: baseline → quic-first | cpu_s_per_gib_total | 113.66 | 161.48 | 47.82 | 42.1% | -42.1% | [39.01; 59.19] | khác biệt: B kém hơn | 0.000183 |
| 1MiB-rtt20: baseline → quic-first | chunk_wait_p95_ms | 3.9 | 6.6 | 2.8 | 72.0% | -72.0% | [1.4; 3.5] | khác biệt: B kém hơn | 0.00033 |
| 1MiB-rtt100: baseline → quic-first | t_total_ms | 1 301 | 1 019 | -282.1 | -21.7% | 21.7% | [-292.0; -239.7] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt100: baseline → quic-first | t_setup_ms | 575.5 | 374.3 | -201.2 | -35.0% | 35.0% | [-202.0; -200.4] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt100: baseline → quic-first | goodput_data_mbit | 31.1 | 35.2 | 4.1 | 13.3% | 13.3% | [-1.5; 5.2] | không phân biệt được | 0.473 |
| 1MiB-rtt100: baseline → quic-first | cpu_s_per_gib_total | 121.96 | 180.33 | 58.37 | 47.9% | -47.9% | [52.63; 71.12] | khác biệt: B kém hơn | 0.000182 |
| 1MiB-rtt100: baseline → quic-first | chunk_wait_p95_ms | 34.9 | 24.6 | -10.3 | -29.6% | 29.6% | [-15.3; -3.7] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt300: baseline → quic-first | t_total_ms | 3 358 | 2 971 | -387.0 | -11.5% | 11.5% | [-389.8; -383.5] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt300: baseline → quic-first | t_setup_ms | 1 374 | 1 074 | -300.0 | -21.8% | 21.8% | [-300.8; -299.1] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt300: baseline → quic-first | goodput_data_mbit | 13.4 | 12.2 | -1.2 | -9.0% | -9.0% | [-1.3; -1.1] | khác biệt: B kém hơn | 0.000181 |
| 1MiB-rtt300: baseline → quic-first | cpu_s_per_gib_total | 124.06 | 233.47 | 109.41 | 88.2% | -88.2% | [98.20; 117.66] | khác biệt: B kém hơn | 0.000183 |
| 1MiB-rtt300: baseline → quic-first | chunk_wait_p95_ms | 127.4 | 79.0 | -48.4 | -38.0% | 38.0% | [-52.9; -44.9] | khác biệt: B tốt hơn | 0.000183 |
| 10MiB-rtt20: baseline → quic-first | t_total_ms | 1 114 | 1 073 | -41.5 | -3.7% | 3.7% | [-42.8; -40.9] | không phân biệt được | 0.000183 |
| 10MiB-rtt20: baseline → quic-first | t_setup_ms | 134.1 | 94.3 | -39.7 | -29.6% | 29.6% | [-40.6; -38.9] | khác biệt: B tốt hơn | 0.000183 |
| 10MiB-rtt20: baseline → quic-first | goodput_data_mbit | 94.9 | 94.2 | -0.7 | -0.8% | -0.8% | [-0.7; -0.7] | không phân biệt được | 0.000182 |
| 10MiB-rtt20: baseline → quic-first | cpu_s_per_gib_total | 25.64 | 78.40 | 52.76 | 205.8% | -205.8% | [51.75; 53.49] | khác biệt: B kém hơn | 0.000183 |
| 10MiB-rtt20: baseline → quic-first | chunk_wait_p95_ms | 3.8 | 6.1 | 2.4 | 62.6% | -62.6% | [1.8; 3.9] | khác biệt: B kém hơn | 0.000183 |
| 10MiB-rtt100: baseline → quic-first | t_total_ms | 2 285 | 1 815 | -470.0 | -20.6% | 20.6% | [-499.9; -450.1] | khác biệt: B tốt hơn | 0.000183 |
| 10MiB-rtt100: baseline → quic-first | t_setup_ms | 575.3 | 375.7 | -199.5 | -34.7% | 34.7% | [-200.3; -198.9] | khác biệt: B tốt hơn | 0.000183 |
| 10MiB-rtt100: baseline → quic-first | goodput_data_mbit | 67.1 | 81.4 | 14.3 | 21.4% | 21.4% | [13.3; 16.0] | khác biệt: B tốt hơn | 0.000183 |
| 10MiB-rtt100: baseline → quic-first | cpu_s_per_gib_total | 26.97 | 81.29 | 54.32 | 201.4% | -201.4% | [53.25; 55.73] | khác biệt: B kém hơn | 0.000183 |
| 10MiB-rtt100: baseline → quic-first | chunk_wait_p95_ms | 4.9 | 6.2 | 1.4 | 28.0% | -28.0% | [0.3; 3.3] | khác biệt: B kém hơn | 0.00911 |
| 10MiB-rtt300: baseline → quic-first | t_total_ms | 4 874 | 3 871 | -1 003 | -20.6% | 20.6% | [-1 096; -877.6] | khác biệt: B tốt hơn | 0.000183 |
| 10MiB-rtt300: baseline → quic-first | t_setup_ms | 1 374 | 1 076 | -297.7 | -21.7% | 21.7% | [-299.0; -297.1] | khác biệt: B tốt hơn | 0.000183 |
| 10MiB-rtt300: baseline → quic-first | goodput_data_mbit | 39.2 | 52.9 | 13.8 | 35.1% | 35.1% | [11.3; 15.4] | khác biệt: B tốt hơn | 0.000183 |
| 10MiB-rtt300: baseline → quic-first | cpu_s_per_gib_total | 28.92 | 87.98 | 59.06 | 204.2% | -204.2% | [56.92; 62.27] | khác biệt: B kém hơn | 0.000182 |
| 10MiB-rtt300: baseline → quic-first | chunk_wait_p95_ms | 4.4 | 9.3 | 4.9 | 112.4% | -112.4% | [4.1; 5.6] | khác biệt: B kém hơn | 0.000183 |
| 64KiB-rtt100-sender-waits: baseline → quic-first | t_total_ms | 1 134 | 885.7 | -247.8 | -21.9% | 21.9% | [-248.7; -247.1] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt100-sender-waits: baseline → quic-first | t_setup_ms | 675.2 | 473.3 | -201.9 | -29.9% | 29.9% | [-202.5; -200.9] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt100-sender-waits: baseline → quic-first | goodput_data_mbit | 9.8 | 9.3 | -0.6 | -5.8% | -5.8% | [-0.6; -0.5] | khác biệt: B kém hơn | 0.00283 |
| 64KiB-rtt100-sender-waits: baseline → quic-first | cpu_s_per_gib_total | 1 659 | 1 713 | 54.07 | 3.3% | -3.3% | [-74.55; 203.98] | không phân biệt được | 0.14 |
| 64KiB-rtt100-sender-waits: baseline → quic-first | chunk_wait_p95_ms | 1.5 | 1.0 | -0.5 | -31.5% | 31.5% | [-0.8; 3.5] | không phân biệt được | 0.521 |
| 64KiB-rtt300-sender-waits: baseline → quic-first | t_total_ms | 3 335 | 2 598 | -737.2 | -22.1% | 22.1% | [-810.9; -736.4] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt300-sender-waits: baseline → quic-first | t_setup_ms | 1 977 | 1 375 | -602.2 | -30.5% | 30.5% | [-603.0; -600.7] | khác biệt: B tốt hơn | 0.000183 |
| 64KiB-rtt300-sender-waits: baseline → quic-first | goodput_data_mbit | 3.4 | 3.1 | -0.3 | -8.1% | -8.1% | [-0.3; 0.6] | không phân biệt được | 0.0255 |
| 64KiB-rtt300-sender-waits: baseline → quic-first | cpu_s_per_gib_total | 1 728 | 1 983 | 255.59 | 14.8% | -14.8% | [36.86; 313.75] | khác biệt: B kém hơn | 0.00911 |
| 64KiB-rtt300-sender-waits: baseline → quic-first | chunk_wait_p95_ms | 1.4 | 15.1 | 13.7 | 955.2% | -955.2% | [-60.4; 15.1] | không phân biệt được | 0.0757 |
| 1MiB-rtt100-sender-waits: baseline → quic-first | t_total_ms | 1 351 | 1 066 | -285.3 | -21.1% | 21.1% | [-290.5; -244.8] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt100-sender-waits: baseline → quic-first | t_setup_ms | 675.5 | 473.9 | -201.6 | -29.8% | 29.8% | [-202.1; -200.7] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt100-sender-waits: baseline → quic-first | goodput_data_mbit | 30.9 | 35.5 | 4.6 | 14.8% | 14.8% | [-1.1; 5.2] | không phân biệt được | 0.14 |
| 1MiB-rtt100-sender-waits: baseline → quic-first | cpu_s_per_gib_total | 121.86 | 193.69 | 71.83 | 58.9% | -58.9% | [63.39; 82.48] | khác biệt: B kém hơn | 0.000182 |
| 1MiB-rtt100-sender-waits: baseline → quic-first | chunk_wait_p95_ms | 38.0 | 25.5 | -12.5 | -33.0% | 33.0% | [-13.6; -2.1] | khác biệt: B tốt hơn | 0.000246 |
| 1MiB-rtt300-sender-waits: baseline → quic-first | t_total_ms | 3 811 | 3 119 | -691.2 | -18.1% | 18.1% | [-695.7; -687.9] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt300-sender-waits: baseline → quic-first | t_setup_ms | 1 977 | 1 374 | -603.1 | -30.5% | 30.5% | [-603.9; -601.9] | khác biệt: B tốt hơn | 0.000183 |
| 1MiB-rtt300-sender-waits: baseline → quic-first | goodput_data_mbit | 13.4 | 12.2 | -1.2 | -8.9% | -8.9% | [-1.2; -1.1] | khác biệt: B kém hơn | 0.000183 |
| 1MiB-rtt300-sender-waits: baseline → quic-first | cpu_s_per_gib_total | 132.10 | 250.88 | 118.78 | 89.9% | -89.9% | [111.21; 126.52] | khác biệt: B kém hơn | 0.000183 |
| 1MiB-rtt300-sender-waits: baseline → quic-first | chunk_wait_p95_ms | 128.6 | 76.3 | -52.3 | -40.7% | 40.7% | [-55.8; -50.6] | khác biệt: B tốt hơn | 0.000183 |

## Kiểm tra mô phỏng mạng trước khi đo

| Batch / điểm | RTT danh định | RTT đo (min ping) | sai số | delay/chặng | iperf3 TCP (Mbit/s) | UDP mất (iperf3) | netem rơi |
|---|---|---|---|---|---|---|---|
| 20261217-134455 / 64KiB-rtt100-sender-waits | 100.0 | 100.150 | 0.15% | 25.0000 | 88.1 | 0.00% | 0.00% |
| 20261217-134455 / 1MiB-rtt100 | 100.0 | 100.134 | 0.13% | 25.0000 | 88.4 | 0.00% | 0.00% |
| 20261217-134455 / 10MiB-rtt20 | 20.0 | 20.111 | 0.56% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261217-134455 / 64KiB-rtt20 | 20.0 | 20.113 | 0.56% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261217-134455 / 64KiB-rtt300-sender-waits | 300.0 | 300.156 | 0.05% | 75.0000 | 63.3 | 0.00% | 0.00% |
| 20261217-134455 / 64KiB-rtt100 | 100.0 | 100.132 | 0.13% | 25.0000 | 88.1 | 0.00% | 0.00% |
| 20261217-134455 / 1MiB-rtt100-sender-waits | 100.0 | 100.142 | 0.14% | 25.0000 | 88.1 | 0.00% | 0.00% |
| 20261217-134455 / 10MiB-rtt100 | 100.0 | 100.162 | 0.16% | 25.0000 | 88.4 | 0.00% | 0.00% |
| 20261217-134455 / 64KiB-rtt300 | 300.0 | 300.138 | 0.05% | 75.0000 | 63.3 | 0.00% | 0.00% |
| 20261217-134455 / 1MiB-rtt20 | 20.0 | 20.131 | 0.66% | 5.0000 | 94.7 | 0.00% | 0.00% |
| 20261217-134455 / 1MiB-rtt300-sender-waits | 300.0 | 300.133 | 0.04% | 75.0000 | 63.3 | 0.00% | 0.00% |
| 20261217-134455 / 1MiB-rtt300 | 300.0 | 300.151 | 0.05% | 75.0000 | 63.2 | 0.00% | 0.00% |
| 20261217-134455 / 10MiB-rtt300 | 300.0 | 300.157 | 0.05% | 75.0000 | 63.3 | 0.00% | 0.00% |

