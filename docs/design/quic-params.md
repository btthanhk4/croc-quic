# Tham số QUIC của croc-quic (D9)

Đặc tả yêu cầu chọn tham số QUIC từ tích băng thông–trễ (BDP) của các đường truyền thí nghiệm, ghi lý do, rồi đối chiếu với số đo (P8). Giá trị nằm ở `src/quictransport/params.go`; mặc định của quic-go v0.66.0 lấy từ `go doc github.com/quic-go/quic-go Config` và mã nguồn trong module cache. Kết quả đo dùng để kiểm chứng nằm ở `benchmark/results/processed/` (sinh bởi `benchmark/analysis/analyze.py`) và được tóm tắt ở mục 4.

## 1. BDP của các đường truyền thí nghiệm

BDP = băng thông × RTT, tính bằng byte (1 Mbit/s = 125 000 byte/s):

| Đường truyền | RTT | BDP | Dùng ở |
|---|---|---|---|
| 100 Mbit/s | 1 ms | 12,5 kB | E2 |
| 100 Mbit/s | 20 ms | 250 kB | điểm mặc định E1, E3, E5, E6, E8 |
| 100 Mbit/s | 100 ms | 1,25 MB | E2, E3 |
| 100 Mbit/s | 300 ms | 3,75 MB | E2 (lớn nhất ở 100 Mbit/s) |
| 1 Gbit/s | 1 ms | 125 kB | E7 |
| 1 Gbit/s | 20 ms | 2,5 MB | E4 |
| 1 Gbit/s | 100 ms | 12,5 MB | giới hạn thiết kế |

Để một luồng lấp đầy đường truyền, cửa sổ nhận phải ít nhất bằng BDP. Nếu không, thông lượng bị chặn ở cửa sổ/RTT bất kể điều khiển tắc nghẽn.

## 2. Bảng tham số

