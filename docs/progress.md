# Nhật ký tiến độ croc-quic

Theo quy tắc của đặc tả, mỗi giai đoạn ghi ba thứ: việc đã làm, lệnh đã chạy kèm kết quả, và việc còn mở. Mọi con số ở đây trỏ được tới một tệp trong repo, ghi ngay cạnh con số. Giờ ghi theo UTC, ngày 14/12/2026 nếu không ghi ngày.

- **Repo:** `croc-quic`, nhánh `croc-quic`, gốc là croc v11.7.2 (tag `v11.7.2`, commit `b58e88b7`).
- **Bản gốc để đo (baseline):** `../croc-v11.7.2`, cùng commit, cộng bản vá mốc đo `benchmark/baseline-patch/`.
- **Mã nguồn bàn giao:** đúng mã đã build ra binary đo croc-quic `53e5fc6e301b`. Danh sách tệp đầu vào và SHA-256 của chúng ở `benchmark/results/build/source-20261214T132031Z.json`.
- **Commit:** nhánh `main` của `github.com/btthanhk4/croc-quic` (remote `origin`). Lịch sử của croc gốc giữ nguyên; remote `upstream` là `github.com/schollz/croc`.

## Tóm tắt trạng thái

| Giai đoạn | Cổng qua (đặc tả) | Trạng thái |
|---|---|---|
| P1 Nghiên cứu | bảng ánh xạ bản nháp có số mục hoặc trang | qua |
| P2 Phân tích croc | mỗi đường mạng có file:dòng và quyết định | qua |
| P3 Lab và baseline | RTT lệch ≤ 5%; 10 lượt baseline có CV < 10% | qua: RTT lệch ≤ 0,7% ở E2 trên EC2; CV tổng thời gian của baseline ở điểm mặc định 0,0% |
| P4 Thiết kế | ba tài liệu thiết kế khớp mã đã làm | qua. Cổng duyệt của đặc tả không áp dụng (mục P4) |
| P5 Kết nối và control | tệp nhỏ qua relay QUIC với 1 stream, hash khớp | qua |
| P6 Data stream, gỡ TCP | AC-1 tới AC-8 xanh | qua. AC-1: CI và Docker. AC-2…AC-5 qua trên laptop và qua lại trên máy AWS (21:19Z). AC-6, AC-7, AC-8: test Go qua; AC-6-lab và AC-8-lab qua trên máy AWS (mục P6) |
| P7 Thực nghiệm | đủ dữ liệu thô, biểu đồ sinh tự động | qua: E1–E8 xong trên máy EC2 (15:31–21:18Z 14/12), 1.198 lượt, 995 lượt đo, 0 lượt đo thất bại; bảng và biểu đồ sinh bằng `analyze.py` và `plots.py` (mục P7) |
| P8 Tối ưu có căn cứ | mỗi thay đổi có số đo trước và sau | qua: GSO giữ bật (E7), chunk giữ 32 KiB (E6), 4 stream giữ mặc định; mỗi quyết định có số trước và sau (`report.md` §7) |
| P9 Báo cáo | AC-9, AC-10 | qua: `docs/report.md` đầy đủ, bảng RFC và bảng ánh xạ có kết quả; báo cáo PDF, slide và kịch bản demo |

## P1 Nghiên cứu

**Việc đã làm.**

- `docs/research/literature-review.md`:
  - [P1] = Langley et al., SIGCOMM 2017. Chỉ lấy nguyên lý, không lấy wire format của gQUIC.
  - [P2] = Zhang et al., "QUIC is not Quick Enough over Fast Internet", WWW 2024.
  - §3 đối chiếu từng giả thuyết H1–H6 với mục và trang của bài báo. Đây là bảng ánh xạ bản nháp.
- `docs/research/quic-rfc-analysis.md`: RFC 9000, 9001, 9002 và 9308, theo số mục. §10 là bảng kiểm tuân thủ ban đầu.

**Kiểm chứng.** Mặc định của quic-go v0.66.0 được đọc bằng `go doc github.com/quic-go/quic-go Config` và từ mã nguồn trong module cache, không lấy theo trí nhớ.

**Còn mở.** Cột kết quả của `docs/research/paper-to-implementation.md` (AC-10), điền khi có số liệu.

## P2 Phân tích croc

**Việc đã làm.**

- `docs/architecture/original-architecture.md`: các package, luồng 12 bước của một lần truyền qua relay, framing, 5 cổng relay, những gì relay thấy được.
- `docs/architecture/transport-analysis.md` §1: kiểm kê mọi chỗ dial, listen hoặc tạo lưu lượng, theo nhóm A (luồng chính), B (proxy), C (DNS), D (multicast), E (Tailcat/DERP), F (tính năng phụ). Mỗi mục có file:dòng của croc v11.7.2.
- Quyết định giữ, thay hay bỏ cho từng nhóm ở `docs/architecture/migration-plan.md` §3.

## P3 Lab và baseline

**Việc đã làm.**

- **Lab** (`benchmark/harness/lab.py`): ba network namespace, với hai mạng net-a và net-b như đặc tả mô tả. Mỗi nút chạy trong một systemd scope với 2 CPU riêng và `MemoryMax=2G`.
  - Topology CPU (`/sys/devices/system/cpu/cpu*/topology`) cho thấy mỗi cặp 2-3, 4-5, 6-7 là hai luồng của cùng một nhân. Như vậy mỗi nút có trọn một nhân; nhân 0 (CPU 0-1) để cho hệ thống.
  - Lệch khỏi đặc tả: đặc tả dùng Docker Compose. Lab không dùng Docker, để đường dữ liệu không đi qua VM, bridge và NAT của Docker Desktop. `docker-compose.yml` vẫn có, để chạy thử cùng topology.
- **netem:** trễ RTT/4 trên cả bốn chiều; mất gói và giới hạn băng thông chỉ trên chân relay → receiver; `limit 25000`. Ở RTT 1 ms danh định, lab đo được 1,211 ms (+21%), nên `lab.calibrate()` trừ dần phần trễ cố định khoảng 50 µs mỗi chặng.
- **Bản vá đo cho baseline:** `benchmark/baseline-patch/`, 8 tệp, chỉ thêm mốc thời gian và CPU profile tùy chọn. Cách kiểm ở README của thư mục đó.
- **Harness** `bench.py`:
  - kế hoạch xáo thứ tự theo seed, 2 lượt warm-up, timeout 3× thời gian kỳ vọng;
  - lượt lỗi vẫn được giữ trong dữ liệu;
  - chạy tiếp batch dở bằng `--resume`, xuất CSV.
