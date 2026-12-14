# Bằng chứng: đồng hồ của WSL2 chạy sai, và cách giữ nó

Ngày 14/12/2026, ở batch E2 đầu tiên, ping đo RTT 200 ms ra 100,2 ms. Lần hiệu chỉnh ngay trước đó lại đo được 200,4 ms. Truy nguyên ra:

- **Hai tác tử chỉnh đồng hồ kernel:** chronyd của distro hệ thống WSL (bám đồng hồ PTP của Hyper-V, `/dev/ptp_hyperv`) và systemd-timesyncd của Ubuntu (bám NTP). Giờ Windows và NTP lệch nhau khoảng 0,5 s.
- **Hệ quả cho CLOCK_REALTIME:** bị lùi khoảng 0,5 s mỗi ~32 s. Ping kẹp RTT âm về 0, nên ra mẫu min = 0.
- **Hệ quả cho CLOCK_MONOTONIC:** bị slew nhanh 1,5–1,9%. Đây là đồng hồ của netem, TCP và quic-go. CLOCK_MONOTONIC_RAW thì khớp đồng hồ của host.

| Tệp | Nội dung |
|---|---|
| `diagnosis-20261214.txt` | nguyên văn lệnh và đầu ra của 10 bước chẩn đoán, theo thời gian (trích từ nhật ký phiên làm việc) |
| `hold-final-test-20261214T082419Z.json` | kết quả `lab.py clock-hold` ở lần thử cuối: trạng thái trước, các cửa sổ 10 s, trạng thái sau |
| `scripts/` | các script chẩn đoán đã chạy, giữ nguyên, kể cả đường dẫn scratchpad bên trong |

Các con số chính, đều có trong `diagnosis-20261214.txt`:

| Bước | Kết quả |
|---|---|
| 1. `clockstep.py`, 75 s | REALTIME − MONOTONIC nhảy −508,086 ms và −485,122 ms, cách nhau 32 s |
| 2. `clockrate.py`, 60 s, so với PTP | MONOTONIC/PTP = 1,015586 (+1,5586%); RAW/PTP = 1,000000 |
| 3. `tickwatch.py`, 150 s | `tick` của adjtimex đổi liên tục trong 10115–10577 (danh định 10000) |
| 4. so với QPC của Windows, 60 s | QPC 60,101714 s; MONOTONIC 61,156761 s (+1,76%); RAW 60,018214 s |
| 5. bản giữ thứ nhất | dừng timesyncd, `hv_utils.timesync_implicit=N`, đặt lại tick: chronyd vẫn chỉnh, tick xuống 9661 → bỏ cách này |
| 6. ftrace `sys_enter_clock_adjtime` | người gọi là `chronyd-124` |
| 7. `chronyc tracking` trong `wsl --system` | nguồn PHC0, tần số 0,274 ppm, cập nhật mỗi 8 s |
| 8. bản giữ thứ hai | báo ổn định quá sớm: 60 s sau, MONOTONIC 60,436707 s so với QPC 60,018824 s (+0,70%) |
| 10. bản giữ cuối | MONOTONIC 60,010801 s, RAW 60,010781 s, PTP 60,010764 s, REALTIME 60,010805 s; QPC 60,016633 s |

Ở bước 4 và 8, hai khoảng thời gian (Windows và WSL) được đánh dấu bằng tệp cờ dò mỗi 0,5 ms, nên đầu và cuối lệch nhau một chút. Vì vậy RAW và QPC chênh nhau tới 0,08 s, còn chênh lệch của MONOTONIC thì lớn hơn nhiều.

Cách giữ đồng hồ (`benchmark/harness/lab.py`, phần Clock) được chạy suốt chiến dịch:

1. che (mask) systemd-timesyncd, để chỉ còn chronyd của WSL chỉnh đồng hồ;
2. chờ ba cửa sổ 10 s liên tiếp thỏa đủ ba điều kiện:
   - |MONOTONIC/RAW − 1| ≤ 1e-4;
   - không bước nào quá 1 ms;
   - |PTP − REALTIME| ≤ 2 ms.

Bản giữ cuối không đụng tới `tick` hay tham số hv_utils. Bản thứ nhất đã để `hv_utils.timesync_implicit` ở N; `scripts/holdcheck2.sh` trả nó về Y trước lần thử cuối.

Trong dữ liệu đo:

- mỗi batch ghi lần giữ đồng hồ của nó vào `batch.json` (`clock_hold`);
- mỗi lượt ghi một lần kiểm đồng hồ (`clock` trong `runs.jsonl`);
- các mốc thời gian là CLOCK_MONOTONIC_RAW.
