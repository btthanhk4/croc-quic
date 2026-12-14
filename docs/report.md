# Báo cáo croc-quic: thay TCP bằng QUIC trong croc v11.7.2

> **Trạng thái:** bản nháp, viết trong lúc chiến dịch đo E1–E8 đang chạy. Mục 5 (kết quả theo giả thuyết) và mục 7 (tối ưu có căn cứ) sẽ được điền khi có số liệu. Mọi con số trong báo cáo trỏ được tới một tệp trong `benchmark/results/`.

## 1. Tóm tắt

*(Viết sau khi có kết quả chiến dịch.)*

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

Đặc tả yêu cầu dừng ở P4 chờ người hướng dẫn duyệt thiết kế. Lần duyệt này chưa có (`docs/progress.md`, mục P4).

## 4. Phương pháp đo

### 4.1. Lab

Đặc tả dùng Docker Compose. Lab của dự án dựng bằng ba network namespace nối với nhau bằng veth, do harness điều khiển trực tiếp (`benchmark/README.md`, mục Lab). Lab ban đầu chạy trên WSL2 của một laptop, để đường dữ liệu không đi qua VM, bridge và NAT của Docker Desktop. Mọi batch đo trên laptop đã bị loại (mục 4.4), và chiến dịch chạy trên một máy EC2.

```text
cq-snd [10.10.1.1] ==net-a== [10.10.1.2] cq-rly [10.10.2.2] ==net-b== [10.10.2.1] cq-rcv
```

- Mỗi nút chạy trong một systemd scope với `MemoryMax=2G`. Trên máy EC2, ba nút dùng chung 2 vCPU của máy (mục 8).
- netem đặt trễ RTT/4 trên cả bốn chiều. Mất gói và giới hạn băng thông chỉ đặt trên chiều relay → receiver, là nút cổ chai duy nhất. Hàng đợi netem 25.000 gói.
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

## 5. Kết quả theo giả thuyết

*(Chờ số liệu chiến dịch. Mỗi giả thuyết sẽ có bảng median kèm CI 95%, chênh lệch Δ và kết luận theo quy tắc ở 4.3, cùng biểu đồ ở `benchmark/plots/`.)*

| Giả thuyết | Thí nghiệm | Kết quả |
|---|---|---|
| H1: thiết lập phiên nhanh hơn, chênh lệch tăng theo RTT | E2 (E1, E8 phụ) | chờ |
| H2: ở RTT ≥ 50 ms, QUIC 4 stream không chậm hơn TCP 4 kết nối | E2 | chờ |
| H3: ở mất gói ≥ 1%, QUIC có thể thua vì chỉ có một cwnd | E3, E5 | chờ |
| H4: ở mất gói 1%, chờ chunk P95 với 4 stream thấp hơn với 1 stream | E5 | chờ |
| H5: QUIC tốn nhiều CPU mỗi GiB hơn; ở 1 Gbit/s CPU có thể là nút cổ chai | E4, E7 | chờ |
| H6: relay cần 1 cổng UDP thay vì 5 cổng TCP; mỗi client giữ 1 kết nối | AC-3 | đạt: relay chỉ nghe UDP 9009; mỗi client đúng 1 socket UDP; 0 socket TCP (`benchmark/results/acceptance/AC-3/result.json`) |

## 6. Nghiệm thu

| AC | Kết quả | Bằng chứng |
|---|---|---|
| AC-1 | CI xanh: gofmt, vet, staticcheck, build, `go test ./...`, `go test -race ./...`, 0 data race. Build từ Dockerfile, với image gốc ghim bằng digest: đạt; `docker compose` truyền 20 MiB qua relay, hash khớp | `benchmark/results/ci/20261214-131544/`; `acceptance/AC-1-docker/` |
| AC-2 | đạt: 0 gói TCP trên mọi giao diện của lab | `benchmark/results/acceptance/AC-2/` |
| AC-3 | đạt | `acceptance/AC-3/` |
| AC-4 | đạt: chỉ mở UDP 9009, truyền thành công, hash khớp | `acceptance/AC-4/` |
| AC-5 | đạt: chặn UDP 9009, sender thoát mã 1 sau 5,2 s, thông báo nêu UDP và QUIC, 0 gói SYN | `acceptance/AC-5/` |
| AC-6 | đạt. Test Go đạt. Trong lab trên máy EC2: tệp 5 GiB có SHA-256 khớp; ngắt ở khoảng 50% bằng kill receiver, kill relay hoặc Ctrl-C, chạy lại cùng mã thì chỉ chuyển phần còn thiếu và hash khớp; receiver thoát 0,10 s sau Ctrl-C ở sender | CI ở trên; `acceptance/AC-6-lab/` |
| AC-7 | đạt (test Go) | CI ở trên |
| AC-8 | đạt. goleak và fd: đạt (test Go). VmHWM khi gửi 5 GiB so với 100 MiB: sender 1,008 lần, receiver 1,016 lần (ngưỡng 1,2); fd của relay về đúng mức nghỉ | CI ở trên; `acceptance/AC-8-lab/` |
| AC-9 | chờ chiến dịch | |
| AC-10 | bảng ánh xạ đủ dòng; cột kết quả điền dần | `docs/research/paper-to-implementation.md` |

