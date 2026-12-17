# Kết quả kiểm thử livestream (LS-AC0..LS-AC6)

Ngày đo: 16–17/12/2026 (giờ UTC trong các tệp). Đặc tả: `docs/livestream/spec.md` (v5.1).

**Máy đo:** EC2 ap-southeast-2 m7i-flex.large, 2 vCPU là hai luồng của một nhân Xeon Platinum 8488C, RAM 7,6 GiB, kernel 7.0, Go 1.27.5. Đây là cấu hình lớn nhất dùng được cho đồ án.

**Lab mạng:** ba network namespace có sẵn của croc-quic (`benchmark/harness/lab.py`): streamer ↔ relay ↔ viewer, trễ 5 ms trên mỗi chiều, nên RTT khoảng 20 ms.

**Nguyên tắc:** mỗi con số dưới đây trỏ tới một tệp dữ liệu thô trong `benchmark/results/livestream/`. Cái gì chưa đo thì ghi là chưa đo.

## Tóm tắt

| Mã | Tiêu chí (đặc tả) | Kết quả | Trạng thái |
|---|---|---|---|
| Giai đoạn 1 | test vector, sửa 1 byte bị từ chối | vector HKDF và pin khớp cài đặt độc lập (Python); sửa từng byte của gói video, audio, chat đều bị từ chối | đạt |
| Giai đoạn 2 | 10 viewer ổn định với `-race`; viewer chậm không làm rớt khung của viewer khác | 15 test tích hợp, 3 lượt `-race` liên tiếp đều xanh; 2 viewer khỏe nhận ≥ 95 % khung khi viewer thứ ba ngừng đọc | đạt |
| LS-AC0 | CPU, RAM, gói/s ở 50/100/200 viewer, GSO bật/tắt | 200 viewer × 2 Mbit/s: relay dùng 65–71 % một luồng CPU, 432 Mbit/s, 60.000 gói/s; GSO giảm CPU 2–6 điểm (mục 1) | đo xong |
| LS-AC1 | ≥ 95 % khung lệch ≤ 30 ms; RTT 120 ms không drop nhầm | trình duyệt trên một máy: 98,6–100 % ở cả AudioClock và LocalSteadyClock (mục 5); Player qua relay ở Sydney (RTT 144 ms): 98,9–99,5 % (96,8–99,5 % tính cả khung bỏ); tầng Go qua Internet RTT 141 ms: 0 khung bị bỏ (mục 6) | đạt |
| LS-AC2a | viewer yếu (600 kbit/s, 2 %) hạ xuống 360p24 mượt | hạ sau 5 s; 96 % thời gian ở 360p; trung vị 24 fps; viewer khỏe 30 fps ở 100 % số giây | đạt |
| LS-AC2b | 200 kbit/s, 5 %: xem được theo nhịp keyframe, viewer khỏe ≥ 95 % FPS | viewer yếu trung vị 4 fps (1–11), không vỡ hình; viewer khỏe 30 fps ở 100 % số giây | đạt |
| LS-AC3 | relay đọc trộm, dò RoomID, S_Pub giả, chèn hoặc sửa gói, trùng nonce | mọi ca bị chặn (mục 3) | đạt |
| LS-AC4 | vào muộn thấy hình < 500 ms; đổi nguồn không ngắt viewer | Go: 94 ms; EC2: khung đầu p95 24–188 ms ở 50–200 viewer (mục 1); trình duyệt: vẽ sau 79–83 ms (bộ giải mã đã làm nóng); đổi canvas ↔ webcam không ngắt viewer (mục 5). Qua Sydney: vẽ khung đầu 186–187 ms sau khi vào phòng xong, nhưng riêng bước vào phòng mất khoảng 810 ms (mục 6) | đạt (trên một máy) |
| LS-AC5 | đứt mạng 5 s xem tiếp; kick + rekey + đổi mã; END_LIVE < 2 s | mục 4 | đạt |
| LS-AC6 | toàn bộ test cũ PASS | `go test -count=1 ./...`: 26 gói `ok` trên laptop (WSL2), kể cả webui; truyền tệp 20 MiB qua relay đã triển khai khớp hash (mục 6) | đạt |

