# Tối ưu tốc độ (17/12/2026)

Tài liệu này mô tả mọi thay đổi về tốc độ sau chiến dịch E1–E8, số đo của từng thay đổi, và các hướng đã thử rồi bỏ. Quy tắc: thay đổi nào không có số đo trước và sau trong cùng lab thì không giữ.

Ba bản được nhắc tới:

- **bản đầu** (`quic-first`): binary của E1–E8, SHA-256 `53e5fc6e301b`;
- **bản giữa** (`quic-prev`): commit `2a783737`, có các thay đổi 1, 4, 9, 10 và 12;
- **bản cuối** (`quic`): commit `d759773e`, SHA-256 `0f98c8f32dba`, có mọi thay đổi về truyền tệp. Bản giao thêm thay đổi 11; OPT10 so hai bản này khi truyền tệp.

`baseline` là croc v11.7.2.

## Thay đổi

| # | Thay đổi | Chỗ còn chậm trước đó | Mã |
|---|---|---|---|
| 1 | Một kết nối QUIC giả lập 4 luồng Reno: mất gói thì cửa sổ nhân 0,925 thay vì 0,7, mỗi RTT tăng 4 gói thay vì 1. Livestream giữ 1 luồng | 4 stream chung một cửa sổ, croc v11 có 4 cửa sổ (E5) | `Config.CongestionFlows` trong `third_party/quic-go`, `src/quictransport/params.go` |
| 2 | Không giảm cửa sổ vì mất gói ngẫu nhiên: gói mất khi RTT không tăng, và tỉ lệ mất không quá 10 % | Reno coi mọi gói mất là tắc nghẽn | `Config.TolerateRandomLoss`, `internal/congestion/loss_gate.go` |
| 3 | Cửa sổ đầu = 10 Mbit/s × RTT, từ 32 tới 256 gói | 32 gói mỗi vòng trên đường 145 ms chỉ là 2,3 Mbit/s | `internal/congestion/initial_window.go` |
| 4 | Vào relay trực tiếp qua TLS: mật khẩu relay và tên room đi trong khung đầu tiên | Thêm 1 RTT của chặng client–relay để chạy PAKE với relay | `src/tcp/direct.go` |
| 5 | Gối đầu các bước bắt tay: gọi relay trong lúc người dùng gõ mã, mở stream dữ liệu trong lúc PAKE còn chạy, gửi kèm bước 1 của PAKE hậu lượng tử | Bước sau chờ bước trước dù không cần kết quả của nó | `src/croc/relay_ahead.go`, `src/croc/pq.go` |
| 6 | Đường ống `croc-quic-pipeline-1`: gửi ngay tối đa 8 MiB đầu tiên, xin trước tối đa 32 MiB hoặc 64 đơn vị (một đơn vị là một tệp lớn hoặc một gói tệp nhỏ, như croc) | Mỗi đơn vị chờ hai tới ba RTT | `src/croc/pipeline*.go`, [`design/protocol.md`](design/protocol.md) §4.2 |
| 7 | UDP_GRO khi nhận, lô GSO 45 gói, tối đa 128 gói mỗi vòng lặp, hàng đợi nhận 2.048 gói | Mỗi gói UDP đi riêng qua kernel; hàng đợi 256 gói tràn ở 1 Gbit/s | `internal/udp`, `internal/protocol`, `connection.go` trong `third_party/quic-go` |
| 8 | Nén DEFLATE mức 1, tìm cả đoạn lặp; định dạng không đổi | croc chỉ mã hóa Huffman | `src/compress/compress.go` |
| 9 | Viewer vào phòng và nhận các khung đầu trong lúc Player làm nóng bộ giải mã; bridge giữ khung tới `player_ready` | Player làm nóng xong mới vào phòng | `src/livestream/webui/bridge.go` |
| 10 | Player làm nóng bằng một keyframe đen 720p nhúng sẵn (3.646 byte) | Làm nóng 1,8–2,3 s, phần lớn để khởi động bộ mã hóa H.264 | `live.js` (`WARMUP_KEYFRAME`) |
| 11 | Viewer vào phòng trong hai vòng client–relay (thêm một vòng của streamer nếu streamer cũng ở xa): `join_early` đi cùng yêu cầu vào relay, relay phát media cùng lúc chuyển `join_welcome`. Streamer gửi `create_room` cùng yêu cầu vào relay | Bốn vòng nối tiếp nhau, năm vòng với relay còn chạy PAKE | `src/livestream/viewer.go`, `subscriber.go`, [`livestream/spec.md`](livestream/spec.md) mục 3 |
| 12 | Streamer bỏ kết nối sau 3 s không nghe gì từ relay và nối lại phòng | Đứt 5 s: ≤ 5,3 s mới có hình lại | `src/livestream/host.go`, `params.go` |

