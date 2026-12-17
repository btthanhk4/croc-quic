# Báo cáo croc-quic: thay TCP bằng QUIC trong croc v11.7.2

> Mọi con số trong báo cáo trỏ được tới một tệp trong `benchmark/results/`. Bảng đầy đủ của từng thí nghiệm ở `benchmark/results/processed/<EXP>/summary.md`, biểu đồ ở `benchmark/plots/<EXP>/`.

## 1. Tóm tắt

> Báo cáo này đo bản croc-quic đầu tiên (14/12/2026). Các thay đổi về tốc độ ngày 17/12 có số đo riêng ở [`speed-1712.md`](speed-1712.md). So với croc TCP, bản cuối truyền 20 MiB nhanh hơn 46–86 % khi mất gói 0,5–5 %, gửi xong tệp 64 KiB nhanh hơn 68–73 %, và thiết lập phiên nhanh hơn 55–63 %. Đổi lại, khi đi chung đường với 4 luồng TCP khác, nó chiếm 76–85 % băng thông (croc TCP: 38–39 %). Các mục dưới giữ nguyên số của bản đầu.

croc-quic thay mọi kết nối TCP của croc v11.7.2 bằng QUIC v1 (quic-go v0.66.0). Mỗi client mở đúng một kết nối QUIC tới relay cho cả phiên, chở một stream điều khiển và N stream dữ liệu. Relay chỉ cần một cổng UDP thay vì 5 cổng TCP. PAKE, mã hóa đầu-cuối và kiểm hash của croc giữ nguyên.

Cả 10 tiêu chí nghiệm thu đạt. Chiến dịch đo chạy 1.198 lượt, trong đó 995 lượt đo, trên một máy EC2, với hai hệ thống trong cùng một lab mạng giả lập. Kết quả chính:

- **Thiết lập phiên nhanh hơn 30–36%** ở RTT 20–200 ms. croc-quic tiết kiệm đúng 2 RTT ở pha vào relay và ghép đôi; pha PAKE giữa hai peer như nhau ở hai hệ thống.
- **Đường trễ cao, không mất gói: nhanh và ổn định hơn.** Ở RTT 100–300 ms, tổng thời gian truyền 100 MiB ngắn hơn 7–13%. Hệ số biến thiên giữa các lượt là 0,0%, so với 9–14% của croc TCP.
- **Mất gói từ 1% trở lên: chậm hơn 62–133%.** Bốn stream đi chung một kết nối nên chịu chung một bộ điều khiển tắc nghẽn. Khi tách thành N kết nối QUIC (chế độ thử nghiệm), croc-quic lại nhanh hơn croc TCP 35–51% ở mất gói 1%.
- **Giá phải trả là CPU.** Ở 100 Mbit/s, croc-quic tốn 33,2 CPU-giây mỗi GiB, gấp 3,6 lần croc TCP. Relay chiếm 43% phần này, vì phải giải mã rồi mã hóa lại mọi gói. Ở 1 Gbit/s trên máy 2 vCPU, goodput thấp hơn 22%.
- **Tệp 1 MiB nhanh hơn 16%.** Với tệp lớn (tới 5 GiB) và nhiều tệp nhỏ, hai hệ thống không phân biệt được.

## 2. Bài toán và phạm vi

croc v11.7.2 truyền tệp giữa hai máy qua một relay TCP có 5 cổng. Mỗi client mở một kết nối điều khiển và tối đa 4 kết nối dữ liệu. Hai peer xác thực nhau bằng PAKE và mã hóa đầu-cuối bằng AES-GCM, nên relay chỉ thấy ciphertext.

croc-quic giữ nguyên lớp ứng dụng đó (PAKE, mã hóa đầu-cuối, kiểm hash, khung tin của croc) và thay lớp vận chuyển:

- mọi giao tiếp giữa client và relay đi trên QUIC v1 qua UDP, dùng quic-go v0.66.0 (QO-1, QO-4);
- không lùi về TCP; khi UDP bị chặn, lệnh thoát với thông báo nêu rõ UDP (QO-2);
- mã TCP, proxy, relay cục bộ, multicast và DERP bị gỡ (QO-3);
- croc-quic không tương thích với croc TCP (F-10).

Ngoài phần cài đặt, dự án đo hai hệ thống trên cùng một lab để kiểm sáu giả thuyết H1–H6, rút từ hai bài báo:

- [P1] Langley et al., "The QUIC Transport Protocol: Design and Internet-Scale Deployment", SIGCOMM 2017;
- [P2] Zhang et al., "QUIC is not Quick Enough over Fast Internet", WWW 2024.

Tóm tắt và đối chiếu hai bài ở `docs/research/literature-review.md`.

## 3. Thiết kế đã làm

Chi tiết ở `docs/design/protocol.md`; lý do chọn từng tham số QUIC ở `docs/design/quic-params.md`; kế hoạch chuyển đổi ở `docs/architecture/migration-plan.md`.

- **Kết nối (D1):** mỗi client mở đúng một kết nối QUIC tới relay cho cả phiên. Relay nghe trên một socket UDP. ALPN `croc-quic/1`, TLS 1.3, 0-RTT tắt.
- **Stream (D2, D3):** stream hai chiều đầu tiên là stream điều khiển. N stream dữ liệu (mặc định 4, từ 1 tới 32) đi chung kết nối đó.
- **Relay (D4):** ghép stream của hai peer theo room, chép byte giữa hai stream với bộ đệm 64 KiB mỗi chiều. Áp lực ngược đến từ flow control của QUIC.
- **Tin cậy relay (S-3):** CA hệ thống, CA riêng (`--ca-cert`) hoặc ghim SHA-256 của chứng chỉ (`--relay-cert-sha256`).
- **Lỗi và hủy (D7):** mã lỗi ứng dụng 0–6 trong RESET_STREAM, STOP_SENDING và CONNECTION_CLOSE; relay chuyển mã sang stream ghép đôi.
- **Giới hạn của relay (S-8, S-9, S-10):** giới hạn kết nối QUIC mỗi IP nguồn, room đang chờ, bắt tay đang dở, stream mỗi kết nối, hạn cho message đầu; Retry khi số bắt tay QUIC đang dở vượt ngưỡng (bảng ở `protocol.md` §3.6).