## 1. LS-AC0: tải relay

**Cách đo** (`benchmark/livebench/ac0.sh`):

- relay chạy trên CPU 0; streamer và mọi viewer chạy trong một tiến trình `livebench load` trên CPU 1, qua loopback;
- viewer chọn cố định tầng 720p: 2 Mbit/s, 30 fps, 1 keyframe/s, cộng audio 24 kbit/s;
- mỗi lượt khởi động 10 s rồi đo 60 s; 3 lượt cho mỗi ô;
- CPU và RSS của relay lấy từ `/proc` mỗi giây, trong đúng cửa sổ đo;
- gói/s và Mbit/s là tổng mà các viewer nhận được (QUIC `PacketsReceived`, `BytesReceived`);
- độ trễ tính từ lúc streamer niêm phong khung tới lúc khung ra khỏi jitter buffer của viewer, cùng đồng hồ máy.

Ô có 3 lượt ghi trung vị, kèm [min–max] trong tệp `summary.md`.

### Lượt 1: mọi viewer đều kiểm chữ ký và giải mã

`benchmark/results/livestream/ac0-20261216T182138Z/`

| Viewer | GSO | CPU relay (% một CPU) | RSS relay (MiB) | Gói/s tới viewer | Mbit/s tới viewer | Tỉ lệ khung nhận, viewer kém nhất | Trễ p50 / p95 (ms) | Khung đầu p95 (ms) |
|---|---|---|---|---|---|---|---|---|
| 50 | tắt | 23 | 29 | 15.877 | 108 | 1,000 | 8,4 / 13,5 | 30 |
| 50 | bật | 21 | 34 | 15.968 | 108 | 1,000 | 8,0 / 12,7 | 29 |
| 100 | tắt | 41 | 45 | 30.225 | 216 | 0,999 | 16,3 / 28,2 | 352 |
| 100 | bật | 38 | 58 | 30.312 | 216 | 1,000 | 16,8 / 28,9 | 303 |
| 200 | tắt | (45) | (115) | (34.627) | (261) | (0,678) | (317 / 713) | (1.441) |
| 200 | bật | (40) | (131) | (35.550) | (277) | (0,667) | (316 / 728) | (1.985) |

- **50 và 100 viewer:** relay phục vụ đủ. Ở mọi lượt, viewer kém nhất nhận ≥ 99,3 % số khung; trung vị của 3 lượt ≥ 99,9 %.
- **GSO:** bật GSO giảm CPU của relay 2–3 điểm phần trăm (khoảng 7–9 %), nhưng RSS tăng (34 so với 29 MiB, 58 so với 45 MiB). Với 3 lượt mỗi ô, khoảng [min–max] của CPU hai chế độ không chồng nhau ở 100 viewer (38 so với 40–41), nhưng 3 lượt không đủ để tính khoảng tin cậy. Vì vậy đây chỉ là xu hướng, không phải kết luận "khác biệt".
- **Hàng 200 viewer (trong ngoặc) không đo được relay.** Streamer chạy cùng CPU với 200 viewer chỉ phát được 1.272–1.479 trên 1.800 khung mỗi 60 s (`published_in_window` trong `n200-*.json`), trong khi relay chỉ dùng 40–45 % một CPU. Tức là máy tạo tải hết CPU trước relay.

### Lượt 2: 10 viewer đầy đủ, còn lại là viewer nhẹ

Viewer nhẹ vẫn bắt tay, chạy PAKE và nhận đủ dữ liệu QUIC, nhưng không kiểm chữ ký và không giải AES-GCM. Chế độ này chỉ có trong bản build `-tags livebench`. Relay không phân biệt được hai loại viewer, nên phần việc của nó giữ nguyên. Độ trễ chỉ đo trên 10 viewer đầy đủ.

`benchmark/results/livestream/ac0-20261216T185741Z/` (commit `fbc6baeb`, `FULL=10 bash benchmark/livebench/ac0.sh 3`; 18/18 lượt exit 0)