Chi tiết và lý do chọn hằng số của thay đổi 1–3 và 7: [`design/quic-params.md`](design/quic-params.md) §2 và `third_party/quic-go/CROC-QUIC-PATCH.md`.

### Tương thích

- Relay mới nhận client cũ, và client mới dùng được relay cũ. Relay cũ đóng luồng khi không hiểu khung đầu tiên; client khi đó mở kết nối mới và chạy PAKE (`ErrDirectAdmissionUnsupported`).
- Đường ống chỉ bật khi cả hai client công bố feature. 54 tổ hợp phiên bản (bản đầu, giữa, cuối ở ba vai, hai thứ tự vào phòng) đều truyền đúng tệp.
- Biến môi trường chỉ dùng cho thí nghiệm: `CROC_CONGESTION_FLOWS=1`, `CROC_LOSS_GATE=0`, `CROC_LEGACY_RELAY_HANDSHAKE=1`, `CROC_NO_PIPELINE=1`, `QUIC_GO_DISABLE_GRO=true`.

### An toàn của các bước gửi sớm

- **Đoán mã:** hai lời chào đầu tiên (SPAKE2 và bước 1 của PQ) độc lập, đều che mật khẩu, và chỉ một nhánh đi tiếp. Mỗi lượt chạy vẫn chỉ cho kẻ tấn công một lần đoán.
- **Relay sửa khung gửi sớm:** bản ghi bắt tay lệch, phiên hỏng, không tệp nào được ghi.
- **Dữ liệu gửi sớm:** chỉ đi sau khi PAKE xong, nằm trong bộ đệm QUIC của receiver, và không chạm đĩa trước khi người dùng đồng ý. Từ chối thì phí tối đa 8 MiB băng thông.
- **Gọi relay sẵn:** relay thấy IP của client và một kết nối rảnh trước khi người dùng nhập mã. Mỗi client vẫn có đúng một kết nối.

## Cách đo

- **Truyền tệp:** lab và harness của E1–E8 (`benchmark/harness/bench.py`), mỗi ô 10 lượt đo sau 2 lượt khởi động; riêng OPT3, OPT6 và OPT8 ít lượt hơn, ghi ở từng mục, thứ tự xáo ngẫu nhiên, mọi bản trong cùng một batch. Cấu hình ở `benchmark/configs/OPT*.json`.
- **Thời gian tổng** tính từ lúc bên vào sau bắt đầu quay số tới lúc receiver kiểm xong tệp.
- **Livestream:** `ac5.sh` (đứt mạng) và `ac2.sh` (viewer yếu) trên lab; Studio và Player trong Edge (`run_ui.sh`, `analyze_ui.py`).
- **OPT1 bị loại.** Thí nghiệm mất gói của đợt hai, cùng E3 và E5 bản 14/12, chạy khi netem còn bỏ gói theo khối. Chúng được thay bằng OPT5 và bằng E3, E5 đo lại (`benchmark/results/invalid/README.md`).

## Kết quả truyền tệp

Trung vị, ms. Hai cột cuối là thay đổi của thời gian tổng, số âm là bản cuối nhanh hơn; `≈` là không phân biệt được. Bảng đầy đủ với CI95 ở `benchmark/results/processed/<EXP>/summary.md`.

### Tệp nhỏ (OPT4: 624 lượt, 520 lượt đo, 0 lượt hỏng)