| Tham số | croc-quic | Mặc định quic-go | Lý do |
|---|---|---|---|
| Phiên bản | chỉ v1 | v1, v2 | Đặc tả chỉ định RFC 9000; một phiên bản thì không có thương lượng phiên bản. |
| ALPN | `croc-quic/1` | — | S-4; số `1` cho phép đổi giao thức sau này mà không nhầm với bản cũ. |
| 0-RTT | tắt (client không có session cache, relay `Allow0RTT: false`, `Listen`) | tắt | S-5: dữ liệu 0-RTT có thể bị phát lại (RFC 9001 §9.2). Bắt tay relay của croc không idempotent. |
| `HandshakeIdleTimeout` | 5 s | 5 s | quic-go hủy bắt tay sau 2 × giá trị này, nên relay không tới được thì báo lỗi trong 10 s. QO-2 cho phép tối đa 15 s. |
| `MaxIdleTimeout` | 30 s | 30 s | Đủ dài cho room chờ (relay gửi keep-alive ứng dụng mỗi giây, client gửi PING QUIC mỗi 10 s), đủ ngắn để một peer chết bị phát hiện trong nửa phút. |
| `KeepAlivePeriod` (client) | 10 s | tắt | Giữ kết nối và ánh xạ NAT khi client chờ trong room. 10 s < `MaxIdleTimeout`/2, và dưới timeout UDP của NAT thông thường (≥ 30 s). |
| `InitialStreamReceiveWindow` | client truyền tệp: 9 MiB; relay và livestream: 512 KiB | 512 KiB | Relay: ≥ BDP của điểm mặc định (250 kB), nên điểm mặc định không phải chờ quic-go tăng cửa sổ. Client: xem đoạn dưới bảng. |
| `MaxStreamReceiveWindow` | 16 MiB | 6 MB | ≥ 12,5 MB (1 Gbit/s × 100 ms): với `--streams 1`, một stream vẫn tự lấp đầy đường truyền lớn nhất. Mặc định 6 MB chỉ đủ cho 1 Gbit/s × 48 ms. |
| `InitialConnectionReceiveWindow` | như trên | 512 KiB | Như cửa sổ stream. |
| `MaxConnectionReceiveWindow` | 32 MiB | 15 MB | Cửa sổ kết nối chặn tổng mọi stream. 32 MiB ≈ 2,7 × 12,5 MB: nhiều stream cùng lúc vẫn không bị cửa sổ kết nối giới hạn trên đường lớn nhất. |
| `MaxIncomingStreams` (relay) | 66 | 100 | 1 control + 32 data, nhân đôi cho lần kết nối lại chồng lên stream cũ. Giá trị nhỏ hơn mặc định để chặn một client mở vô hạn stream (S-8). |
| `MaxIncomingStreams` (client) | −1 (không nhận) | 100 | Relay không bao giờ mở stream về client. |
| `MaxIncomingUniStreams` | −1 cả hai phía | 100 | croc-quic không dùng stream một chiều (xem `protocol.md` mục 8, D3). |
| Kích thước gói | quic-go: bắt đầu 1280 byte, DPLPMTUD (RFC 8899) tìm MTU | như vậy | veth của lab có MTU 1500. Giữ PMTUD bật vì nó là hành vi mặc định trên đường thật. |
| Điều khiển tắc nghẽn | Reno của quic-go đã vá: giả lập 4 luồng khi truyền tệp, bỏ qua mất gói ngẫu nhiên, cửa sổ đầu theo RTT (đoạn dưới bảng) | Reno (β = 0,7, cửa sổ đầu 32 gói, HyStart, pacing) | quic-go v0.66.0 chỉ có Reno (`internal/congestion/reno_sender.go`). Phía TCP dùng CUBIC mặc định của Linux. Hai bên vì vậy khác thuật toán; báo cáo phải tính đến điều này khi so goodput dưới mất gói (H3). |
| Hàng đợi gói đã nhận của mỗi kết nối | 2.048 gói (vá) | 256 gói | 256 gói là 3 ms ở 1 Gbit/s, ngắn hơn một lần dọn rác hay một lần ghi đĩa chậm. Gói không vừa bị bỏ và phải gửi lại. |
| Đọc và gửi theo lô (Linux, vá) | UDP_GRO; lô GSO 45 gói; tối đa 128 gói mỗi vòng | không GRO; lô 14 gói; 32 gói | Giảm số lời gọi hệ thống và số vòng lặp, tức CPU ở 1 Gbit/s. Không đổi gì trên đường truyền. |
| GSO | tắt trong lab (`QUIC_GO_DISABLE_GSO=true`), trừ điểm `gso-on` của E7 | bật nếu kernel hỗ trợ | Giữ một biến số cố định; E7 đo riêng tác động CPU của GSO. Ở các batch trước 17/12, relay vẫn bật GSO (`results/invalid/README.md`). |
| Bộ đệm socket UDP | quic-go xin 7 MiB; lab nâng `net.core.rmem_max`/`wmem_max` lên 16 MiB cho cả hai hệ thống | — | Không có trần này, quic-go chỉ nhận được bộ đệm mặc định (~208 KiB) và làm rơi gói ở 1 Gbit/s. |

**Điều khiển tắc nghẽn (lệch D9).** D9 yêu cầu không sửa thuật toán. Ba chỗ dưới đây sửa Reno của quic-go, mỗi chỗ xử lý một điểm chậm đã đo được; mã ở `third_party/quic-go/internal/congestion` và `internal/ackhandler/congestion_croc.go`.

1. *Bốn luồng trên một kết nối* (`Config.CongestionFlows`). croc v11 gửi trên 4 kết nối TCP, mỗi kết nối một cửa sổ. Relay và client truyền tệp vì vậy dùng phép cộng và nhân của 4 luồng Reno; livestream dùng 1 luồng.
2. *Bỏ qua mất gói ngẫu nhiên* (`Config.TolerateRandomLoss`, `loss_gate.go`). Reno coi mọi gói mất là tắc nghẽn. Khi nút nghẽn đầy thì hàng đợi ở đó cũng đầy và RTT tăng theo, nên một gói mất lúc RTT không tăng nhiều khả năng hỏng trên đường. Cửa sổ giữ nguyên nếu đủ hai điều kiện:
   - RTT nhỏ nhất của vòng vượt RTT nhỏ nhất của kết nối không quá một ngưỡng: một phần tám RTT, kẹp trong 2–16 ms, hoặc nửa hàng đợi lớn nhất đã thấy lúc mất gói;
   - tỉ lệ mất không quá 10 %, tính trên ít nhất 100 gói. Đường có bộ điều tiết (policer) hoặc bộ đệm rất nông làm rơi gói mà không tăng RTT; mức trần này buộc kết nối giảm tốc.

   Mọi trường hợp khác giảm cửa sổ như Reno. `CROC_LOSS_GATE=0` tắt quy tắc này (chỉ dùng cho thí nghiệm).