| Viewer | GSO | CPU relay (% một CPU) | RSS relay (MiB) | Gói/s tới viewer | Mbit/s tới viewer | Tỉ lệ khung nhận, viewer kém nhất | Trễ p50 / p95 (ms) | Khung đầu p95 (ms) |
|---|---|---|---|---|---|---|---|---|
| 50 | tắt | 22 | 29 | 16.340 | 108 | 1,000 | 5,5 / 9,9 | 24 |
| 50 | bật | 20 | 34 | 16.369 | 108 | 1,000 | 5,5 / 9,5 | 24 |
| 100 | tắt | 38 | 44 | 31.090 | 216 | 1,000 | 10,0 / 18,7 | 31 |
| 100 | bật | 35 | 53 | 31.452 | 216 | 1,000 | 9,9 / 17,9 | 31 |
| 200 | tắt | 71 | 74 | 60.304 | 432 | 1,000 | 16,8 / 37,6 | 169 |
| 200 | bật | 65 | 91 | 60.786 | 432 | 0,999 | 17,0 / 35,6 | 188 |

- **200 viewer giờ đo được relay.** Streamer phát đủ 1.800 khung mỗi 60 s. Relay chuyển 432 Mbit/s, khoảng 60.000 gói/s, bằng 65–71 % của **một** luồng CPU. Viewer kém nhất nhận ≥ 99,9 % số khung, trễ p95 dưới 38 ms.
- CPU của relay tăng gần tuyến tính theo số viewer: khoảng 0,33–0,36 % một luồng CPU cho mỗi viewer 2 Mbit/s.
- **GSO:** ở cả ba mức, ô "bật" dùng ít CPU hơn ô "tắt" (20 so với 22, 35 so với 38, 65 so với 71); khoảng [min–max] không chồng nhau ở 100 và 200 viewer. Ngược lại, RSS cao hơn (91 so với 74 MiB ở 200 viewer). Với 3 lượt mỗi ô, đây là xu hướng nhất quán, chưa phải kết luận thống kê "khác biệt".
- **Khung đầu p95** tăng theo số viewer (24 → 188 ms), vì 200 viewer vào phòng với nhịp 25 lần/s trong lúc luồng đang chạy. Vẫn dưới 500 ms.

### Ước lượng định cỡ

Đây là ngoại suy, không phải số đo. Theo hệ số trên, 1.000 viewer × 2,1 Mbit/s (≈ 2,2 Gbit/s) cần khoảng 3,3–3,6 luồng CPU chỉ riêng relay.

Phép đo qua loopback không kiểm giới hạn băng thông của card mạng hay của loại máy cloud. Ở quy mô đó, băng thông ra và chi phí lưu lượng ra Internet thường là giới hạn trước CPU. Bảng 1.000 viewer của đặc tả (16+ vCPU, NIC 10 Gbit/s) vì vậy vẫn là điểm phải đo lại trên máy thật.

Trên máy 2 vCPU đang dùng, đã đo được: 200 viewer 720p với một luồng CPU cho relay.

## 2. LS-AC2: viewer mạng yếu và simulcast

`benchmark/results/livestream/ac2-20261216T185036Z/` (commit `fbc6baeb`).

**Bố trí:**

- streamer phát simulcast: 720p 2 Mbit/s 30 fps và 360p 300 kbit/s 24 fps, cùng group keyframe;
- 3 viewer khỏe ở namespace của streamer, tự chọn tầng;
- 1 viewer yếu sau chặng relay → viewer bị bóp bằng netem, bộ đệm cổ chai khoảng 300 ms (18 gói ở 600 kbit/s, 10 gói ở 200 kbit/s);
- đo 100 s, bỏ 10 s đầu.

| Ca | Viewer | Thời gian ở 360p | Hạ tầng lần đầu sau | Trung vị FPS | Số giây đạt FPS mục tiêu | Trễ p50 trung vị |
|---|---|---|---|---|---|---|
| a: 600 kbit/s, 2 % mất | yếu | 96 % | 5 s | 24,0 | 90 % (≥ 22,8 fps ở 360p) | 36 ms |
| a | 3 khỏe | 0 % | – | 30,0 | 100 % (≥ 28,5 fps) | 12 ms |
| b: 200 kbit/s, 5 % mất | yếu | 100 % | 6 s | 4,0 (1–11) | 0 % | 866 ms |
| b | 3 khỏe | 0 % | – | 30,0 | 100 % | 12 ms |