| Tệp, RTT | croc TCP | bản đầu | bản cuối | so với bản đầu | so với croc TCP |
|---|---:|---:|---:|---:|---:|
| 64 KiB, RTT 20 ms | 241 | 190 | 77 | −59,7 % | −68,2 % |
| 64 KiB, RTT 100 ms | 1.085 | 838 | 316 | −62,3 % | −70,9 % |
| 64 KiB, RTT 300 ms | 2.883 | 2.451 | 788 | −67,8 % | −72,7 % |
| 1 MiB, RTT 20 ms | 322 | 276 | 164 | −40,5 % | −48,9 % |
| 1 MiB, RTT 100 ms | 1.301 | 1.019 | 484 | −52,5 % | −62,8 % |
| 1 MiB, RTT 300 ms | 3.358 | 2.971 | 1.163 | −60,9 % | −65,4 % |
| 10 MiB, RTT 20 ms | 1.114 | 1.073 | 956 | −10,9 % | −14,2 % |
| 10 MiB, RTT 100 ms | 2.285 | 1.815 | 1.279 | −29,5 % | −44,0 % |
| 10 MiB, RTT 300 ms | 4.874 | 3.871 | 2.050 | −47,0 % | −57,9 % |

Khi sender đã chờ sẵn trong room:

| Tệp, RTT | croc TCP | bản đầu | bản cuối | so với bản đầu | so với croc TCP |
|---|---:|---:|---:|---:|---:|
| 64 KiB, RTT 100 ms | 1.134 | 886 | 316 | −64,3 % | −72,1 % |
| 64 KiB, RTT 300 ms | 3.335 | 2.598 | 789 | −69,6 % | −76,4 % |
| 1 MiB, RTT 100 ms | 1.351 | 1.066 | 483 | −54,7 % | −64,2 % |
| 1 MiB, RTT 300 ms | 3.811 | 3.119 | 1.162 | −62,8 % | −69,5 % |

Thiết lập phiên (croc TCP, bản đầu, bản cuối): 134, 93 và 53 ms ở RTT 20 ms; 576, 374 và 215 ms ở RTT 100 ms; 1.375, 1.074 và 614 ms ở RTT 300 ms.

### Mất gói (OPT5: 288 lượt, 240 lượt đo, 0 lượt hỏng; OPT8: 56 lượt, 44 lượt đo, 0 lượt hỏng)

Tệp 20 MiB. Cột goodput theo thứ tự croc TCP / bản đầu / bản cuối, Mbit/s. Dòng không ghi RTT đo ở RTT 20 ms.

| Mất gói | croc TCP | bản đầu | bản cuối | goodput | so với bản đầu | so với croc TCP |
|---|---:|---:|---:|---:|---:|---:|
| 0,5% | 3.400 | 6.425 | 1.839 | 53,0 / 26,9 / 94,7 | −71,4 % | −45,9 % |
| 1% | 5.059 | 9.093 | 1.838 | 34,9 / 18,8 / 94,7 | −79,8 % | −63,7 % |
| 2% | 7.379 | 13.820 | 1.846 | 23,5 / 12,3 / 94,3 | −86,6 % | −75,0 % |
| 5% | 13.520 | 23.443 | 1.847 | 12,6 / 7,2 / 94,3 | −92,1 % | −86,3 % |
| 0%, RTT 100 ms | 3.254 | 2.697 | 2.161 | 75,6 / 87,8 / 88,6 | −19,9 % | −33,6 % |
| 1%, RTT 100 ms | 19.865 | 45.641 | 2.201 | 9,0 / 3,7 / 86,8 | −95,2 % | −88,9 % |
| 0%, RTT 290 ms | 5.832 | 4.652 | 2.888 | 52,7 / 69,0 / 78,2 | −37,9 % | −50,5 % |
| 1%, RTT 290 ms | 56.528 | 124.855 | 3.021 | 3,1 / 1,4 / 73,6 | −97,6 % | −94,7 % |