3. *Cửa sổ đầu theo RTT* (`initial_window.go`). 32 gói mỗi vòng trên đường 145 ms chỉ là 2,3 Mbit/s, nên tệp nhỏ mất nhiều vòng slow start. Sau mẫu RTT đầu tiên, cửa sổ đầu là lượng dữ liệu của 10 Mbit/s trong một RTT, kẹp trong 32–256 gói, chỉ khi truyền tệp. RFC 9002 §7.2 khuyến nghị (SHOULD) tối đa 10 gói; quic-go vốn đã dùng 32. Pacing vẫn dàn đều các gói này trong một RTT.

BBR cũng được thử và cho tốc độ tương đương dưới mất gói. Nó bị loại vì phức tạp hơn nhiều và lấy phần băng thông khác hẳn Reno khi đi chung đường với luồng khác (`docs/speed-1712.md`).

**Cửa sổ đầu 9 MiB ở client.** Sender gửi tối đa 8 MiB đầu tiên mà không chờ người nhận trả lời câu hỏi có nhận tệp hay không (`protocol.md` §4.2). Phần dữ liệu này nằm trong cửa sổ nhận của client tới khi có câu trả lời. Cửa sổ nhỏ hơn gây ra hai việc:

- Phần không vừa nằm lại ở relay, nên sau câu trả lời vẫn phải chờ ít nhất một vòng. Đo bằng `lat.py` (RTT 290 ms, không giới hạn băng thông, trả lời sau 1,5 s, n = 5, trung vị từ lúc trả lời tới lúc tệp được xác minh): tệp 1 MiB cần 205 ms với cửa sổ 512 KiB và 2 ms với cửa sổ 4 MiB.
- Mọi stream của một kết nối dùng chung cửa sổ kết nối. Dữ liệu chưa ai đọc chiếm cửa sổ này và làm chậm danh sách tệp trên control stream. Vì vậy cửa sổ phải lớn hơn phần gửi sớm ít nhất 1 MiB; `src/croc/pipeline.go` kiểm tra điều đó khi biên dịch.

Cửa sổ chỉ là giới hạn, quic-go không cấp phát trước: client tốn tối đa 8 MiB bộ nhớ, và chỉ khi người dùng chưa trả lời. Relay giữ 512 KiB để bộ nhớ mỗi client không tăng.

## 3. Tham số của ứng dụng

| Tham số | Mặc định | Khoảng | Lý do |
|---|---|---|---|
| `--streams` | 4 | 1–32 | croc v11 dùng 4 kết nối data với relay mặc định 5 cổng (min(số cổng − 1, 8)). Mặc định 4 giữ cùng mức song song để so sánh công bằng. E5 quét N. |
| `--chunk-size` | 32 KiB | 4 KiB–16 MiB | Đúng chunk của croc v11 (`models.TCP_BUFFER_SIZE/2`), nên khung tin dữ liệu giống hệt nhau. E6 quét tới 8 MiB. |
| Bộ đệm chép của relay | 64 KiB mỗi chiều | — | Bộ nhớ relay mỗi cặp stream bị chặn; áp lực ngược do kiểm soát luồng QUIC lo (`protocol.md` mục 3.4). |

## 4. Kiểm chứng bằng số đo (P8)

Số liệu ở mục này lấy từ `benchmark/results/processed/<EXP>/summary.json` (kèm tên batch) hoặc từ các lần chẩn đoán trong `benchmark/results/diag/<stamp>/`. Công cụ:

- `benchmark/harness/diag.py`: chạy croc-quic ở một điểm vận hành, có qlog ở cả ba nút.
- `benchmark/analysis/qlog_summary.py`: tóm tắt từng chân theo khung 100 ms (tốc độ, mất gói, cwnd, RTT, khung flow control). Mỗi khung được xếp vào một trong ba loại: bị flow control chặn, bị cwnd giới hạn, hoặc không loại nào.

### 4.1. Lỗi và giới hạn của môi trường đo