**Thử nâng tầng có lùi dần (ca a).** Viewer yếu thử lên 720p ở giây 18, 41 và 84 sau khi vào phòng, cách nhau 23 s rồi 43 s. Mỗi lần thử, FPS tụt khoảng 2 s (17 → 3 → 4 fps) rồi relay hạ lại. Nếu nâng cố định sau 10 s như đặc tả v5.0, kiểu tụt này lặp lại khoảng 13 s một lần.

**Ca b:** tầng 360p (300 kbit/s) lớn hơn đường truyền 200 kbit/s. Relay bỏ phần đuôi các group gãy, nên viewer chỉ nhận keyframe và vài P-frame theo sau, trung bình khoảng 4 hình/s. Mọi khung được giao đều giải mã được, vì jitter buffer không bao giờ giao P-frame của một group đã thiếu khung. Relay không bao giờ nâng tầng cho viewer này, vì chính tầng 360p cũng đang rớt khung.

## 3. LS-AC3: bảo mật

Các test nằm trong `src/livestream/media_test.go` và `live_test.go`, chạy bằng `go test -race`.

| Ca | Test | Kết quả |
|---|---|---|
| (1) Relay đọc trộm | `TestLiveMaliciousRelay`: relay thử tìm nội dung khung rõ trong mọi gói nó chuyển | không thấy |
| (2) Dò RoomID | `TestLiveUnknownRoom`: mã mời ngẫu nhiên | bị từ chối, mã 4 "no such live room" |
| (3) S_Pub giả | `TestLiveFakeStreamerPinFails`: mã mời mang pin của khóa khác | viewer ngắt, mã 2 |
| (3b) Sai mật khẩu PAKE | `TestLiveWrongPasswordFails`: đúng 2 từ phòng, sai 4 từ mật khẩu | viewer ngắt, mã 2 |
| (4) Sửa gói trên đường | `TestLiveMaliciousRelay`: relay lật 1 bit ở 1/7 số gói | mọi gói bị sửa đều bị viewer từ chối (`Rejected > 0`); không khung hỏng nào tới ứng dụng |
| (4) Sửa từng byte | `TestVideoRoundTripAndTamper`, `TestAudioRoundTripAndLimits`, `TestChatRoundTripAndForgery` | lật bất kỳ byte nào của gói video, audio, chat đều bị từ chối |
| (4) Chèn khung giả | `TestVideoSignedByAnotherKey`, `TestVideoNonceMustMatchHeader` | chữ ký khác khóa: từ chối; nonce lệch header dù chữ ký đúng: từ chối |
| (4) Chat giả | `TestChatRoundTripAndForgery` | vé tự ký và vé mượn của viewer khác đều bị từ chối; phát lại bị từ chối |
| (5) Trùng nonce | `TestNoncesNeverRepeatAcrossTracks`: 3 track × 2.000 gói | không cặp (khóa, nonce) nào lặp |
| Bản tin điều khiển | `TestControlSignatureAndReplay`, `TestWrapSecretsBinding` | chữ ký gắn với op và body; `msg_seq` lùi hoặc lặp bị từ chối; giải bọc khóa thất bại khi sai PAKE, sai viewer, sai epoch hoặc sai khóa viewer |

## 4. LS-AC5: vòng đời phiên

`benchmark/results/livestream/ac5-20261216T185424Z/` (commit `fbc6baeb`). Streamer phát ở namespace của streamer; 2 viewer ở namespace bên kia relay. Đứt mạng = netem `loss 100%` trên cả hai chiều của chặng streamer ↔ relay.