Tuân thủ RFC: `docs/rfc-compliance.md`.

## 7. Tối ưu có căn cứ

*(Chờ số liệu chiến dịch: pprof của E7, chọn kích thước chunk từ E6, qlog ở những điểm QUIC kém baseline.)*

## 8. Hạn chế

**Môi trường đo.**

- Lab là ba namespace trong một máy ảo EC2, không phải ba máy thật. Các nút chia nhau bộ nhớ, đĩa và CPU của máy đó. E7 đo trên veth, nên kết quả về offload chỉ nói về đường xử lý phần mềm của kernel.
- **CPU dùng chung.** Máy EC2 chỉ có 2 vCPU, là hai luồng của cùng một nhân vật lý, và đó là cấu hình lớn nhất có được cho dự án. Lab thiết kế cho mỗi nút 2 CPU riêng. Ở đây sender, relay và receiver dùng chung cả hai vCPU, nên một nút bận CPU làm chậm cả hai nút kia. Ở tốc độ cao (E4 ở 500 và 1000 Mbit/s, E7 ở 1 Gbit/s), goodput đo được là giới hạn CPU của máy, không phải của giao thức. Bất lợi này nặng hơn với QUIC, vì relay của nó mã hóa lại mọi gói. Những ô có CPU cả máy bận ≥ 90% (trung vị) được đánh dấu trong `summary.md`, và không được dùng để kết luận về giao thức.
- Máy "flex" của EC2 không bảo đảm toàn bộ CPU mọi lúc. Steal được ghi theo từng lượt (`host_cpu.steal_pct`).
- Trên laptop, receiver thỉnh thoảng đứng hình khi ghi tệp, vì luồng ghi chờ khóa inode hoặc đĩa VHDX khựng (`quic-params.md` §4.1 (d)). Chưa rõ hiện tượng này có xảy ra trên đĩa EBS của máy EC2 hay không. Hai hệ thống ghi tệp theo cùng một cách, nên đều có thể gặp. Kết quả dựa trên median, ít nhạy với vài lượt chậm.
- RSS đỉnh của sender và receiver trong dữ liệu chiến dịch lấy từ `wait4` và chỉ là cận trên (không bao giờ dưới khoảng 30 MiB của bản fork từ harness Python). AC-8 đo RAM riêng bằng `VmHWM`.
- CPU-giây của sender và receiver gồm cả các lệnh bọc (`systemd-run`, `ip netns exec`, `setpriv`, `env`) trước khi `exec` croc. Phần này như nhau ở hai hệ thống.

**So sánh hai hệ thống.**

- Điều khiển tắc nghẽn khác nhau: TCP dùng CUBIC của kernel, còn quic-go v0.66.0 chỉ có Reno (hệ số giảm 0,7, hybrid slow start, pacing). Chênh lệch dưới mất gói (E3, E5) gồm cả khác biệt giữa hai thuật toán, không chỉ khác biệt giữa TCP và QUIC.
- ACK: quic-go gửi ACK sau mỗi 2 gói cần ACK, hoặc sau tối đa 25 ms. ACK được sinh ở user space, và quic-go v0.66.0 chưa hỗ trợ ACK_FREQUENCY. TCP dùng delayed ACK và GRO của kernel. quic-go dùng UDP GSO khi gửi nhưng không dùng UDP GRO khi nhận. Đây là một nguồn chi phí CPU mà [P2] chỉ ra.
- Relay của croc-quic kết thúc hai kết nối QUIC, nên phải giải mã rồi mã hóa lại mọi gói. Relay TCP của croc v11 chỉ chép byte.
- Flow control: qua TCP, bộ đệm socket (vài MiB) nhận dữ liệu khi ứng dụng chưa đọc. Qua QUIC, một stream chỉ nhận tới cửa sổ flow control (512 KiB lúc đầu). Một test có sẵn của croc gửi 1 MiB trước khi đầu kia đọc đã bị treo vì điều này (`benchmark/results/ci/20261214-tcp-flowcontrol-hang/README.md`).

**Phạm vi.**

- Một số ô của E1, E3, E5 và E8 chạy ít lượt hơn đặc tả, hoặc với tệp nhỏ hơn (mục 4.3).
- Thiết kế chưa được người hướng dẫn duyệt ở cổng P4.
- Chỉ đo một máy; chưa có mạng thật giữa ba máy.

## 9. Hướng phát triển

- **Thanh tiến trình:** bỏ fsync sau mỗi lần vẽ khi stderr là tệp (thư viện `schollz/progressbar` v3.19.1). Lỗi này làm cả hai bản croc đứng hình khi chạy dưới systemd hoặc trong CI.
- **Stateless reset:** bật `StatelessResetKey` với khóa giữ nguyên qua các lần relay khởi động lại, để client biết relay đã chết ngay thay vì chờ idle timeout 30 s (`docs/rfc-compliance.md`, dòng 20).
- **Xen kẽ chunk giữa các tệp (D6):** giúp trường hợp nhiều tệp nhỏ (E8).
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