**Chỗ lệch đặc tả** (`protocol.md` §8):

| Quyết định | Lệch | Lý do |
|---|---|---|
| D3 | data stream hai chiều, đi qua bắt tay relay với room `<room>-<j>`, không có header `version \| stream_index` | giữ giao thức relay và cách ghép theo room của croc |
| D6 | không xen kẽ chunk của nhiều tệp (SHOULD) | giao thức yêu cầu/hoàn tất từng tệp của croc là tuần tự |
| D8 | không có kiểu FSM tường minh | hành vi và mốc đo khớp D8, nhưng trạng thái là ngầm |
| S-3 | chế độ ghim đặt `InsecureSkipVerify`, kiểm lại toàn bộ trong `VerifyConnection` | chuỗi chứng chỉ tự ký bị `crypto/tls` từ chối trước khi callback chạy |

Giảng viên cho tự do tối ưu croc và xem kết quả ở buổi báo cáo cuối, nên cổng duyệt thiết kế ở P4 của đặc tả không áp dụng (`docs/progress.md`, mục P4).

## 4. Phương pháp đo

### 4.1. Lab

Đặc tả dùng Docker Compose. Lab của dự án dựng bằng ba network namespace nối với nhau bằng veth, do harness điều khiển trực tiếp (`benchmark/README.md`, mục Lab). Lab ban đầu chạy trên WSL2 của một laptop, để đường dữ liệu không đi qua VM, bridge và NAT của Docker Desktop. Mọi batch đo trên laptop đã bị loại (mục 4.4), và chiến dịch chạy trên một máy EC2.

```text
cq-snd [10.10.1.1] ==net-a== [10.10.1.2] cq-rly [10.10.2.2] ==net-b== [10.10.2.1] cq-rcv
```

- Mỗi nút chạy trong một systemd scope với `MemoryMax=2G`. Trên máy EC2, ba nút dùng chung 2 vCPU của máy (mục 8).
- netem đặt trễ RTT/4 trên cả bốn chiều. Mất gói và giới hạn băng thông chỉ đặt trên chiều relay → receiver, là nút cổ chai duy nhất. Hàng đợi netem 25.000 gói.
- Ở điểm có mất gói, cả ba nút tắt GSO và offload, và TCP của kernel cũng chỉ gửi từng segment (`lab.py`, `set_offload`), vì netem bỏ cả khối GSO như một gói. `analyze.py` đối chiếu tỉ lệ rơi đo được với tỉ lệ đặt: ở mọi ô của E3 và E5, trung vị lệch dưới 12%.
- Trước mỗi điểm vận hành, harness kiểm RTT bằng ping (lệch tối đa 5%), băng thông bằng iperf3, và bộ đếm của tc. Kết quả ghi trong `batch.json` (`verification`).
- Máy: EC2 m7i-flex.large (vùng ap-southeast-2), Intel Xeon Platinum 8488C, 2 vCPU là hai luồng của cùng một nhân, 7,6 GiB RAM, Ubuntu 26.04.1, kernel 7.0.0-1021-aws. TCP dùng CUBIC; quic-go v0.66.0 chỉ có Reno. `rmem_max`/`wmem_max` 16 MiB ở mọi namespace, áp như nhau cho hai hệ thống.
- Mỗi lượt ghi phần CPU của cả máy (`host_cpu`: bận, iowait, steal). Trong lúc đo, relay công khai chạy trên cùng máy, Docker và các timer định kỳ của hệ thống được tạm dừng (`benchmark/harness/server-driver.sh`).

### 4.2. Hai hệ thống và mốc đo

- **System A:** croc v11.7.2 (`../croc-v11.7.2`), cộng bản vá chỉ thêm mốc thời gian (`benchmark/baseline-patch/`), chạy `--transport relay --no-local` với relay trong lab.
- **System B:** croc-quic.
- Cả hai build bằng go1.27.5, `-trimpath`, CGO tắt (`benchmark/harness/build-binaries.sh`). Mã nguồn của từng bộ binary ở `benchmark/results/build/`.
- Hai bên dùng chung dữ liệu sinh từ seed cố định (keystream AES-256-CTR, không nén được) và cùng tắt nén.
- Bảy mốc T0–T6 ghi bằng CLOCK_MONOTONIC_RAW ở cả hai hệ thống. Thiết lập phiên = T3 − T0; goodput = 8·S / ((T5 − T4)·10⁶) Mbit/s; thời gian chờ chunk (H4) là khoảng giữa hai lần hoàn tất chunk liên tiếp ở receiver.

### 4.3. Thống kê

Theo mục 7 của đặc tả (`benchmark/analysis/analyze.py`):

- mỗi ô có 2 lượt warm-up bị bỏ và ít nhất 10 lượt đo; thứ tự mọi lượt xáo theo seed ghi trong `batch.json`;
- báo median, mean, độ lệch chuẩn, min, max và khoảng tin cậy 95% của median bằng bootstrap 10.000 lần;
- chỉ báo P95 khi ô có từ 30 lượt;
- A và B chỉ "khác biệt" khi khoảng tin cậy 95% bootstrap của chênh lệch median không chứa 0 và |Δ| ≥ 5%; còn lại ghi "không phân biệt được". p-value Mann–Whitney U chỉ để tham khảo;
- mỗi lượt có timeout bằng 3 lần thời gian kỳ vọng. Lượt thất bại vẫn nằm trong dữ liệu thô và tính vào tỷ lệ thành công;
- qlog và pprof chạy ở lượt riêng, không lẫn vào lượt đo.