| Ca | Kết quả |
|---|---|
| Đứt 5 s | kết nối QUIC sống sót, không có `resume_room`; viewer không bị ngắt; 9 giây không có khung (5 s đứt cộng ≤ 4 s); có khung lại ≤ 5,3 s sau khi nối; 10 s cuối 30 fps |
| Đứt 12 s | streamer báo `reconnecting` ở giây 10 (QUIC idle timeout 10 s), `resume_room` thành công ở giây 13,1, tức 1,1 s sau khi mạng có lại; viewer có khung lại ≤ 1,3 s sau khi nối; không viewer nào bị ngắt |
| Kick | viewer bị kick bị ngắt sau 0,27 s, mã 1 "kicked by the streamer" |
| Vào lại bằng mã cũ, từ địa chỉ khác | bị từ chối: "no such live room (code 4)" |
| Viewer mới bằng mã mới | vào được (exit 0) |
| Viewer ở lại sau rekey | trung vị 30 fps, 0 gói bị từ chối |
| END_LIVE | streamer đóng sau 0,31 s; viewer ở lại bị đóng sau ≤ 1,07 s (`livebench view` kiểm trạng thái mỗi giây, nên đây là chặn trên) |

**Phát hiện: đứt ngắn hồi phục chậm hơn đứt dài.** Đứt 5 s, hình chỉ về sau ≤ 5,3 s, trong khi đứt 12 s thì về sau ≤ 1,3 s.

Cách giải thích hợp lý nhất (chưa kiểm bằng qlog): khi đứt 5 s, kết nối cũ vẫn sống. Bộ hẹn giờ PTO của QUIC đã lùi theo hàm mũ suốt lúc đứt (RFC 9002 §6.2.1), nên gói đầu tiên đi lại phải chờ tới lần PTO kế tiếp. Sau đó viewer còn phải chờ keyframe mới. Khi đứt 12 s, streamer mở kết nối mới nên không mang theo bộ hẹn giờ đã lùi.

Hướng cải thiện (chưa làm): streamer coi hàng đợi upload đứng yên quá khoảng 2 s là mất kết nối và chủ động `resume_room`.

## 5. LS-AC1 và LS-AC4 trong trình duyệt

`benchmark/results/livestream/ui-20261216T191134Z/` (README trong thư mục ghi lệnh và điều kiện).

**Bố trí:**

- trên laptop có relay `croc relay`, streamer `croc live` (Studio trong Edge headless, camera ảo bằng canvas, simulcast) và 2 viewer `croc live --code …` (Player trong Edge headless);
- viewer 1 bật âm thanh từ đầu; viewer 2 vào sau 30 s, không bật âm thanh;
- mọi thành phần trên cùng một máy, nên không có trễ mạng.

| Lượt | Viewer, đồng hồ | Khung vẽ | \|delta\| ≤ 30 ms (trên khung vẽ) | Tính cả khung bị bỏ |
|---|---|---|---|---|
| A | viewer 1, AudioClock | 2.059 | 100 % | 100 % |
| A | viewer 1, LocalSteadyClock (sau khi tắt mic) | 375 | 99,5 % | 99,5 % |
| A | viewer 2, LocalSteadyClock (chưa bật loa) | 1.545 | 99,8 % | 98,6 % |
| B | viewer 1, AudioClock | 1.794 | 99,9 % | 99,9 % |
| B | viewer 1, LocalSteadyClock | 358 | 99,7 % | 99,4 % |
| B | viewer 2, LocalSteadyClock | 1.278 | 99,9 % | 99,5 % |

- **LS-AC1:** ≥ 95 % ở mọi dòng.
- **LS-AC4 (vào sau 30 s):** khung đầu tiên từ GOP cache tới tiến trình Go sau 34–36 ms và được vẽ sau **79–83 ms** kể từ lúc vào phòng.
  - Điều kiện: trước khi vào phòng, Player làm nóng bộ giải mã H.264, mất 1,8–2,1 s. Tính từ lúc mở trang thì khoảng 2 s.
  - Chưa có bước làm nóng, lần giải mã đầu tốn khoảng 600 ms.
- **Đổi nguồn nóng:**
  - Lượt A (webcam giả → canvas → webcam → canvas): viewer không bị ngắt, hình liên tục.
  - Lượt B: webcam giả của Edge headless báo `Requested device not found` khi mở lại giữa phiên, hình đứng 14 s rồi chạy lại khi về canvas; viewer vẫn giữ kết nối.
  - Tệp MP4 và màn hình giả của trình duyệt thử sau, ngày 18/12, cùng với webcam giả (`benchmark/results/demo-rehearsal-20261218/`). Camera thật và màn hình thật vẫn chưa thử.