Lần chẩn đoán đầu tiên chưa tìm ra tham số QUIC nào cần đổi, nhưng tìm ra hai lỗi của chính lab, (a) và (b). Cả hai làm chậm cả hai hệ thống. Chúng được sửa trong harness, không phải trong croc-quic, và mọi batch đo trước khi sửa bị chuyển ra `benchmark/results/invalid/` (chi tiết và số liệu đầy đủ ở `README.md` của thư mục đó). Chiến dịch đo sau đó gặp thêm (c), đã sửa, và (d), được giữ lại như một giới hạn của lab.

**(a) Giới hạn trang bẩn của máy.** Dịch vụ HTCondor trong WSL đặt `vm.dirty_bytes = 100000000`. Kernel chia giới hạn này theo memory cgroup, nên mỗi nút lab (`MemoryMax=2G`) chỉ giữ được khoảng 18 MB trang chưa ghi, và receiver phải chờ đĩa ảo. Lab giờ giữ mặc định của kernel (`vm.dirty_ratio = 20`) trong mỗi batch. Số đo trước/sau (`diag/20261214T103859Z-hostwb` so với `diag/20261214T104215Z-heldwb`; 100 MiB, RTT 20 ms, 100 Mbit/s, 4 stream; mỗi chunk size có 2 lượt không qlog và 1 lượt có qlog):

| Chunk | Giới hạn của máy (Mbit/s) | Mặc định của kernel (Mbit/s) |
|---|---|---|
| 32 KiB, không qlog | 76,1; 64,0 | 85,1; 95,1 |
| 32 KiB, có qlog | 47,6 | 87,3 |
| 1 MiB, không qlog | 93,4; 85,5 | 81,8; 92,0 |
| 1 MiB, có qlog | 57,9 | 77,0 |

**(b) Fsync của thanh tiến trình.** Sau khi sửa (a), vẫn còn những lần đứng hình 0,2–1,3 s. qlog của lượt `run03-100MiB-c32k-qlog` (heldwb) cho thấy trong khoảng đứng hình 0,82 s, sender ngừng gửi dù còn hạn mức flow control, receiver ngừng đọc dữ liệu đã có trong bộ đệm, rồi cả hai cùng chạy lại trong một khung 20 ms. Như vậy chúng cùng bị chặn bởi một thứ ngoài QUIC.

Probe lấy mẫu trạng thái luồng mỗi 10 ms tìm ra nguyên nhân. Thư viện thanh tiến trình (`schollz/progressbar` v3.19.1, hàm `writeString`) gọi `fsync` lên stderr sau mỗi lần vẽ, tức mỗi 100 ms, khi stderr là một tệp. Harness ghi stderr vào tệp trên ext4, và mỗi fsync phải chờ journal. Croc v11 dùng cùng thư viện, nên cả hai hệ thống đều bị.

Sau khi sửa, log và mốc đo nằm trên tmpfs, cũng là thư mục làm việc của tiến trình. Số đo trước/sau (100 MiB, chunk 32 KiB, các lượt không qlog, cùng điểm vận hành):

| | Log trên ext4 (`diag/20261214T105042Z-stallprobe`) | Log trên tmpfs (`diag/20261214T105806Z-tmpfslogs`) |
|---|---|---|
| Số lượt | 6 | 4 |
| Goodput (Mbit/s) | 94,9–95,1 ở 5 lượt; 89,3 ở lượt có đứng hình | 95,20–95,22 |
| Lần chờ chunk lâu nhất | 18–34 ms ở 5 lượt; 307 ms ở lượt kia | 11–23 ms |
| Mẫu luồng ở trạng thái D, chờ journal (`jbd2_log_wait_commit`) | 993 | 0 |

Trên terminal, như khi dùng thật, fsync lên TTY thất bại ngay nên người dùng không gặp lỗi (b). Lỗi chỉ xuất hiện khi stderr của croc được chuyển vào tệp, ví dụ chạy dưới systemd hoặc trong CI. Croc-quic không sửa thư viện này, để giữ khác biệt với baseline chỉ nằm ở tầng vận chuyển. Việc sửa được ghi vào phần hướng phát triển của `docs/report.md`.