**Phạm vi rút gọn** (ghi trong `notes` của từng `benchmark/configs/E*.json`):

- E1: 500 MiB và 1 GiB chạy 1 warm-up + 6 lượt, 5 GiB chạy 1 + 3;
- E3 và E5: tệp 20 MiB thay vì 100 MiB;
- E8: 1 GiB và bộ 200 tệp hỗn hợp chạy 1 + 6;
- E5: nhánh croc v11 dừng ở N = 8, vì croc v11 mở tối đa 8 kênh dữ liệu;
- E8: không có chế độ xen kẽ chunk (D6).

Các ô này có ít hơn 10 lượt đo nên khoảng tin cậy rộng hơn.

### 4.4. Kiểm soát môi trường đo

Trên laptop, lab chạy trong một máy ảo WSL2 và đã gặp năm lỗi làm sai số đo của cả hai hệ thống. Mọi batch đo trước khi sửa bị loại (`benchmark/results/invalid/README.md`):

1. **Đồng hồ WSL2:** hai tác tử đồng bộ giờ tranh nhau chỉnh đồng hồ kernel, làm CLOCK_MONOTONIC (đồng hồ của netem, TCP và quic-go) chạy nhanh 1,5–1,9%. Harness giữ đồng hồ trong suốt chiến dịch và kiểm đồng hồ ở mỗi lượt (`benchmark/results/clock/README.md`).
2. **Giới hạn ghi đĩa:** HTCondor trong WSL đặt `vm.dirty_bytes`, khiến mỗi nút 2 GiB chỉ giữ được khoảng 18 MB trang bẩn. Harness giữ mặc định của kernel trong mỗi batch.
3. **Fsync của thanh tiến trình:** cả hai bản croc gọi fsync sau mỗi lần vẽ thanh tiến trình khi stderr là tệp. Log của mỗi lượt giờ nằm trên tmpfs.
4. **Modern Standby và chạy pin:** harness kiểm lại các thứ nó giữ trước mỗi lượt và chạy lại lượt bị xáo trộn. `analyze.py` loại lượt nằm gần một sự kiện nguồn điện của Windows.
5. **Bộ nhớ của máy Windows:** page cache của máy ảo WSL là bộ nhớ Windows đã commit cho máy ảo. Lượt 5 GiB của AC-6-lab làm Windows hết bộ nhớ ảo, và máy ảo dừng giữa lượt.

Chi tiết và số đo trước/sau ở `docs/design/quic-params.md` §4.1.

Sau lỗi thứ năm, lab chuyển sang máy EC2. Các biện pháp ở trên vẫn chạy ở đó, và kết quả của chúng vẫn được ghi theo từng lượt. Trên EC2, timesyncd không chạy, máy không cài HTCondor và không có pin, nên phần lớn các biện pháp này không còn việc gì để làm.

Trên EC2 gặp thêm một lỗi.

- **Lỗi:** mỗi khi một phiên SSH của user `ubuntu` kết thúc, systemd-logind xóa các tệp của user này trong /dev/shm, gồm cả tệp mốc thời gian của lượt đang chạy (`RemoveIPC=yes`, mặc định).
- **Tác động:** 8 lượt đầu của batch E2 bị ảnh hưởng. 7 lượt mất mốc, 1 lượt hỏng. Chỉ một trong 8 lượt là lượt đo.
- **Cách sửa:** bật linger cho user này. Từ đó không còn lượt nào mất mốc. Harness giờ coi lượt mất mốc là lượt bị xáo trộn và chạy lại nó.
- **Bằng chứng:** `benchmark/results/host/logind-removeipc-20261214/README.md`.

Một lỗi nữa nằm ở E3 và E5.

- **Lỗi:** relay của croc-quic và TCP của kernel gửi theo khối GSO, và netem bỏ cả khối như một gói.
- **Tác động:** ở mất gói đặt 1%, số lần rơi chỉ bằng 0,50% số gói của croc TCP và 0,26% số gói của croc-quic. Kết quả mất gói vì vậy có lợi cho croc-quic.
- **Cách sửa:** cả hai thí nghiệm được đo lại ngày 17/12 với đúng các binary cũ, sau khi sửa lab. Các thí nghiệm không có mất gói được giữ lại; ở chúng, "tắt GSO" nghĩa là tắt ở hai client, relay vẫn bật.
- **Bằng chứng:** `benchmark/results/invalid/README.md`, mục *Mất gói theo khối*.

## 5. Kết quả theo giả thuyết

Mọi ô có từ 10 lượt đo, trừ các ô rút gọn ở mục 4.3. Không lượt đo nào thất bại. Không lượt nào bị xáo trộn đồng hồ hay giới hạn ghi đĩa. Lượt đo duy nhất bị máy chủ làm xáo trộn (E2, RTT 50 ms, mục 4.4) đã được đo lại. Trong các bảng, "Δ" là lợi ích của croc-quic so với croc TCP: dương là croc-quic tốt hơn. Kết luận theo quy tắc ở mục 4.3.