## 6. Đo qua Internet với relay đã triển khai

`benchmark/results/livestream/inet-20261216T192312Z/`, `ui-inet-20261217T011542Z/` và `deploy-20261216T192219Z/`.

**Triển khai:** relay trên EC2 ap-southeast-2 chạy bản build từ commit `ec773ab0`, cùng tệp unit `croc-quic.service`, cùng cổng UDP 9009, cùng chứng chỉ. Bản cũ được giữ ở `/usr/bin/croc.pre-live`, SHA-256 `53e5fc6e…`, chính là binary đã đo trong chiến dịch E1–E8.

**Truyền tệp qua relay mới:** gửi 20 MiB từ laptop tới chính laptop qua relay ở Sydney, SHA-256 hai đầu khớp, exit 0.

**Livestream:**

- streamer và 3 viewer (`livebench`, viewer đầy đủ) chạy trên laptop ở Việt Nam, đi qua relay ở Sydney; simulcast bật; đo 54 s, bỏ 10 s đầu;
- RTT mỗi chặng khoảng 141 ms; jitter window tự giãn lên khoảng 200 ms;
- cả 3 viewer: trung vị 30 fps (thấp nhất 29), tầng 720p, **0 khung bị bỏ**, **0 gói bị từ chối**;
- trễ từ lúc niêm phong khung tới lúc ra khỏi jitter buffer: p50 148–150 ms, p95 157–161 ms. Con số này xấp xỉ một RTT (nửa RTT lên Sydney, nửa RTT về), nghĩa là relay và hai đầu cộng thêm dưới 10 ms;
- đây là điều kiện "RTT 120 ms vẫn không drop nhầm" của LS-AC1, đo ở tầng Go.

**Trình duyệt qua relay ở Sydney** (`ui-inet-20261217T011542Z/`, 17/12 01:15Z):

- kịch bản như mục 5 (Studio, viewer 1 bật tiếng từ đầu, viewer 2 vào sau 30 s), nhưng dùng relay đã triển khai thay cho relay trên laptop (`REMOTE_RELAY` trong `run_ui.sh`); RTT mỗi chặng khoảng 144 ms;
- streamer và viewer cùng ở laptop nên dùng chung đồng hồ, vì vậy **độ trễ từ lúc Studio đọc khung tới lúc Player vẽ** là phép đo trực tiếp:
  - LocalSteadyClock: trung vị 171 ms ở cả hai viewer, P95 190 ms (viewer 2, 41 giây);
  - AudioClock (hình chờ tiếng): trung vị 251,5 ms, P95 287 ms (viewer 1, 58 giây);
  - giá trị lớn nhất là 341 và 376 ms, đều ở giây đầu tiên sau khi vào phòng.
- Đây cũng là kiểm chứng cho phép cộng trước đây: 19 ms và 95,5 ms phần trình duyệt (mục 5) cộng 148 ms qua Sydney, ước lượng khoảng 170 ms và 245 ms. Đo thật được 171 ms và 251,5 ms. Cả hai đều dưới 350 ms của đặc tả;
- LS-AC1 qua Internet: 98,9–99,5 % khung vẽ có |delta| ≤ 30 ms;
- vào phòng qua Sydney mất khoảng 810 ms, tức gần 5,6 RTT, gồm bắt tay QUIC, bắt tay với relay và PAKE với streamer qua relay. Sau đó khung đầu tiên từ GOP cache được vẽ sau 186–187 ms;
- 0 khung bị bỏ ở phía Go, 0 gói bị từ chối, 0 lỗi giải mã;
- Studio đổi sang webcam giả ở giây 55 không có hình trong 14 s, vì Edge headless không mở được thiết bị giả, giống lượt B ở mục 5. Viewer vẫn giữ kết nối và hình chạy lại ngay khi về canvas.

## 7. LS-AC6: tương thích truyền tệp