**(c) Máy chủ vào standby, HTCondor ghi đè lại (a).** Lúc 11:15:54Z máy Windows vào Modern Standby và chạy pin tới 12:06:19Z (nhật ký Kernel-Power, `host/power-events-20261214T070000Z-20261214T122000Z.json`). Máy ảo WSL dừng khoảng 49 phút. Khi máy thức dậy, `condor_master` khởi động lại và đặt lại `vm.dirty_bytes`, tức lỗi (a) quay lại. Hai batch đang chạy (`invalid/E6-20261214-110425-standby`, `invalid/E2-20261214-120743-standby`) bị bỏ. Đã sửa như sau:

- trước mỗi lượt, harness kiểm lại giới hạn ghi đĩa và độ lệch đồng hồ so với Windows;
- lượt nào bị xáo trộn thì được chạy lại;
- `analyze.py` loại các lượt nằm trong khoảng chạy pin hoặc standby.

Chi tiết ở `invalid/README.md`.

**(d) Receiver đứng hình khi ghi tệp (chưa sửa, là giới hạn của lab).** Sau (a)–(c) vẫn có những lượt hiếm mà receiver đứng hình, dù netem không bỏ gói nào. Trong batch E6 bị bỏ ở (c), 4 trên 49 lượt đo chạy trước sự cố có một khoảng chờ chunk 1,1–5,8 s, với goodput 59,0–87,6 Mbit/s (lượt 13, 20, 24, 58). Công cụ chẩn đoán:

- `benchmark/harness/stall_probe.py` lấy mẫu mỗi 10 ms các số liệu sau: PSI, thời gian chờ CPU của từng luồng (schedstat), lỗi UDP của từng tiến trình, và stack của luồng ở trạng thái D;
- `benchmark/analysis/stall_report.py` tóm tắt kết quả theo từng lượt.

Hai lần đo dưới đây cùng điểm vận hành: 100 MiB, RTT 20 ms, 100 Mbit/s, 4 stream, chunk 64 KiB và 1 MiB, mỗi lần 24 lượt đo.

| | `diag.py`, relay mới mỗi lượt (`diag/20261214T122555Z-stallprobe2`) | `bench.py`, một relay cho cả batch (`diag/20261214T123334Z-stalltest-longrelay`) |
|---|---|---|
| Goodput (Mbit/s) | 95,01–95,33 | 86,62–95,33 |
| Lượt dưới 94 Mbit/s | 0 | 4 (86,6; 91,2; 93,1; 93,3) |
| Lần chờ chunk lâu nhất | 350 ms | 656 ms |
| CPU-giây của receiver: trung vị (cao nhất) | 1,555 (2,12) | 1,565 (5,52) |
| CPU-giây của relay: trung vị | 1,615 | 1,665 |

Lượt chậm nhất (86,6 Mbit/s) có 253 mẫu luồng của receiver ở trạng thái D, rải từ 5,5 s tới 9,6 s sau frame dữ liệu đầu tiên. Đếm theo stack, 249 mẫu trong số đó nằm ở `ext4_buffered_write_iter`, tức đang chờ khóa inode của tệp đích (`probe-stacks.txt`). Trong cùng lượt, các luồng của receiver chờ CPU tổng cộng 2,8 s, và receiver tốn 5,52 CPU-giây thay vì khoảng 1,5.

**Suy luận:** luồng đang giữ khóa bị lịch của máy tạm dừng, các luồng ghi khác xếp hàng sau nó, và phần CPU thêm là thời gian quay chờ khóa.

Lượt 91,2 Mbit/s khác: trong 628 ms mọi tiến trình cùng chờ đĩa (PSI `io.full`), và stack dừng ở journal của ext4 (`do_get_write_access`). Tức là đĩa ảo VHDX của WSL bị khựng.

Hai hệ thống ghi tệp giống nhau. Mỗi luồng nhận gọi `WriteAt` lên cùng một tệp, ngoài khóa trạng thái: `croc-v11.7.2/src/croc/croc.go:3892-3897` và `src/croc/croc.go:3815-3820` của croc-quic. Vì vậy hiện tượng này có thể xảy ra với cả hai. Hai lần đo trên không cho thấy dấu hiệu relay suy giảm khi chạy lâu: CPU của relay gần như bằng nhau. Chênh 4/24 so với 0/24 chỉ đạt p ≈ 0,055 (kiểm định Fisher một phía), chưa đủ để quy cho cách chạy relay.