- OPT8 dừng sớm ở 56/72 lượt để kịp hạn: 5–9 lượt đo mỗi ô thay vì 10.
- CPU-giây/GiB ở mất gói 1 %, RTT 20 ms: 23,4 (croc TCP), 89,8 (bản đầu), 72,2 (bản cuối).
- netem bỏ gói ngẫu nhiên và độc lập, đúng loại mất gói mà thay đổi 2 nhắm tới. Mất gói theo cụm trên mạng thật chưa đo.

### Nhiều tệp (OPT6: 42 lượt, 36 lượt đo)

| Bộ tệp | croc TCP | bản đầu | bản cuối | so với bản đầu | so với croc TCP |
|---|---:|---:|---:|---:|---:|
| 200 × 4 KiB, RTT 20 ms | 415 | 365 | 152 | −58,4 % | −63,4 % |
| 100 × 100 KiB, RTT 100 ms | 2.445 | 1.959 | 1.263 | −35,6 % | −48,4 % |

6 lượt đo mỗi ô sau 1 lượt khởi động. Trên Windows, 1.000 tệp 100 KB qua loopback: 5,49 s còn 2,43 s so với bản giữa (`benchmark/results/explore/windows-1000files-20261217/`).

### CPU ở mạng nhanh (OPT7: 36 lượt, 30 lượt đo, 0 lượt hỏng)

512 MiB, 1 Gbit/s, RTT 1 ms, bật GSO. Goodput 955, 952 và 949 Mbit/s, không phân biệt được. CPU-giây/GiB:

| | sender | relay | receiver | tổng | CPU máy bận |
|---|---:|---:|---:|---:|---:|
| croc TCP | 1,07 | 0,14 | 1,69 | 2,90 | 16 % |
| bản đầu | 4,66 | 6,97 | 6,19 | 17,79 | 94 % |
| bản cuối | 3,82 | 5,57 | 4,47 | 13,88 | 78 % |

CPU giảm 22 % so với bản đầu, và vẫn gấp 4,8 lần croc TCP.

### Chia băng thông với 4 luồng TCP (OPT3: 30 lượt, 0 lượt hỏng)

Nút cổ chai 100 Mbit/s, RTT 20 ms, không đặt mất gói ngẫu nhiên; trung vị (khoảng) của 5 lượt.

| Hàng đợi | croc TCP | bản đầu | bản cuối |
|---|---:|---:|---:|
| 125 gói (15 ms) | 39 % (38–52) | 50 % (45–50) | 85 % (78–89) |
| 375 gói (45 ms) | 38 % (29–39) | 34 % (27–37) | 76 % (71–82) |

Đây là cái giá lớn nhất của bản cuối: nó chiếm gấp đôi croc TCP, và bốn luồng kia chỉ còn 15–23 Mbit/s. Chia đều theo luồng là 50 %.

Đợt thăm dò `benchmark/results/explore/coexist-gate-20261217/` (20 lượt, bản giao) tìm nguyên nhân. Tắt thay đổi 2 thì phần chiếm là 75 % và 61 %, bật lại thì 81 % và 82 %. Phần lớn vì vậy đến từ việc giả lập 4 luồng và các thay đổi khác; thay đổi 2 làm tăng thêm, rõ nhất khi hàng đợi dài. Batch cũ `raw/OPT3/20261217-031733` đo bản giữa: 61 % và 43 %.

Muốn nhường hơn khi thí nghiệm: `CROC_CONGESTION_FLOWS=1` hoặc `CROC_LOSS_GATE=0` ở relay và sender. Chưa có cờ dòng lệnh cho việc này.

### Bản giao so với bản đã đo (OPT10: 48 lượt, 40 lượt đo, 0 lượt hỏng)

OPT3–OPT8 đo bản ở commit `d759773e`. Bản giao (`524d0213`) thêm thay đổi 11, có chạm tới đoạn mã vào relay. OPT10 đo nó ở commit `63df6a9c`; commit `524d0213` chỉ sửa thông báo lỗi khi UDP bị chặn. Bản nộp `f714d89c` (18/12) chỉ sửa thêm trang livestream `live.js`; mã Go giống hệt `524d0213`. Hai bản không phân biệt được: tệp 64 KiB ở RTT 100 ms hết 316,2 và 315,9 ms; 20 MiB ở RTT 100 ms, mất gói 1 %, hết 2.203 và 2.201 ms.