- `go test -count=1 ./...` trên laptop (WSL2 Ubuntu, Go 1.27.5): 25 gói `ok`, exit 0 (16/12 18:15–18:17Z). Sau khi thêm Web UI, chạy lại được 26 gói `ok` (thêm `src/livestream/webui`); `-race` cho `livestream`, `webui`, `cli` đều xanh.
- Relay bật live (mặc định) dùng `LiveRelayConfig` cho mọi kết nối, nhận thêm datagram và uni stream. Client truyền tệp không dùng hai thứ này. `--no-live` đưa relay về đúng cấu hình cũ.
- `ClientConfig()` và `RelayConfig()` không đổi. Test cũ kiểm `MaxIncomingUniStreams < 0` vẫn qua.

## 8. Sau đợt tối ưu tốc độ (17/12)

Các thay đổi 9–12 trong [`../speed-1712.md`](../speed-1712.md). Dữ liệu ở `benchmark/results/livestream/`.

| Chỉ số | Bản đầu | Bản cuối |
|---|---|---|
| Qua Sydney: mở trang Player tới khi thấy hình, viewer 1 / viewer 2 | 3,30 / 3,53 s | 0,80 / 0,97 s |
| Qua Sydney: thời gian vào phòng, viewer 1 / viewer 2 | 766 / 743 ms | 1.254 / 612 ms |
| Một máy: mở trang tới khi thấy hình | 2,70 s (2,03–3,59) | 0,64 s (0,23–0,99) |
| Đứt mạng 5 s: có hình lại sau khi mạng nối | ≤ 5,3 s | ≤ 1,3 s |
| Đứt mạng 12 s: có hình lại sau khi mạng nối | ≤ 1,3 s | ≤ 1,3 s |
| Viewer 600 kbit/s, mất gói 2 %: FPS trung vị | 24 | 24 |
| Viewer 200 kbit/s, mất gói 5 %: FPS trung vị | 4 | 6 |
| Viewer khỏe trong các ca trên: FPS trung vị | 30 | 30 |

- Qua Sydney, bản đầu đo một lượt buổi sáng ở RTT khoảng 143 ms (`ui-inet-opt-20261217/`); bản cuối là trung vị hai lượt buổi tối ở RTT khoảng 190 ms (`ui-join-20261217/`). Các dòng lab: một lượt mỗi ca (`ac5-20261217T154739Z/`, `ac2-20261217T154350Z/`).
- **Giao thức, không trình duyệt:** 16 lượt vào phòng qua Sydney, streamer và viewer cùng ở xa relay: vào phòng trung vị 0,62 s (0,58–0,88), có hình sau 0,68 s. Đó là hơn ba vòng client–relay một chút: hai vòng của viewer và một vòng của streamer.
- **So xen kẽ trong cùng điều kiện mạng** với bản chưa có thay đổi 11, hai lượt mỗi bản: viewer 2 vào phòng sau 0,61 s thay vì 0,90–0,93 s; từ lúc mở trang tới khi thấy hình 0,87 s thay vì 1,02 s (trung vị bốn lượt xem).
- **Chưa giải thích được:** trong trình duyệt, viewer đầu tiên vào phòng sau khoảng 1,25 s, chậm hơn 0,94 s của bản trước. Đo thẳng giao thức không thấy lượt đầu chậm hơn các lượt sau.
- **LS-AC5 chạy lại** (`ac5-20261217T154739Z/`): đứt 5 s và 12 s đều có khung lại sau ≤ 1,3 s, 30 fps, không ai bị ngắt. Kick sau 0,27 s; mã cũ bị từ chối (code 4), mã mới vào được; kết thúc live: viewer đóng sau 1,06 s, streamer sau 0,31 s.
- **LS-AC2 chạy lại** (`ac2-20261217T154350Z/`): viewer 600 kbit/s xuống 360p sau 5 s, 24 fps; viewer 200 kbit/s được 6 fps, trễ 770 ms; viewer khỏe giữ 30 fps, 100 % khung.
- **Chức năng qua Sydney:** phát, xem, chat hai chiều, đổi tầng 360p/720p/Auto, đổi mã, kick, kết thúc đều đạt; 0 gói bị từ chối.