| Giả thuyết | Thí nghiệm | Kết quả |
|---|---|---|
| H1: thiết lập phiên nhanh hơn, chênh lệch tăng theo RTT | E2 (E1, E8 phụ) | **đạt** ở RTT 1–200 ms; ở 300 ms chênh lệch nhỏ lại (mục 5.1) |
| H2: ở RTT ≥ 50 ms, QUIC 4 stream không chậm hơn TCP 4 kết nối | E2, E3 | **đạt**: không chậm hơn ở 50 ms, nhanh hơn 7–16% ở 100–300 ms |
| H3: ở mất gói ≥ 1%, QUIC có thể thua vì chỉ có một cwnd | E3, E5 | **đạt**: chậm hơn 62–133%; N kết nối QUIC thì không thua |
| H4: ở mất gói 1%, chờ chunk P95 với 4 stream thấp hơn với 1 stream | E5 | **bác bỏ** với 1 kết nối × 4 stream (tăng 45%); đúng với 4 kết nối QUIC (giảm 65%) |
| H5: QUIC tốn nhiều CPU mỗi GiB hơn; ở 1 Gbit/s CPU có thể là nút cổ chai | E4, E7, pprof | **đạt**: gấp 3,6 lần ở 100 Mbit/s; ở 1 Gbit/s goodput thấp hơn 22% |
| H6: relay cần 1 cổng UDP thay vì 5 cổng TCP; mỗi client giữ 1 kết nối | AC-3 | **đạt**: relay chỉ nghe UDP 9009; mỗi client đúng 1 socket UDP; 0 socket TCP (`benchmark/results/acceptance/AC-3/result.json`) |

### 5.1. H1: thiết lập phiên (E2)

Thiết lập phiên = T3 − T0, từ lúc sender bắt đầu quay số tới khi PAKE với peer xong. Tệp 100 MiB, 100 Mbit/s, không mất gói (`processed/E2/summary.md`, biểu đồ `plots/E2/e2-rtt.png`).

| RTT | croc TCP (ms) | croc-quic (ms) | tiết kiệm (ms) | tiết kiệm (RTT) | Δ | kết luận |
|---|---|---|---|---|---|---|
| 1 ms | 37,1 | 34,9 | 2,2 | 2,2 | 6,0% | khác biệt |
| 20 ms | 136,9 | 96,6 | 40,3 | 2,0 | 29,5% | khác biệt |
| 50 ms | 299,5 | 199,4 | 100,0 | 2,0 | 33,4% | khác biệt |
| 100 ms | 574,9 | 374,3 | 200,6 | 2,0 | 34,9% | khác biệt |
| 200 ms | 1 125 | 724,7 | 400,5 | 2,0 | 35,6% | khác biệt |
| 300 ms | 1 374 | 1 075 | 299,3 | 1,0 | 21,8% | khác biệt |

- **Chỗ tiết kiệm.** Tách theo mốc, toàn bộ phần tiết kiệm nằm ở đoạn T0 → T2, từ lúc quay số tới khi nhận được message đầu tiên của peer. Đoạn này gồm bắt tay với relay và vào room. Ở RTT 100 ms, croc TCP mất 366,4 ms, croc-quic mất 165,3 ms.
- **PAKE.** Đoạn T2 → T3 gần như bằng nhau: 208,6 và 209,0 ms.
- **Bắt tay tầng vận chuyển.** Riêng phần này, QUIC lâu hơn TCP khoảng 5 ms ở mọi RTT. Lý do là bắt tay QUIC gồm cả TLS 1.3, còn TCP chỉ có SYN/SYN-ACK. Phần lợi đến từ chỗ croc-quic gộp xác thực relay vào TLS và cho stream dữ liệu vào room ngay, không bắt tay lại với relay (`protocol.md` §3).
- **Ở RTT 300 ms,** đoạn ghép đôi của croc TCP chỉ dài hơn ở 200 ms có 49 ms (765 so với 716 ms), nên chênh lệch còn 1 RTT. Chưa xác định được nguyên nhân phía croc TCP. Vì vậy "chênh lệch tăng theo RTT" đúng từ 1 tới 200 ms, nhưng không đúng ở điểm 300 ms.
- **Kiểm chứng phụ.** E1 và E8 lặp lại điểm 20 ms với tệp và bộ tệp khác, và cho cùng mức setup: 133–147 ms ở croc TCP, 92–105 ms ở croc-quic. Với tệp 1 MiB, phần tiết kiệm này làm tổng thời gian ngắn hơn 16% (329 so với 276 ms).

### 5.2. H2: đường trễ cao, không mất gói (E2, E3)

| RTT | Tổng, croc TCP (ms) | Tổng, croc-quic (ms) | Δ tổng | Goodput TCP / QUIC (Mbit/s) | CV tổng, TCP / QUIC | kết luận |
|---|---|---|---|---|---|---|
| 20 ms | 9 044 | 9 015 | 0,3% | 95,4 / 95,2 | 0,0% / 0,0% | không phân biệt được |
| 50 ms | 9 484 | 9 280 | 2,2% | 93,9 / 94,8 | 2,4% / 0,0% | không phân biệt được |
| 100 ms | 10 442 | 9 753 | 6,6% | 89,4 / 93,7 | 11,1% / 0,0% | croc-quic tốt hơn |
| 200 ms | 12 186 | 10 761 | 11,7% | 82,8 / 91,1 | 9,1% / 0,0% | croc-quic tốt hơn |
| 300 ms | 13 490 | 11 809 | 12,5% | 78,4 / 88,3 | 13,7% / 0,0% | croc-quic tốt hơn |

- **Hai nguồn lợi.** Một phần đến từ thiết lập phiên (H1). Phần lớn hơn đến từ pha dữ liệu. Ở 200 và 300 ms, goodput cao hơn 10,0% và 12,6% (khác biệt).
- **Độ ổn định.** croc TCP dao động mạnh giữa các lượt ở RTT ≥ 100 ms: CI95 của tổng thời gian ở 300 ms là [12 337; 15 731] ms. croc-quic gần như tất định.
- **E3 lặp lại kết quả này** ở RTT 100 ms với tệp 20 MiB: tổng thời gian ngắn hơn 16,5%, goodput cao hơn 15,0% (`processed/E3/summary.md`, ô `rtt100-loss0`).

### 5.3. H3: mất gói (E3, E5)

Mất gói chỉ đặt trên chặng relay → receiver. Tệp 20 MiB, RTT 20 ms, 100 Mbit/s, N = 4 (`plots/E3/e3-loss.png`).