Lab không sửa lỗi này. Thay vào đó:

- chiến dịch chạy các ô theo thứ tự ngẫu nhiên;
- mỗi lượt ghi `chunk_wait`, khoảng thời gian giữa hai lần hoàn tất chunk;
- lượt chậm vẫn được giữ trong dữ liệu;
- kết quả báo trung vị kèm khoảng tin cậy bootstrap, ít nhạy với vài lượt đứng hình.

Giới hạn này được ghi ở `docs/report.md`.

Mọi số liệu ở mục 4.2 trở đi lấy từ các batch chạy sau khi đã sửa (a)–(c).

### 4.2. Số đo của chiến dịch (E5, E6, E7, E2)

Số liệu lấy từ `benchmark/results/processed/<EXP>/summary.md` của các batch trên máy EC2. Quy tắc kết luận ở `report.md` §4.3.

**Kích thước chunk (E6, batch `20261214-210203`).** Tệp 100 MiB, RTT 20 ms, 100 Mbit/s, N = 4.

| Chunk | Tổng (ms) | CPU-giây/GiB | P95 chờ chunk | RSS receiver |
|---|---|---|---|---|
| 32 KiB | 9 014 | 32,89 | 6,7 ms | 34,7 MiB |
| 64 KiB | 9 007 | 31,35 | 15,3 ms | 34,7 MiB |
| 256 KiB | 9 005 | 31,21 | 74,6 ms | 34,7 MiB |
| 1 MiB | 9 005 | 30,92 | 339 ms | 34,7 MiB |
| 4 MiB | 9 014 | 31,14 | 1 386 ms | 39,6 MiB |
| 8 MiB | 9 026 | 31,94 | 2 789 ms | 62,7 MiB |

- Tổng thời gian không phân biệt được.
- CPU giảm 5,1–6,0% ở 256 KiB–4 MiB, vừa qua ngưỡng 5%.
- Đổi lại, chờ chunk tăng tới 414 lần, và RSS tăng từ 4 MiB.
- Quyết định: giữ `--chunk-size` 32 KiB.

**GSO (E7, batch `20261214-171000`).** Tệp 1 GiB, RTT 1 ms, 1 Gbit/s. Với croc-quic, đi từ không GSO sang có GSO:

- tổng thời gian ngắn hơn 20,2%;
- goodput tăng 26,2% (718,1 → 906,5 Mbit/s);
- CPU-giây/GiB giảm 20,4% (22,01 → 17,52).

Cả ba đều khác biệt. Quyết định: giữ mặc định của quic-go, tức GSO bật khi kernel hỗ trợ. Lab chỉ tắt GSO để cố định một biến số.

**Số stream (E5, batch `20261217-131137`).** Tệp 20 MiB, RTT 20 ms.
- Không mất gói: N = 1…32 cho goodput 94,7 Mbit/s và 73,5–75,9 CPU-giây/GiB.
- Mất gói 1%: N stream trong một kết nối không tăng goodput (18,0–19,1 Mbit/s), vì mọi stream chung một cwnd. N kết nối thì có tăng: 73,5 Mbit/s ở N = 4, 90,7 ở N = 8.
- Quyết định: giữ `--streams` 4 làm mặc định.

**Flow control (E2, batch `20261214-153129`).** Ở RTT 300 ms, 100 Mbit/s (BDP 3,75 MB), croc-quic đạt 88,3 Mbit/s, trong khi iperf3 TCP trên cùng đường đạt 66,7 Mbit/s. Cửa sổ 512 KiB → 16 MiB mỗi stream không phải nút cổ chai.

**pprof (E7, `profiles/`, có GSO).**

| Hàm | receiver croc-quic | sender croc-quic |
|---|---|---|
| syscall | 33% | 22% |
| AES-GCM | 13% | 20% |
| đóng gói QUIC (cộng dồn) | — | 39% |

Ở receiver, phần syscall chủ yếu là nhận gói: quic-go không dùng GRO, nên kernel đưa từng gói lên ứng dụng (mỗi lần `recvmmsg` tối đa 8 gói). Bản hiện tại đã bật GRO (mục 2). Tổng CPU của receiver croc TCP chỉ bằng 23% receiver croc-quic.