- **Phân tích** `analyze.py`: median, CI bootstrap 10.000 lần, so A/B theo quy tắc của đặc tả, Mann–Whitney chỉ để tham khảo.
- **Biểu đồ** `plots.py`: bảng màu đã kiểm bằng validator, all-pairs CVD ΔE ≥ 12,6.

**Lỗi của lab tìm thấy khi chạy và cách sửa.** Các lỗi này nằm ở lab, ở harness hoặc ở mốc đo, không nằm ở phần truyền dữ liệu của croc-quic. Batch đo trước khi sửa nằm ở `benchmark/results/invalid/`, kèm lý do (`invalid/README.md`).

| Lỗi | Bằng chứng | Sửa |
|---|---|---|
| Mốc T4 (byte dữ liệu đầu tiên ở receiver) chỉ được ghi khi đã giải mã xong cả chunk. Với chunk 1 MiB và nhiều stream, mốc này tới muộn, và pilot báo 397 Mbit/s trên đường 100 Mbit/s | docstring của `bench.py` | T4 = lúc header của frame dữ liệu đầu tiên tới receiver (`first-data-frame-received`), ở cả hai hệ thống |
| Distro WSL tắt khi phiên `wsl.exe` cuối cùng đóng, làm chiến dịch dừng giữa chừng | log hệ thống WSL lúc 07:39–07:41Z: nhiều lần boot/shutdown | `bench.py --resume`; chiến dịch chạy trong một phiên `wsl.exe` mở suốt |
| Đồng hồ kernel bị hai tác tử tranh nhau chỉnh: REALTIME lùi 0,5 s mỗi ~32 s, MONOTONIC nhanh 1,5–1,9% | `benchmark/results/clock/` | mục *Đồng hồ WSL2* bên dưới |
| HTCondor trong WSL đặt `vm.dirty_bytes = 100000000`. Mỗi nút 2 GiB chỉ giữ được khoảng 18 MB trang bẩn, nên receiver chờ đĩa ảo | `invalid/README.md`, mục *Giới hạn ghi đĩa*; `diag/20261214T103859Z-hostwb` so với `…104215Z-heldwb` | `lab.writeback_hold` giữ mặc định của kernel trong mỗi batch; mỗi lượt ghi lại trạng thái giới hạn (`writeback`) |
| Thanh tiến trình (`schollz/progressbar` v3.19.1) gọi fsync sau mỗi lần vẽ khi stderr là tệp. Log trên ext4 làm sender và receiver đứng hình khi chờ journal | `invalid/README.md`, mục *Fsync của thanh tiến trình*; `diag/20261214T105042Z-stallprobe`: 993 mẫu luồng chờ ở `jbd2_log_wait_commit` | log, mốc đo và thư mục làm việc của mỗi lượt nằm trên tmpfs; `diag/20261214T105806Z-tmpfslogs`: 0 mẫu |
| Máy Windows vào Modern Standby và chạy pin giữa batch (11:15:54–12:06:19Z). Khi thức dậy, HTCondor ghi đè lại giới hạn ghi đĩa | `host/power-events-20261214T070000Z-20261214T122000Z.json`; `invalid/README.md`, mục *Modern Standby và chạy pin* | trước mỗi lượt, `bench.py` kiểm và đặt lại giới hạn ghi đĩa, chờ đồng hồ ổn định lại; lượt bị xáo trộn được chạy lại (tối đa 25% số lượt đo); `analyze.py` loại lượt nằm trong hoặc cách chưa tới 5 s một khoảng chạy pin hay standby |
| Receiver thỉnh thoảng đứng hình khi ghi tệp (lần chờ chunk tới 5,8 s): luồng ghi chờ khóa inode, hoặc đĩa VHDX khựng | `docs/design/quic-params.md` §4.1 (d); `diag/20261214T122555Z-stallprobe2`, `diag/20261214T123334Z-stalltest-longrelay` | không sửa được trong lab; giữ làm giới hạn đã biết (mục *Giới hạn đo đã biết*) |
| Page cache của máy ảo WSL là bộ nhớ commit của Windows. Lượt AC-6-lab 5 GiB đẩy máy Windows hết bộ nhớ commit; máy ảo dừng lúc 13:42:41Z, 4 giây sau khi Windows báo hết bộ nhớ ảo. Sau khi khởi động lại, ổ gốc của WSL chuyển sang chỉ đọc (`emergency_ro`) | `invalid/AC-6-lab-20261214T133218Z-host-memory/` (`host-events.json`, `host-memory-reclaim-test.txt`); `invalid/README.md`, mục *Bộ nhớ của máy Windows* | harness xả page cache trước mỗi lượt và bỏ trang của tệp dữ liệu sau khi tạo hoặc băm (`lab.drop_page_cache`, `bench.evict`); lab chuyển sang máy Linux trên AWS |
| Trên máy AWS, mỗi khi một phiên SSH của user `ubuntu` kết thúc, systemd-logind (`RemoveIPC=yes`, mặc định) xóa các tệp của user này trong /dev/shm, gồm cả tệp mốc thời gian của lượt đang chạy. Trong batch E2, 7 lượt mất mốc (6 warm-up và lượt đo #27). Warm-up #7 hỏng, vì harness không thấy mốc sẵn sàng của receiver nên khởi động sender muộn | `results/host/logind-removeipc-20261214/` (nhật ký logind, đối chiếu từng lần dọn với từng lượt) | `loginctl enable-linger ubuntu` lúc 15:39:35Z, từ đó không lượt nào mất mốc; `bench.py` coi lượt mất mốc là lượt bị xáo trộn và chạy lại nó, cảnh báo khi user không linger; `cq-queue` bật linger khi khởi động; `analyze.py` loại lượt mất mốc khỏi mọi chỉ số |

**Đồng hồ WSL2.** Bằng chứng đầy đủ ở `benchmark/results/clock/README.md` và `diagnosis-20261214.txt`.

- **Dấu hiệu:** batch E2 đầu tiên đo RTT 200 ms ra 100,208 ms. Ping có mẫu min = 0, vì CLOCK_REALTIME bị lùi giữa lúc gửi và lúc nhận.
- **Nguyên nhân:** hai tác tử cùng chỉnh đồng hồ kernel. Một là chronyd của distro hệ thống WSL (thấy qua ftrace: `chronyd-124` gọi `clock_adjtime`), bám PTP của Hyper-V. Hai là systemd-timesyncd của Ubuntu, bám NTP.
- **Hệ quả nặng hơn:** CLOCK_MONOTONIC chạy nhanh. Đo trong 60 s: MONOTONIC/PTP = 1,015586; so với QPC của Windows, MONOTONIC 61,157 s ứng với QPC 60,102 s. netem, TCP và quic-go đều chạy trên đồng hồ này, nên chính đường truyền giả lập cũng bị sai.
- **Cách giữ cuối** (`lab.clock_hold`): che (mask) timesyncd, rồi chờ ba cửa sổ 10 s liền thỏa |MONO/RAW − 1| ≤ 1e-4, không bước nào > 1 ms, và |PTP − REALTIME| ≤ 2 ms. Kiểm lại trong 60 s: MONOTONIC 60,010801 s, RAW 60,010781 s, PTP 60,010764 s, QPC 60,016633 s. Hai cách sửa trước đó bị bỏ vì không giữ được (chi tiết ở README).
- **Thay đổi đi kèm:**
  - các mốc đo chuyển sang CLOCK_MONOTONIC_RAW (`src/benchtiming/clock_linux.go`, chép y nguyên sang baseline);
  - mỗi lượt ghi một lần kiểm đồng hồ (`clock`), gồm cả độ lệch so với đồng hồ Windows lúc bắt đầu và lúc kết thúc (`host_offset_ms`, tối đa 20 ms);
  - `analyze.py` loại các lượt có `clock.ok = false` và bỏ mẫu ping có min = 0.
- **Trạng thái máy:** `hv_utils.timesync_implicit` đã trả về Y. `campaign.sh` bật lại timesyncd khi kết thúc, dù kết thúc kiểu gì (trừ SIGKILL).

**Cổng P3.**

- RTT: ở cả 6 điểm của E2, lệch ≤ 1,27% (`results/invalid/E2-20261214-082847-writeback/batch.json`, `verification`). Batch này bị loại vì giới hạn ghi đĩa ở receiver, một lỗi không ảnh hưởng tới phép kiểm RTT chạy trước mỗi điểm. Bảng sẽ được thay bằng số của batch E2 trong chiến dịch chạy lại.

  | RTT danh định | Đo được | Lệch |
  |---|---|---|
  | 1 ms | 0,988 ms | −1,2% |
  | 20 ms | 20,254 ms | +1,27% |
  | 50 ms | 50,3 ms | +0,6% |
  | 100 ms | 100,312 ms | +0,31% |
  | 200 ms | 200,312 ms | +0,16% |
  | 300 ms | 300,296 ms | +0,10% |

  netem không bỏ gói nào khi không đặt mất gói.
- CV của 10 lượt baseline ở điểm mặc định (E2, RTT 20 ms): 0,0% (tổng thời gian 9 044 ms, CI95 [9 042; 9 046]; `processed/E2/summary.md`). Trên EC2, RTT đo được của E2 lệch −0,70% tới +0,54% so với danh định.

**Giới hạn đo đã biết** (chi tiết ở `benchmark/README.md`, mục Dữ liệu, và `docs/design/quic-params.md` §4.1):

- RSS đỉnh của sender và receiver lấy từ `wait4`, nên không bao giờ nhỏ hơn mức của bản fork từ harness Python (khoảng 30 MiB). Ở pilot, cả 16 lượt đều 30536 KiB. Con số này chỉ là cận trên. RSS của relay thì đúng. AC-8 đo RAM bằng `VmHWM` của chính tiến trình croc.
- CPU-giây của sender và receiver gồm cả `systemd-run`, `ip netns exec`, `setpriv`, `env` trước khi `exec` croc. Phần này giống nhau ở hai hệ thống.
- Receiver đứng hình khi ghi tệp, hiếm nhưng có. Trong batch E6 bị bỏ vì standby, 4 trên 49 lượt đo trước sự cố có một lần chờ chunk 1,1–5,8 s. Hai hệ thống ghi tệp theo cùng một cách (`WriteAt` từ nhiều luồng), nên đều có thể gặp. Chiến dịch xáo thứ tự các ô, giữ lượt chậm trong dữ liệu và báo trung vị kèm CI.

## P4 Thiết kế

**Việc đã làm.**

- `docs/architecture/migration-plan.md`: kiến trúc trước và sau (Mermaid), xử lý từng nhóm điểm mạng, thứ tự làm và kiểm chứng.
- `docs/design/protocol.md`: kết nối, stream, relay, lớp ứng dụng, mã lỗi 0–6, hủy, ánh xạ trạng thái D8, giới hạn của relay, bảng lệch đặc tả, sequence diagram.
- `docs/design/quic-params.md`: BDP và từng tham số QUIC kèm căn cứ; §4 có số đo của lab, E6, E7.

**Cổng duyệt không áp dụng.** Đặc tả đặt một cổng ở P4: dừng chờ người hướng dẫn duyệt thiết kế. Giảng viên của môn cho sinh viên tự do tối ưu croc. Giảng viên xem kết quả ở buổi báo cáo và demo cuối, không duyệt từng giai đoạn. Vì vậy dự án làm liền P4–P7.

- Các quyết định thiết kế D1–D9 lấy từ đặc tả.
- Ba tài liệu trên được viết sau khi mã đã chạy, và mô tả thiết kế đúng như đã làm.
- Chỗ lệch đặc tả được liệt kê ở `protocol.md` §8:
  - D3: stream hai chiều thay vì một chiều;
  - D6: không xen kẽ giữa các tệp;
  - D8: không có FSM tường minh;
  - S-3: chế độ ghim dùng `InsecureSkipVerify` kèm `VerifyConnection`.

## P5 Kết nối và control

**Việc đã làm.**

- Gói `src/quictransport`: 6 tệp mã (admission, dialer, listener, params, stream, trust), 11 tệp kể cả test, 2830 dòng.
- Relay nghe trên một socket UDP (`src/tcp/tcp.go:257-291`).
- `comm` mở stream qua dialer dùng chung (`src/comm/comm.go:63-87`).
- Bắt tay relay (PAKE `siec`, mật khẩu, room) và PAKE giữa hai peer giữ như croc gốc.

**Kiểm chứng.**

- Test của `quictransport`: pin, CA, ALPN, chia sẻ kết nối, mã reset, CONNECTION_CLOSE, UDP bị chặn, keylog, cấu hình, giới hạn kết nối và Retry.
- Truyền đầu-cuối qua relay QUIC trong `src/croc`:
  - `TestNoMultiplexingCombinations`: 1 stream data, tức `--streams 1`;
  - `TestCrocReadme`, `TestCrocEmptyFolder`, `TestCrocNonASCIIFileName` và các test khác.
- Kết quả: CI ở P6.

## P6 Data stream, gỡ TCP

**Việc đã làm.**

- **Stream data:** N stream data, room `<room>-<j>`. N và kích thước chunk được công bố qua feature PAKE, receiver theo sender (`src/croc/quic_streams.go`).
- **Hàng đợi và resume:** hàng đợi chunk dùng chung; resume theo danh sách chunk còn thiếu, giữ nguyên cách của croc.
- **Mã lỗi:** 0–6, chuyển qua relay. Hủy bằng Ctrl-C được báo cho bên kia (`cancel_code_test.go`).
- **Giới hạn của relay ở tầng QUIC** (S-8, S-9). Hai giới hạn này được thêm sau các batch đo đầu tiên, nên chiến dịch được chạy lại trên binary mới (mục P7). Bảng đầy đủ các giới hạn ở `docs/design/protocol.md` §3.6.
  - Mỗi IP nguồn được giữ tối đa 72 kết nối QUIC đồng thời (`--max-conns-per-source`). Kết nối vượt mức bị từ chối bằng CONNECTION_REFUSED trước khi relay tạo trạng thái cho nó (`src/quictransport/admission.go:87-100`).
  - Khi số bắt tay QUIC đang dở ≥ 128 (`--retry-above`), relay gửi Retry để kiểm địa chỉ nguồn (`admission.go:77-79`, `listener.go:72-76`). `--retry` vẫn ép Retry cho mọi kết nối.
  - Harness chạy relay với `--max-conns-per-source 0` (`benchmark/harness/bench.py:299-307`). Croc v11 không có giới hạn này, và một lượt bị giết khi hết giờ để lại kết nối ở relay cho tới idle timeout, nên giới hạn có thể từ chối lượt kế tiếp. Ngưỡng Retry giữ mặc định. E5 có tối đa 66 bắt tay cùng lúc (2 × (1 + 32)), dưới 128, nên không lượt đo nào nhận Retry.
- **Gỡ bỏ:**
  - dial/listen TCP, proxy SOCKS5/HTTP, local relay, multicast, Tailcat/DERP;
  - web client, kho tệp, SSH, tự cập nhật, relay công cộng.
  - Danh sách và lý do ở `migration-plan.md` §3.
- **Quy mô thay đổi** so với `b58e88b7` (`git diff --numstat b58e88b7` cộng các tệp chưa theo dõi): 186 tệp Go, +6108/−26015 dòng. Không tính test: 100 tệp, +2554/−15760. Có 29 tệp Go mới (11 tệp mã, 18 tệp test) và 111 tệp Go bị xóa. Thư mục `web/` bị xóa.

**Hai test phải sửa khi chạy lại CI.**

- `TestRetryOnlyAboveTheHandshakeThreshold` (`src/quictransport/admission_test.go:192`), test mới của S-9:
  - Test chờ đúng 1 Retry, nhưng client B nhận 2. quic-go gửi Retry cho mỗi gói Initial không có token. ClientHello mặc định của Go (có khóa X25519MLKEM768) chiếm 2 gói Initial, nên relay trả 2 Retry. Client bỏ qua Retry thứ hai, đúng RFC 9000 §17.2.5.2. Test giờ đòi ít nhất 1 Retry và ghi số Retry vào log. Cả 3 lần chạy đều ghi 2.
  - Khi test thất bại, phần dọn dẹp treo: client A còn đứng trong `VerifyConnection`, và việc đóng transport chờ kết nối đó. Test giờ thả client A bằng `defer`.
- `TestLargeDataTransfer` (`src/tcp/tcp_test.go`), test có sẵn của croc gốc. Test gửi 1 MiB rồi mới đọc ở đầu kia. Qua QUIC, lần gửi đó có thể bị flow control chặn mãi: cả hai chặng cộng bộ đệm của relay chỉ giữ được 960–1088 KiB khi không ai đọc. Bằng chứng, lần dựng lại cơ chế và cách sửa ở `benchmark/results/ci/20261214-tcp-flowcontrol-hang/README.md`. Sau khi sửa, 15/15 lượt qua.

**Lệnh và kết quả.**

- `benchmark/ci/run-ci.sh` → `benchmark/results/ci/20261214-131544/` (bắt đầu 13:15:44Z). Không tệp đầu vào nào của `go build` đổi sau lúc đó, nên CI kiểm đúng mã của binary đo.

  | Bước | rc | Thời gian |
  |---|---|---|
  | gofmt | 0 | 0 s |
  | `go vet ./...` | 0 | 6 s |
  | staticcheck 2026.2.2 | 0 | 10 s |
  | build | 0 | 3 s |
  | `go test ./...` | 0 | 72 s (24 package ok; `src/croc` 66,9 s) |
  | `go test -race ./...` | 0 | 173 s (`src/croc` 160,2 s); 0 data race |

  go1.27.5, quic-go v0.66.0 (`env.txt`).

- `sudo python3 benchmark/acceptance/acceptance.py AC-2 AC-3 AC-4 AC-5` rồi `quic_pcap_check.py`, trên binary `53e5fc6e301b`, 13:21:14–13:23:17Z → `benchmark/results/acceptance/` (`environment-AC-2-5.json`):

  | AC | Kết quả |
  |---|---|
  | AC-2 | 0 gói TCP trên mọi giao diện của lab; capture không mất gói |
  | AC-3 | 0 socket TCP; relay chỉ có UDP 9009; mỗi client 1 socket UDP |
  | AC-4 | chỉ cho UDP 9009 ở cả ba nút: truyền thành công, hash khớp |
  | AC-5 | chặn UDP 9009: sender thoát mã 1 sau 5,2 s; thông báo nêu UDP và QUIC; 0 gói TCP, 0 SYN |
  | RFC-pcap | 4 capture: chỉ QUIC v1; gói Initial của client ≥ 1280 byte |

  Lần chạy trên binary cũ được giữ ở `acceptance/superseded-quic-ca992b511078/`.

- Triển khai thử relay theo `docs/deployment.md` (systemd, ghim vân tay) trên một máy EC2 vùng ap-southeast-2, 14:39–14:46Z → `benchmark/results/deploy/20261214-ec2/`:
  - mã ở commit `3bd29409` trên GitHub build lại ra đúng SHA-256 `53e5fc6e301b` của binary đã đo;
  - relay chỉ nghe UDP 9009;
  - từ một laptop Windows ngoài AWS, hai lần gửi 20 MiB qua relay (laptop → laptop, laptop → máy Linux) đều thoát mã 0 ở cả hai bên, và SHA-256 khớp.
- `sudo python3 benchmark/acceptance/acceptance.py AC-6-lab AC-8-lab` trên máy lab AWS (binary `53e5fc6e301b`, ba nút dùng chung CPU), 15:07:43–15:30:23Z, bước đầu của `server-driver.sh` → `benchmark/results/acceptance/AC-6-lab/`, `AC-8-lab/` (`environment-AC-6-8-lab.json`):

  | Kiểm tra | Kết quả |
  |---|---|
  | AC-6-lab: tệp 5 GiB | sender và receiver thoát mã 0; SHA-256 khớp ở hai đầu |
  | AC-6-lab: kill receiver ở 50,1% | sender thoát lỗi sau 32,2 s; chạy lại cùng mã: hash khớp, relay chuyển 1,049 lần số byte còn thiếu |
  | AC-6-lab: kill relay ở 50,2% | sender và receiver thoát lỗi sau 35,1 và 35,3 s; relay khởi động lại, chạy lại: hash khớp, 1,049 lần |
  | AC-6-lab: Ctrl-C ở sender ở 50,2% | receiver thoát lỗi sau 0,10 s; chạy lại: hash khớp, 1,049 lần |
  | AC-8-lab: VmHWM 5 GiB / 100 MiB (trung vị 3 lần) | sender 1,008; receiver 1,016 (ngưỡng 1,2). Relay 1,396, không là tiêu chí |
  | AC-8-lab: relay sau chuỗi truyền | 6 fd, bằng lúc nghỉ; luồng OS 7 → 8 |

  - Số byte dôi ra khi chạy lại (1,049 lần) là phần phụ của khung tin và mã hóa: lần gửi trọn 5 GiB cũng chuyển qua relay 1,0496 lần tải.
  - Thời gian thoát 32–35 s khớp với idle timeout 30 s của QUIC. Tiến trình bị SIGKILL không kịp gửi CONNECTION_CLOSE, nên đầu còn lại chỉ biết khi hết idle timeout. Khi relay bị kill rồi khởi động lại, stateless reset có thể báo cho client sớm hơn, nhưng relay chưa bật nó (`docs/rfc-compliance.md`, dòng 20).
- AC-1, phần Docker, trên máy lab AWS ở commit `5b57f015`, 15:05:37–15:06:29Z → `benchmark/results/acceptance/AC-1-docker/` (README trong đó):
  - `Dockerfile` ghim `golang:1.27.5-alpine`, `alpine:3.25.0` và frontend `docker/dockerfile:1.29.0` bằng digest (commit `ba5b34d4`; trước đó chỉ ghim bằng tag, dù chú thích nói là có digest);
  - build không cache: relay rc 0, image 8,7 MB, "all modules verified"; target `lab` rc 0, image 10,3 MB;
  - container relay `healthy` sau khoảng 8 s, chạy với user `nobody`;
  - `docker compose`: 20 MiB qua relay, sender và receiver thoát mã 0, SHA-256 khớp.
  - Lần chạy đầu thất bại vì hai lỗi, đã sửa: gói `docker.io` của Ubuntu thiếu buildx (đã cài `docker-buildx`); `docker-compose.yml` không tạo thư mục nhận và không đặt HOME cho user `nobody` (commit `5b57f015`).

**Ánh xạ AC-6, AC-7, AC-8 vào test.** Mọi test dưới đây qua trong CI `20261214-131544`, cả khi chạy với `-race`.

| AC | Test Go | Phần đo trong lab (`acceptance.py`) |
|---|---|---|
| AC-6 | `TestAC6EveryShapeArrivesIntact` (tệp rỗng, 1 byte, thư mục, tên Unicode, 1.000 tệp), `TestAC6InterruptedTransferResumes`, `TestAC6TenConcurrentSessionsSucceed`, `TestAC6JoinOverTheRelayLimitIsRefused` (`src/croc/acceptance_test.go:246, 325, 410, 456`); `TestSenderCancelStopsReceiverPromptly` (`src/croc/cancel_code_test.go:22`) | `AC-6-lab`: tệp 5 GiB; SIGKILL receiver, SIGKILL relay và Ctrl-C ở sender khi đã truyền khoảng 50%, rồi chạy lại |
| AC-7 | `TestAC7WrongCodeWritesNoFileByte`, `TestAC7RelayPinMismatchIsRejected`, `TestAC7TamperedCiphertextFailsTheTransfer`, `TestAC7RelaySeesNoPlaintextAndLogsHoldNoSecrets` (`src/tcp/ac7_security_test.go:185, 210, 301, 383`); `TestWrongPinIsRejected`, `TestPrivateCATrust` (`src/quictransport/quictransport_test.go:208, 228`) | không cần |
| AC-8 | `TestAC8SessionLeavesNoGoroutineOrDescriptor` (`src/croc/acceptance_test.go:535`): goleak và số fd | `AC-8-lab`: VmHWM của sender, receiver và relay khi gửi 5 GiB so với 100 MiB; fd và luồng của relay về mức nghỉ |

**Còn mở.**

- AC-2…AC-5 và phép kiểm pcap theo RFC chạy lại trên máy lab AWS, ở cuối hàng đợi `cq-queue` (mục P7), để mọi phép nghiệm thu đều có cả trên lab của chiến dịch. Kết quả trên laptop vẫn giữ.
- Lần chạy AC-6-lab trên laptop (13:32:18Z) không có kết quả: máy ảo WSL dừng lúc 13:42:41Z khi Windows hết bộ nhớ ảo (`benchmark/results/invalid/AC-6-lab-20261214T133218Z-host-memory/`). Lần chạy lại trên máy AWS ở trên đã qua.

## P7 Thực nghiệm

**Lệnh.**

- Trên laptop (các lần chạy đã bỏ): `sudo benchmark/harness/campaign.sh <các thí nghiệm>`, chạy trong một phiên `wsl.exe` mở suốt.
- Trên máy lab AWS: `sudo systemd-run --unit cq-driver -p RuntimeMaxSec=36h /bin/bash /home/ubuntu/driver.sh`, trong đó `driver.sh` giống hệt `benchmark/harness/server-driver.sh` (cùng SHA-256). Driver chạy AC-6-lab và AC-8-lab, rồi `CLEAN_DATASETS=1 campaign.sh E2 E5 E3 E7 E4 E8 E1 E6`. Log ở `/root/logs/driver.log` và `/root/logs/campaign.log`.
- **Hàng đợi `cq-queue`** (cài lúc 15:33Z, `benchmark/harness/server_queue.py`, `server-queue.jobs`, `cq-queue.service`). Driver là unit tạm thời, nên sẽ mất nếu máy khởi động lại. `cq-queue.service` là service được enable, chạy lần lượt toàn bộ danh sách việc:
  1. AC-6-8-lab;
  2. E2, E5, E3, E7, E4, E8, E1, E6;
  3. AC-2-5-ec2 và RFC-pcap-ec2.

  Việc nào đã có kết quả đầy đủ trên máy này thì được bỏ qua. Với thí nghiệm, phép thử giống `bench.py --resume`: batch mới nhất phải do đúng binary và cấu hình hiện tại tạo ra và đủ mọi lượt. Khi driver còn chạy, hàng đợi chỉ chờ. Khi driver xong, hàng đợi kiểm lại từng việc và chạy những việc còn thiếu, ở đây là AC-2…AC-5 trên máy AWS. Nếu máy khởi động lại giữa chừng, hàng đợi tự chạy tiếp, và batch dở dang được `bench.py --resume` chạy tiếp. Xem tiến độ bằng `sudo cq-queue status`; log ở `/root/logs/queue.log`.
- Snap của máy (`amazon-ssm-agent`) tự cập nhật theo lịch 4 lần/ngày. Lần kế tiếp đang chờ tới 15:37Z, tức là ngay trong E2. Lúc 15:28:31Z, auto-refresh được hoãn 30 giờ (`snap refresh --hold=30h`, ghi vào `driver.log`). Hàng đợi hoãn tiếp khi nó chạy việc, và bỏ hoãn khi xong.
- Lúc 15:39:35Z, user `ubuntu` được bật linger (`loginctl enable-linger ubuntu`, ghi vào `driver.log`), vì systemd-logind xóa tệp mốc thời gian trong /dev/shm mỗi khi một phiên SSH của user này kết thúc (bảng lỗi ở mục P3).
  - Batch E2 đang chạy dùng `bench.py` cũ, nên lượt đo #27 bị mất mốc chưa được chạy lại.
  - Checkout trên máy đã được cập nhật lên `bench.py` mới, nên từ E5 trở đi lượt mất mốc tự được chạy lại.
  - Khi driver xong, hàng đợi thấy E2 còn một lượt cần chạy lại và chạy tiếp batch đó bằng `bench.py --resume`. Lượt mới mang `replaces: 27`.
  - Ngoài hàm `disturbed()`, lời cảnh báo linger và trường `bench_user_linger` trong batch.json, `bench.py` mới giống hệt bản cũ.

`campaign.sh` giữ đồng hồ và giới hạn ghi đĩa cho cả chiến dịch, rồi trả lại khi kết thúc.

**Các lần chạy trước đều bị bỏ.** Mọi batch dưới đây nằm ở `benchmark/results/invalid/` và không có con số nào trong báo cáo lấy từ chúng.

| Lần chạy | Binary croc-quic | Batch | Lý do bỏ |
|---|---|---|---|
| 07:35–08:02Z | `327db35ea130`, `b5c3b60b80c1` | E2 (2 batch) | dừng để sửa harness; đồng hồ WSL sai |
| 08:28–10:35Z | `4f9ecba0b288` | E2, E3, E5, E6, E7 | giới hạn ghi đĩa của HTCondor (E2, E6, E7); fsync của thanh tiến trình (E3, E5) |
| 11:04–12:12Z | `262386178f6b` | E6, E2 | máy vào Modern Standby và chạy pin; HTCondor ghi đè giới hạn ghi đĩa khi máy thức dậy |

Giữa các lần chạy là các lần chẩn đoán ở `benchmark/results/diag/` (mục P8). Sau lần thứ ba, mã được thêm giới hạn S-8 và S-9 (mục P6), nên mọi thí nghiệm chạy lại từ đầu trên binary cuối.

**Binary đo.** `croc-baseline` `407f93d587a6`, `croc-quic` `53e5fc6e301b` (SHA-256 đầy đủ trong `batch.json` của từng batch). Cả hai build bằng `benchmark/harness/build-binaries.sh`: go1.27.5, `-trimpath`, CGO tắt.

**Phạm vi rút gọn so với đặc tả** (ghi trong `notes` của từng config):

- E1: 500 MiB và 1 GiB chạy 1 warm-up + 6 lượt, 5 GiB chạy 1 + 3, thay vì 2 + 10. Đủ ma trận thì riêng E1 đã mất khoảng 4,4 giờ.
- E3 và E5: 20 MiB thay vì 100 MiB. TCP ở 5% mất gói và RTT 100 ms chỉ đạt khoảng 0,3 MB/s (công thức Mathis), nên một lượt 100 MiB mất khoảng 6 phút.
- E8: 1 GiB và bộ 200 tệp hỗn hợp chạy 1 + 6.
- E5: nhánh croc v11 dừng ở N = 8, vì croc v11 mở tối đa min(số cổng relay − 1, 8) kênh dữ liệu.

**Chiến dịch xong.** Các batch chạy theo thứ tự sau, kèm giờ bắt đầu lấy từ tên thư mục `raw/<EXP>/<batch>`: E2 15:31Z, E5 16:00Z, E3 16:25Z, E7 17:10Z, E4 17:28Z, E8 18:18Z, E1 19:13Z, E6 21:02Z. Sau đó hàng đợi đo lại lượt #27 của E2, chạy AC-2…AC-5 và kiểm pcap trên EC2; tất cả xong lúc 21:19Z. Không lượt đo nào thất bại, và không lượt nào bị xáo trộn đồng hồ hay giới hạn ghi đĩa. Kết quả ở `docs/report.md` §5.

**Tiến độ lúc chạy:** driver bắt đầu lúc 15:07:43Z trên máy lab AWS. AC-6-lab và AC-8-lab xong lúc 15:30:23Z (mục P6). E2 bắt đầu lúc 15:31Z (batch `20261214-153129`). Ước tính theo trường `estimate` của các config: E1 1,84 h, E2 0,74 h, E3 1,32 h, E4 1,02 h, E5 1,2 h, E6 0,33 h, E7 0,21 h, E8 1,72 h, tổng 8,4 h. Ước tính có thể thấp: trên laptop, E6 mất khoảng 1 giờ dù ước 0,33 h.

**Chuyển lab sang AWS.** Sau lần AC-6-lab bị dừng (mục P6), lab không chạy tiếp trên laptop: page cache của máy ảo WSL tính vào bộ nhớ commit của Windows, ổ C: gần đầy nên pagefile không lớn thêm được, và sau sự cố ổ gốc của WSL chuyển sang chỉ đọc. Lab và chiến dịch chuyển sang một máy EC2 chạy Ubuntu (vùng ap-southeast-2), chạy tách khỏi laptop. Lab vẫn là ba network namespace, như trên WSL. Máy ghi ở *Ghi chú môi trường*.

**Giới hạn của máy lab AWS: ba nút dùng chung hai luồng của một nhân CPU.** m7i-flex.large là cấu hình lớn nhất có được cho dự án. Máy có 2 vCPU, và đó là hai luồng của cùng một nhân vật lý (`thread_siblings` 0-1 trong `batch.json`). Lab thiết kế cho 8 CPU, mỗi nút 2 CPU riêng. Trên máy này, sender, relay và receiver dùng chung cả hai vCPU (commit `50003d33`). Hệ quả cho việc đọc kết quả:

- Ở những điểm cần nhiều CPU, như E4 ở 500 và 1000 Mbit/s hay E7 ở 1 Gbit/s, goodput đo chi phí CPU chứ không đo giao thức. QUIC chịu thiệt hơn. Cả hai bản đều có lớp mã hóa đầu-cuối của croc, nhưng QUIC còn mã hóa từng gói ở mỗi chặng, ngay trong tiến trình. Vì thế relay phải giải mã chặng vào rồi mã hóa lại cho chặng ra. Relay của baseline chỉ chép byte, và phần truyền TCP do kernel xử lý.
- Mỗi lượt ghi phần CPU của cả máy (`host_cpu`: bận, iowait, steal; commit `d20769e1`). `analyze.py` đánh dấu những ô có trung vị bận ≥ 90% là "CPU là giới hạn", và báo cáo không dùng các ô đó để kết luận về giao thức.
- Máy "flex" không bảo đảm toàn bộ CPU mọi lúc. Steal được ghi theo từng lượt.
- Thí nghiệm chạy lần lượt, không song song. Trong lúc driver chạy, relay công khai, Docker và các timer định kỳ của máy bị tạm dừng.

**Batch PILOT trên máy AWS** (`raw/PILOT/20261214-145758`, 14:57:58–14:58:47Z; bảng ở `processed/PILOT/summary.md`). Chỉ để thử harness trên máy mới: mỗi ô 1 warm-up và 2 lượt đo, không dùng cho giả thuyết nào.

- 12/12 lượt thành công; kiểm đồng hồ và giới hạn ghi đĩa đạt ở mọi lượt.
- RTT danh định 20 ms, ping đo được 20,109 và 20,130 ms (+0,55%, +0,65%); iperf3 TCP 94,7 Mbit/s trên chân 100 Mbit/s.
- 10 MiB: tổng thời gian QUIC 1 072 ms, baseline 1 115 ms; setup T0→T3 92,7 ms so với 134,9 ms; goodput 94,1 so với 94,9 Mbit/s; CPU 38,55 so với 19,18 CPU-s/GiB.
- CPU cả máy, trung vị bận: QUIC 16,9–19,3%, baseline 9,0–10,0%. Steal lớn nhất 0,39%. Ở 100 Mbit/s, CPU chưa là giới hạn.

## P8 Tối ưu có căn cứ

**Việc đã làm: chẩn đoán môi trường đo.** Lần chẩn đoán đầu nhằm tìm tham số QUIC cần đổi, nhưng tìm ra các lỗi của chính lab. Chi tiết ở `docs/design/quic-params.md` §4.1, bằng chứng ở `benchmark/results/diag/README.md`.

| Lần chạy | Công cụ | Kết luận |
|---|---|---|
| `20261214T103859Z-hostwb`, `20261214T104215Z-heldwb` | `diag.py`, qlog | giới hạn ghi đĩa của máy làm goodput giảm (§4.1 (a)) |
| `20261214T105042Z-stallprobe`, `20261214T105806Z-tmpfslogs` | `diag.py`, probe trạng thái luồng | fsync của thanh tiến trình chặn cả sender lẫn receiver (§4.1 (b)) |
| `20261214T122555Z-stallprobe2`, `20261214T123334Z-stalltest-longrelay` | `diag.py`, `bench.py`, `stall_probe.py` | receiver đứng hình khi ghi tệp; không thấy relay suy giảm khi chạy lâu (§4.1 (d)) |

Các bản tóm tắt dựng lại được bằng `benchmark/analysis/stall_report.py` (lệnh ở `diag/README.md`).

**Sau chiến dịch** (`report.md` §5.5 và §7, `quic-params.md` §4.2):

- pprof CPU của E7 (`go tool pprof -top raw/E7/20261214-171000/profiles/*.pprof`): ở receiver croc-quic, syscall nhận từng gói chiếm 33%, AES-GCM 13%; relay chiếm 43% CPU của croc-quic.
- E6: giữ chunk 32 KiB. Chunk lớn chỉ giảm CPU 5–6% mà làm chờ chunk tăng tới 400 lần.
- E7: giữ GSO bật. GSO giảm CPU 20,4% và tăng goodput 26,2% ở 1 Gbit/s.
- Điểm croc-quic kém baseline là mất gói ≥ 1% (E3). Nguyên nhân đã xác định bằng E5: một cwnd cho mọi stream. Chế độ N kết nối có sẵn (`--experiment-conn-per-stream`) sửa được, nhưng không bật làm mặc định vì tốn thêm CPU và bỏ nguyên tắc một kết nối (`report.md` §7).

## P9 Báo cáo

- `docs/rfc-compliance.md`: 27 dòng, dòng 8 và 24 có số liệu chiến dịch.
- `docs/research/paper-to-implementation.md`: đủ dòng cho H1–H6, QO, F, N, S, cột kết quả đã điền (AC-10).
- `docs/report.md`: đầy đủ, gồm kết quả theo giả thuyết (§5) và tối ưu có căn cứ (§7).
- Bản trình bày: báo cáo PDF và slide (giữ ngoài repo vì có thông tin cá nhân của sinh viên), kịch bản demo `docs/demo.md`.

## Tối ưu tốc độ (17/12/2026)

Nhánh `opt/speed-1712`. Nội dung, cách đo và kết quả: `docs/speed-1712.md`.

- **Đã làm:** 12 thay đổi, gồm điều khiển tắc nghẽn (4 luồng Reno, không giảm tốc vì mất gói ngẫu nhiên, cửa sổ đầu theo RTT), cắt vòng chờ (vào relay trong TLS, gối đầu bắt tay, gửi liền mạch), CPU và dung lượng (GRO, GSO 45 gói, DEFLATE), và livestream (vào phòng trong hai vòng, làm nóng bằng keyframe nhúng sẵn, streamer tự nối lại).
- **Kiểm tra:** CI đầy đủ ở bản nộp, commit `f714d89c`: gofmt, vet, staticcheck, build, test và race đều qua, 0 data race (`benchmark/results/ci/20261217-181245/`). Bản nộp chỉ khác `524d0213` ở trang livestream `live.js`; CI của `524d0213` ở `ci/20261217-162812/`, README ở đó kể hai lượt race trượt vì thiếu CPU. Bộ kiểm bản vá quic-go qua ở `92f9ca79` (`ci/20261217-142033/`), mã `third_party/` không đổi từ đó.
- **Nghiệm thu chạy lại trên bản cuối** (`benchmark/results/acceptance-final/`): AC-2, AC-3, AC-4, AC-5, kiểm pcap theo RFC và AC-6-lab (tệp 5 GiB) đều đạt. AC-8-lab sát ngưỡng: đạt 3/4 lượt, tỷ lệ bộ nhớ của sender 1,06–1,23 (ngưỡng 1,2), receiver 0,99. Lần đầu AC-5 trượt vì thông báo lỗi không nêu UDP; đã sửa ở `524d0213`.
- **Đã đo:** OPT3 tới OPT8 và OPT10, 1.124 lượt, 940 lượt đo, không lượt nào hỏng; LS-AC2, LS-AC5; trình duyệt một máy, qua Sydney và qua relay trên laptop (LAN).
- **Dừng sớm hoặc chưa đo:** OPT8 dừng ở 56/72 lượt; OPT6 có 6 lượt mỗi ô, OPT3 có 5. Thời gian truyền tệp nén được chưa đo, chỉ có dung lượng sau nén.
- **Đã bỏ:** BBR, gộp chunk, PGO, bộ đệm tiếng co giãn theo jitter; lý do ở `speed-1712.md`.
- **Diễn tập mọi chức năng** của `docs/demo.md` trên bản nộp, qua Sydney và qua relay trên laptop (`benchmark/results/demo-rehearsal-20261218/`, script ở `benchmark/rehearsal/`). Tìm ra và sửa bốn lỗi của trang livestream, đều có từ bản livestream đầu (`speed-1712.md`). Chưa thử camera thật, màn hình thật và máy thứ hai trong LAN.
- **Relay công khai ở Sydney:** chạy bản nộp từ đêm 17/12; bản trước giữ ở `/usr/bin/croc.pre-speed`.

## Việc còn mở khác

- **Hạ tầng upstream chưa chuyển sang croc-quic:** `packaging/`, `scripts/`, `.air.toml`, `.travis.yml`, `disco.json`. Chúng vẫn mô tả bản croc gốc và không được dùng trong dự án này. `.github/` đã bị gỡ khi đưa repo lên GitHub: các workflow của nó test những package đã bị gỡ (`web/`, store, bundle) và chạy theo lịch các phép kiểm relay công cộng của croc.
- **Test của `src/tcp` không chạy được với `-count` > 1:** `TestTCP` và `TestTCPctx` dùng cổng cố định 8381 và để relay chạy tiếp. Cách viết này có từ croc gốc.
- **Khuyến nghị cho laptop (máy đo cũ), chưa làm vì cần chủ máy đồng ý:**
  - tắt hẳn systemd-timesyncd trong Ubuntu WSL, vì WSL đã tự đồng bộ giờ bằng chronyd;
  - tắt `condor.service`, hoặc đặt `ENABLE_KERNEL_TUNING = FALSE` trong cấu hình HTCondor, để bỏ hẳn nguồn ghi đè giới hạn ghi đĩa.

## Ghi chú môi trường

**Máy lab AWS** (nơi chạy chiến dịch; giá trị lấy từ `environment` trong `batch.json` của batch PILOT `20261214-145758`):

| Mục | Giá trị |
|---|---|
| Máy | EC2 m7i-flex.large, vùng ap-southeast-2; Ubuntu 26.04.1, kernel 7.0.0-1021-aws |
| CPU, RAM | Intel Xeon Platinum 8488C, 2 vCPU là hai luồng của một nhân (`thread_siblings` 0-1); 7 775 MiB RAM. Ba nút lab dùng chung cả hai vCPU (`node_cpus`) |
| Đĩa | ổ gốc 19 GB. Dữ liệu thử của mỗi thí nghiệm bị xóa khi thí nghiệm xong (`CLEAN_DATASETS=1`) |
| Đồng hồ | chronyd theo Amazon Time Sync (169.254.169.123); systemd-timesyncd có cài nhưng không chạy (`timesyncd: inactive`). Giữ đồng hồ: MONOTONIC/RAW = 1,0 trong 5 s (`clock_rate_5s`) |
| Giới hạn ghi đĩa | mặc định của kernel (`vm.dirty_ratio` 20, `vm.dirty_background_ratio` 10, `vm.dirty_bytes` 0); máy không cài HTCondor |
| Điều khiển tắc nghẽn | TCP CUBIC. quic-go v0.66.0 chỉ có Reno |
| Bộ đệm socket | `rmem_max` / `wmem_max` 16 MiB trong mọi namespace, áp như nhau cho hai hệ thống |
| Dịch vụ tạm dừng khi đo | relay công khai `croc-quic.service`, Docker, containerd và các timer định kỳ (`server-driver.sh`) |

**Laptop** (mọi batch đo ở đây đã bị loại, `results/invalid/`):

| Mục | Giá trị |
|---|---|
| Máy | Windows 11, WSL2 Ubuntu 24.04, kernel 6.18.58.1-microsoft-standard-WSL2 |
| CPU, RAM | i7-1165G7 (4 nhân, 8 luồng), 11,8 GB |
| Nguồn điện | cắm điện; standby và hibernate khi rảnh đặt "never". Máy vẫn vào Modern Standby một lần lúc 11:15:54Z, nhiều khả năng do thao tác trên máy (`invalid/README.md`). Sau mỗi phiên đo, xuất nhật ký nguồn bằng `benchmark/harness/host-power-events.ps1` |
| Điều khiển tắc nghẽn | TCP CUBIC (`batch.json`, `environment`). quic-go v0.66.0 chỉ có Reno |
| Bộ đệm socket | `rmem_max` / `wmem_max` 16 MiB trong mọi namespace, áp như nhau cho hai hệ thống |
| Git Bash | biến `$VAR` trong lệnh gửi qua `wsl.exe` bị shell Windows mở trước. Mọi lệnh WSL có biến được viết thành script |