| Mất gói | Tổng, croc TCP (ms) | Tổng, croc-quic (ms) | Δ tổng | Goodput TCP / QUIC (Mbit/s) | kết luận |
|---|---|---|---|---|---|
| 0% | 1 995 | 1 956 | 2,0% | 95,2 / 94,7 | không phân biệt được |
| 0,1% | 2 219 | 2 764 | −24,6% | 84,5 / 65,1 | croc-quic kém hơn |
| 0,5% | 3 485 | 6 464 | −85,5% | 51,7 / 26,7 | croc-quic kém hơn |
| 1% | 4 852 | 9 382 | −93,4% | 36,3 / 18,2 | croc-quic kém hơn |
| 2% | 8 578 | 14 027 | −63,5% | 20,5 / 12,1 | croc-quic kém hơn |
| 5% | 14 287 | 23 069 | −61,5% | 11,9 / 7,3 | croc-quic kém hơn |
| 1%, RTT 100 ms | 18 919 | 44 113 | −133,2% | 9,5 / 3,9 | croc-quic kém hơn |
| 5%, RTT 100 ms | 59 638 | 109 846 | −84,2% | 2,9 / 1,5 | croc-quic kém hơn |

E5 tách được nguyên nhân (`plots/E5/e5-parallel.png`). Ở mất gói 1%, goodput tính bằng Mbit/s như sau:

| N | croc TCP, N kết nối | croc-quic, 1 kết nối × N stream | QUIC, N kết nối × 1 stream |
|---|---|---|---|
| 1 | 11,4 | 19,1 | 18,1 |
| 2 | 21,9 | 18,0 | 36,3 |
| 4 | 35,4 | 18,7 | 73,5 |
| 8 | 59,9 | 18,1 | 90,7 |
| 16 / 32 | — | 18,6 / 18,4 | 92,5 / 91,4 |

- **Với 1 luồng,** goodput của QUIC cao hơn TCP 68%: 19,1 so với 11,4 Mbit/s.
- **croc TCP mở thêm kết nối,** nên goodput tăng gần tuyến tính theo N. Mỗi kết nối TCP có cwnd riêng, nên một lần mất gói chỉ làm một kết nối giảm tốc.
- **Thêm stream trong một kết nối QUIC thì không giúp gì.** Mọi stream chung một cwnd, nên mỗi lần mất gói làm cả bốn stream cùng giảm tốc.
- **Tách thành N kết nối QUIC (`--experiment-conn-per-stream`),** goodput đạt 73,5 Mbit/s ở N = 4 và 90,7 Mbit/s ở N = 8. Ở N = 4, tổng thời gian ngắn hơn croc TCP 51% (khác biệt).
- **Kết luận.** Điểm yếu nằm ở chỗ dùng một cwnd cho cả phiên, không nằm ở QUIC hay ở Reno của quic-go. Khi không mất gói, ba cách chia luồng cho cùng goodput (94,3–95,5 Mbit/s).

### 5.4. H4: thời gian chờ chunk (E5)

Chờ chunk là khoảng giữa hai lần receiver hoàn tất chunk liên tiếp. Mỗi lượt có khoảng 640 chunk 32 KiB. P95 tính trong từng lượt, rồi lấy trung vị qua 10 lượt. Đây là P95 của các khoảng chờ trong một lượt, không phải P95 qua các lượt.

Ở mất gói 1%, so N = 1 với N = 4:

| Hệ thống | P95 chờ chunk, N = 1 | N = 4 | kết luận |
|---|---|---|---|
| croc TCP | 41,4 ms | 20,7 ms | giảm 49,8%, khác biệt |
| croc-quic (1 kết nối × N stream) | 25,9 ms | 37,6 ms | **tăng 45,2%**, khác biệt |
| QUIC, N kết nối | 27,0 ms | 9,4 ms | giảm 65,1%, khác biệt |

- **H4 bác bỏ với thiết kế mặc định.** Trong một kết nối, các stream tránh được nghẽn đầu hàng (head-of-line blocking) của nhau. Nhưng bốn stream cùng chia một cwnd đã bị thu nhỏ, nên mỗi stream nhận dữ liệu chậm hơn, và khoảng chờ dài hơn.
- **Ưu thế stream của [P1] chỉ hiện ra khi mỗi luồng có cwnd riêng.** Khi không mất gói, chờ chunk của croc-quic cao hơn croc TCP: 7,2 so với 3,9 ms ở điểm mặc định của E1. Lý do là bốn stream xen kẽ nhau trên một kết nối.

### 5.5. H5: CPU (E2, E4, E7, pprof)

CPU-giây mỗi GiB của cả ba nút, theo trung vị:

| Điểm | croc TCP | croc-quic | Tỷ lệ | Goodput TCP / QUIC (Mbit/s) | CPU cả máy bận, TCP / QUIC |
|---|---|---|---|---|---|
| E2, 100 Mbit/s, RTT 20 ms | 9,13 | 33,20 | 3,6× | 95,4 / 95,2 | 7,0% / 19,0% |
| E4, 500 Mbit/s | 5,33 | 27,28 | 5,1× | 444,4 / 468,0 | 15,3% / 67,2% |
| E4, 1000 Mbit/s | 5,01 | 26,03 | 5,2× | 808,7 / 628,0 | 23,0% / 78,8% |
| E7, 1 Gbit/s, có GSO và offload | 2,67 | 17,52 | 6,6× | 793,1 / 906,5 | 12,7% / 89,7% |
| E7, 1 Gbit/s, không GSO, không offload | 3,64 | 22,01 | 6,0× | 827,0 / 718,1 | 23,5% / 89,6% |

Tách theo nút ở E2, RTT 20 ms, đơn vị CPU-giây/GiB:

| Nút | croc TCP | croc-quic |
|---|---|---|
| sender | 1,40 | 7,62 |
| relay | 0,72 | 14,13 |
| receiver | 7,12 | 11,40 |

- **Relay** chiếm 43% CPU của croc-quic. Relay QUIC kết thúc hai kết nối, nên phải giải mã từng gói của chặng vào rồi mã hóa lại cho chặng ra. Relay TCP chỉ chép byte.
- **pprof ở E7** (`raw/E7/20261214-171000/profiles/`, có GSO):
  - receiver croc-quic: syscall chiếm 33% thời gian CPU. quic-go không dùng GRO khi nhận, nên kernel đưa từng gói UDP lên ứng dụng (mỗi lần `recvmmsg` lấy tối đa 8 gói). AES-GCM chiếm 13%.
  - sender: syscall chiếm 22%, AES-GCM 20%, đóng gói QUIC 39% (cộng dồn).
  - receiver croc TCP: tổng CPU chỉ bằng 23% receiver croc-quic.
  - Đây đúng là các nguồn chi phí mà [P2] chỉ ra: xử lý gói ở user space, nhận từng gói, ACK do ứng dụng sinh.
- **Ở 1 Gbit/s,** goodput của croc-quic thấp hơn croc TCP 22% (E4, khác biệt). CPU cả máy bận 79%, trên máy 2 vCPU dùng chung cho ba nút.
- **Ở E7, GSO quyết định kết quả.** Có GSO, croc-quic đạt 906,5 Mbit/s, không phân biệt được với croc TCP. Không có GSO, croc-quic kém hơn 13,2%.
- **Giới hạn của kết luận.** Không ô nào vượt ngưỡng đánh dấu 90%, nhưng E7 của croc-quic sát ngưỡng (89,7%). Vì vậy goodput ở 1 Gbit/s phản ánh giới hạn CPU của máy đo (mục 8), không phải giới hạn của giao thức.

## 6. Nghiệm thu

| AC | Kết quả | Bằng chứng |
|---|---|---|
| AC-1 | CI xanh: gofmt, vet, staticcheck, build, `go test ./...`, `go test -race ./...`, 0 data race. Build từ Dockerfile, với image gốc ghim bằng digest: đạt; `docker compose` truyền 20 MiB qua relay, hash khớp | `benchmark/results/ci/20261214-131544/`; `acceptance/AC-1-docker/` |
| AC-2 | đạt trên máy EC2: 0 gói TCP trên mọi giao diện của lab; chỉ QUIC v1, không 0-RTT, Initial của client ≥ 1200 byte, khuếch đại ≤ 3 lần (`RFC-pcap/result.json`) | `benchmark/results/acceptance/AC-2/` |
| AC-3 | đạt: relay chỉ nghe UDP 9009, mỗi client 1 socket UDP, 0 socket TCP | `acceptance/AC-3/` |
| AC-4 | đạt: chỉ mở UDP 9009, truyền thành công, hash khớp | `acceptance/AC-4/` |
| AC-5 | đạt: chặn UDP 9009, sender thoát mã 1 sau 5,0 s, thông báo nêu UDP và QUIC, 0 gói SYN | `acceptance/AC-5/` |
| AC-6 | đạt. Test Go đạt. Trong lab trên máy EC2: tệp 5 GiB có SHA-256 khớp; ngắt ở khoảng 50% bằng kill receiver, kill relay hoặc Ctrl-C, chạy lại cùng mã thì chỉ chuyển phần còn thiếu và hash khớp; receiver thoát 0,10 s sau Ctrl-C ở sender | CI ở trên; `acceptance/AC-6-lab/` |
| AC-7 | đạt (test Go) | CI ở trên |
| AC-8 | đạt. goleak và fd: đạt (test Go). VmHWM khi gửi 5 GiB so với 100 MiB: sender 1,008 lần, receiver 1,016 lần (ngưỡng 1,2); fd của relay về đúng mức nghỉ | CI ở trên; `acceptance/AC-8-lab/` |
| AC-9 | đạt: E1–E8 chạy đủ, 1.198 lượt, 995 lượt đo, 0 lượt đo thất bại; mọi bảng và biểu đồ dựng lại từ dữ liệu thô bằng hai lệnh ở mục 10 | `benchmark/results/raw/`, `processed/`, `benchmark/plots/` |
| AC-10 | đạt: mỗi giả thuyết và yêu cầu có một dòng, từ nguồn tới cài đặt, cách kiểm và kết quả | `docs/research/paper-to-implementation.md` |

AC-2…AC-5 chạy trên laptop trước, rồi chạy lại trên máy EC2 sau chiến dịch (21:19Z 14/12/2026). Các tệp trong `acceptance/` là của lần chạy trên EC2 (`environment-AC-2-5-ec2.json`).

Bảng trên là của bản đầu. Bản cuối chạy lại AC-1 (phần CI, không dựng lại image Docker) tới AC-8: đạt, trừ AC-8 chỉ đạt 3/4 lượt vì bộ nhớ của sender sát ngưỡng (1,06–1,23 lần, ngưỡng 1,2); chi tiết ở `benchmark/results/acceptance-final/`.

Tuân thủ RFC: `docs/rfc-compliance.md`.

## 7. Tối ưu có căn cứ

Mỗi quyết định dưới đây dựa trên số đo trước và sau trong cùng lab.

**1. Giữ GSO bật khi gửi (E7).** quic-go dùng UDP GSO nếu kernel hỗ trợ, và croc-quic giữ mặc định này. Lab tắt GSO ở hai client trong E1–E6 để chỉ còn một biến số (mục 4.4). Ở 1 Gbit/s, bật GSO cùng offload của veth cho kết quả:

| Chỉ số | Không GSO | Có GSO | Δ | kết luận |
|---|---|---|---|---|
| Tổng thời gian 1 GiB | 12 496 ms | 9 970 ms | 20,2% | khác biệt |
| Goodput | 718,1 Mbit/s | 906,5 Mbit/s | 26,2% | khác biệt |
| CPU-giây/GiB | 22,01 | 17,52 | 20,4% | khác biệt |

**2. Giữ chunk 32 KiB (E6).** Quét chunk từ 32 KiB tới 8 MiB, tệp 100 MiB, RTT 20 ms:

| Chunk | Tổng (ms) | CPU-giây/GiB | P95 chờ chunk | RSS receiver |
|---|---|---|---|---|
| 32 KiB | 9 014 | 32,89 | 6,7 ms | 34,7 MiB |
| 64 KiB | 9 007 | 31,35 | 15,3 ms | 34,7 MiB |
| 256 KiB | 9 005 | 31,21 | 74,6 ms | 34,7 MiB |
| 1 MiB | 9 005 | 30,92 | 339 ms | 34,7 MiB |
| 4 MiB | 9 014 | 31,14 | 1 386 ms | 39,6 MiB |
| 8 MiB | 9 026 | 31,94 | 2 789 ms | 62,7 MiB |

- Tổng thời gian không phân biệt được ở mọi cỡ chunk.
- Chunk lớn chỉ giảm CPU 5–6%, vừa chạm ngưỡng 5%.
- Đổi lại, khoảng chờ giữa hai chunk tăng tới 400 lần, thanh tiến trình nhảy thô hơn, và một lần ngắt làm mất nhiều dữ liệu hơn khi chạy lại. Từ 4 MiB, RSS của receiver còn tăng.
- Vì vậy giữ 32 KiB, đúng chunk của croc v11.

**3. Giữ 4 stream mặc định; dùng N kết nối khi mạng mất gói (E5).**
- Khi không mất gói, N từ 1 tới 32 cho cùng goodput, và CPU gần như nhau: 73,5 CPU-giây/GiB ở N = 1, 74,2 ở N = 4, 75,9 ở N = 32. E3 và E5 tốn CPU hơn E2 vì relay cũng tắt GSO.
- Khi mất gói 1%, chế độ N kết nối có sẵn (`--experiment-conn-per-stream`) nhanh gấp 3,7 lần chế độ mặc định ở N = 4.
- Chế độ này không làm mặc định vì hai lý do. Nó bỏ nguyên tắc một kết nối mỗi client (H6). Nó cũng tốn thêm CPU khi N lớn: 94,3 so với 75,9 CPU-giây/GiB ở N = 32, không mất gói.
- Đợt 17/12 giải quyết điểm này theo cách khác: vẫn một kết nối, nhưng bộ điều khiển tắc nghẽn giả lập 4 luồng Reno và không giảm tốc vì mất gói ngẫu nhiên (`speed-1712.md`).

**4. Cửa sổ flow control (`quic-params.md` §2).** Cửa sổ đủ cho đường trễ cao: ở RTT 300 ms, croc-quic đạt 88,3 Mbit/s, trong khi iperf3 TCP trên cùng đường chỉ đạt 66,7 Mbit/s (`batch.json` của E2, `verification`).

**5. Lab.** Lần chẩn đoán đầu tiên tìm ra các lỗi của môi trường đo, không phải của croc-quic (mục 4.4, `quic-params.md` §4.1). Các lỗi đó được sửa trước khi chạy chiến dịch.

## 8. Hạn chế

**Môi trường đo.**

- Lab là ba namespace trong một máy ảo EC2, không phải ba máy thật. Các nút chia nhau bộ nhớ, đĩa và CPU của máy đó. E7 đo trên veth, nên kết quả về offload chỉ nói về đường xử lý phần mềm của kernel.
- **CPU dùng chung.** Máy EC2 chỉ có 2 vCPU, là hai luồng của cùng một nhân vật lý, và đó là cấu hình lớn nhất có được cho dự án. Lab thiết kế cho mỗi nút 2 CPU riêng. Ở đây sender, relay và receiver dùng chung cả hai vCPU, nên một nút bận CPU làm chậm cả hai nút kia. Bất lợi này nặng hơn với QUIC, vì relay của nó mã hóa lại mọi gói.
  - Không ô nào vượt ngưỡng đánh dấu (CPU cả máy bận ≥ 90%, trung vị).
  - Nhưng croc-quic bận 79% ở E4 1000 Mbit/s và 89,7% ở E7, nên goodput ở 1 Gbit/s được đọc là giới hạn CPU của máy đo (mục 5.5).
- Máy "flex" của EC2 không bảo đảm toàn bộ CPU mọi lúc. Steal được ghi theo từng lượt (`host_cpu.steal_pct`).
- Trên laptop, receiver thỉnh thoảng đứng hình khi ghi tệp, vì luồng ghi chờ khóa inode hoặc đĩa VHDX khựng (`quic-params.md` §4.1 (d)). Chưa rõ hiện tượng này có xảy ra trên đĩa EBS của máy EC2 hay không. Hai hệ thống ghi tệp theo cùng một cách, nên đều có thể gặp. Kết quả dựa trên median, ít nhạy với vài lượt chậm.
- RSS đỉnh của sender và receiver trong dữ liệu chiến dịch lấy từ `wait4` và chỉ là cận trên (không bao giờ dưới khoảng 30 MiB của bản fork từ harness Python). AC-8 đo RAM riêng bằng `VmHWM`.
- CPU-giây của sender và receiver gồm cả các lệnh bọc (`systemd-run`, `ip netns exec`, `setpriv`, `env`) trước khi `exec` croc. Phần này như nhau ở hai hệ thống.

**So sánh hai hệ thống.**