### Dung lượng sau nén

Chunk 32 KiB, so với dữ liệu gốc: mã nguồn Go còn 28,1 % thay vì 62,6 %, nhật ký JSON 20,7 % thay vì 64,4 %, tệp chạy 59,9 % thay vì 74,9 % (`benchmark/results/explore/compress-20261217/`). Thời gian truyền các tệp này chưa đo.

## Kết quả livestream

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


## Lỗi tìm thấy và đã sửa trong lúc tối ưu

| Lỗi | Có từ | Sửa |
|---|---|---|
| Sender trả lời "không" ở `--ask` làm receiver treo 9/12 lần | bản đầu | Dữ liệu kết thúc bất ngờ thì chờ control stream nói lý do tối đa 1 s; ghi hỏng thì đọc nốt lời cuối của peer (`TestSenderDeclines`, 0/12) |
| Relay giả lập 4 luồng cho cả viewer: ở 200 kbit/s viewer chỉ còn 1 fps, trễ 1,5 s (so với 5 fps, 0,84 s) | bản giữa, lúc phát triển | Relay gọi `SetCongestionFlows(1)` khi client vào phòng livestream (`ac2b-flows-20261217/`) |
| UDP bị chặn thì client chỉ in `context deadline exceeded`, không nêu UDP (AC-5 trượt) | bản cuối, do gối đầu bắt tay | Luồng chờ kết nối hết giờ nay trả cùng lời giải thích với kết nối (`524d0213`); AC-2…AC-5 chạy lại đều đạt (`acceptance-final/`) |
| Khung hình về gần như cùng lúc trên các stream riêng có thể tới Player sai thứ tự | bản livestream đầu | Lấy khung khỏi jitter buffer và giao cho Player dưới cùng một khóa (`TestViewerDeliversInOrder`) |
| Studio treo khi hủy chia sẻ màn hình lúc đang phát một tệp video | bản livestream đầu | Quay về nguồn cũ đúng một lần, có kèm tệp (`9d02fb31`) |
| Thông báo lỗi của nguồn mới bị ghi đè ngay | bản livestream đầu | Giữ lại lý do trên trang (`9d02fb31`) |
| Camera mất trong chốc lát thì chỉ thử mở lại một lần | bản livestream đầu | Thử năm lần, cách nhau 1 s (`f64c9460`) |
| Người bị mời ra có khi chỉ thấy "Mất kết nối với croc" | bản livestream đầu | Giữ lý do kết thúc khi tiến trình thoát (`f714d89c`) |
| Đường ống: cắt tệp đích quá sớm, đổi tên sau khi nối lại, tệp sót của `--stdout`, Ctrl-C dưới mất gói | bản cuối, lúc phát triển | Test trong `src/croc/pipeline_*_test.go` |

## Đã thử và loại

| Hướng | Kết quả | Vì sao bỏ |
|---|---|---|
| BBR thay Reno | Tốc độ dưới mất gói tương đương thay đổi 1 và 2 | Cần nhiều mã hơn mà không nhanh hơn |
| Trần mất gói 15 % thay vì 10 % | Cùng tốc độ dưới mất gói ngẫu nhiên | Ở bộ đệm rất nông làm rơi 11 % số gói, so với 7–8 % |
| Gộp 4 chunk mỗi lần ghi stream | CPU giảm 3–5 % | Không đáng so với độ phức tạp |
| PGO (build theo profile) | CPU giảm 2–3 % | Như trên |
| ACK thưa hơn, bắt đầu bằng gói lớn, `recvmmsg` 32 gói, gửi từ goroutine kết nối, GOGC, GOAMD64=v3, UDP segmentation trên Windows | Không có cải thiện đo được | — |
| Nén zstd | — | Phải đổi định dạng, client cũ không đọc được |
| Bộ đệm tiếng của Player co giãn theo jitter | 52,7 % khung đúng ±30 ms, so với 97–98 % với bộ đệm cố định (`livestream/ui-opt-20261217/`) | Sau một lần máy khựng, đệm phình tới 600–800 ms và co lại rất chậm |