- Điều khiển tắc nghẽn khác nhau: TCP dùng CUBIC của kernel, còn quic-go v0.66.0 chỉ có Reno (hệ số giảm 0,7, hybrid slow start, pacing). Chênh lệch dưới mất gói (E3, E5) gồm cả khác biệt giữa hai thuật toán, không chỉ khác biệt giữa TCP và QUIC.
- ACK: quic-go gửi ACK sau mỗi 2 gói cần ACK, hoặc sau tối đa 25 ms. ACK được sinh ở user space, và quic-go v0.66.0 chưa hỗ trợ ACK_FREQUENCY. TCP dùng delayed ACK và GRO của kernel. Ở bản đầu, quic-go dùng UDP GSO khi gửi nhưng không dùng UDP GRO khi nhận. Đây là một nguồn chi phí CPU mà [P2] chỉ ra; bản vá ngày 17/12 thêm UDP GRO (`speed-1712.md`, thay đổi 7).
- Relay của croc-quic kết thúc hai kết nối QUIC, nên phải giải mã rồi mã hóa lại mọi gói. Relay TCP của croc v11 chỉ chép byte.
- Flow control: qua TCP, bộ đệm socket (vài MiB) nhận dữ liệu khi ứng dụng chưa đọc. Qua QUIC, một stream chỉ nhận tới cửa sổ flow control (512 KiB lúc đầu). Một test có sẵn của croc gửi 1 MiB trước khi đầu kia đọc đã bị treo vì điều này (`benchmark/results/ci/20261214-tcp-flowcontrol-hang/README.md`).

**Phạm vi.**

- Một số ô của E1, E3, E5 và E8 chạy ít lượt hơn đặc tả, hoặc với tệp nhỏ hơn (mục 4.3).
- Chỉ đo một máy; chưa có mạng thật giữa ba máy.

## 9. Hướng phát triển

- **Thanh tiến trình:** bỏ fsync sau mỗi lần vẽ khi stderr là tệp (thư viện `schollz/progressbar` v3.19.1). Lỗi này làm cả hai bản croc đứng hình khi chạy dưới systemd hoặc trong CI.
- **Stateless reset:** bật `StatelessResetKey` với khóa giữ nguyên qua các lần relay khởi động lại, để client biết relay đã chết ngay thay vì chờ idle timeout 30 s (`docs/rfc-compliance.md`, dòng 20).
- **Mất gói:** đã làm ngày 17/12 bằng cách giả lập 4 luồng Reno trong một kết nối và không giảm tốc vì mất gói ngẫu nhiên (`speed-1712.md`). Việc còn lại là chia băng thông công bằng hơn: bản cuối chiếm 76–85 % khi tranh với 4 luồng TCP. BBR đã thử và không nhanh hơn cách này.
- **Giảm CPU của relay:** relay chiếm 43% CPU của croc-quic bản đầu. UDP GRO và lô GSO lớn hơn đã giảm một phần (`speed-1712.md`, OPT7). Phần còn lại là giải mã rồi mã hóa lại mọi gói, không bỏ được khi relay kết thúc hai kết nối QUIC.
- **Nhiều tệp nhỏ (D6):** đã làm ngày 17/12 bằng cách gửi liền mạch nhiều tệp (`speed-1712.md`, thay đổi 6).
- **ACK thưa hơn:** dùng ACK_FREQUENCY khi quic-go hỗ trợ, để giảm chi phí CPU ở phía nhận.
- **Kiểm thêm:** test chờ quá idle timeout (dòng 18 của bảng RFC), test migration do client khởi xướng, đăng ký ALPN.

## 10. Tái lập

```bash
# Build và CI (AC-1)
benchmark/harness/build-binaries.sh
benchmark/ci/run-ci.sh

# Nghiệm thu trong lab
sudo python3 benchmark/acceptance/acceptance.py AC-2 AC-3 AC-4 AC-5
python3 benchmark/acceptance/quic_pcap_check.py
sudo python3 benchmark/acceptance/acceptance.py AC-6-lab AC-8-lab

# Chiến dịch, thống kê, biểu đồ
sudo benchmark/harness/campaign.sh E2 E5 E3 E7 E4 E8 E1 E6
#   (trên máy lab AWS: harness/server-driver.sh chạy AC-6-lab, AC-8-lab rồi đúng lệnh trên;
#    hàng đợi cq-queue, harness/server_queue.py, chạy tiếp mọi việc còn thiếu, cả sau khi máy khởi động lại)
python3 benchmark/analysis/analyze.py E1 E2 E3 E4 E5 E6 E7 E8
python3 benchmark/analysis/plots.py E1 E2 E3 E4 E5 E6 E7 E8
```

Yêu cầu và biến môi trường ở `benchmark/README.md`.

## Tài liệu tham khảo

Danh sách tác giả đầy đủ và bản đã đọc của hai bài báo ở `docs/research/literature-review.md`, mục Tài liệu tham khảo.

- **[P1]** A. Langley et al. 2017. The QUIC Transport Protocol: Design and Internet-Scale Deployment. In *Proceedings of SIGCOMM '17*, 183–196. ACM. https://doi.org/10.1145/3098822.3098842
- **[P2]** X. Zhang et al. 2024. QUIC is not Quick Enough over Fast Internet. In *Proceedings of the ACM Web Conference 2024 (WWW '24)*, 2713–2722. ACM. https://doi.org/10.1145/3589334.3645323
- RFC 9000, *QUIC: A UDP-Based Multiplexed and Secure Transport*. https://www.rfc-editor.org/rfc/rfc9000
- RFC 9001, *Using TLS to Secure QUIC*. https://www.rfc-editor.org/rfc/rfc9001
- RFC 9002, *QUIC Loss Detection and Congestion Control*. https://www.rfc-editor.org/rfc/rfc9002
- RFC 9308, *Applicability of the QUIC Transport Protocol*. https://www.rfc-editor.org/rfc/rfc9308
- quic-go, thẻ v0.66.0 (commit d08d866). https://github.com/quic-go/quic-go/tree/v0.66.0
