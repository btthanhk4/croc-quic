# Ánh xạ bài báo và RFC → mã → kiểm chứng → kết quả

Bảng này là bàn giao cho tiêu chí AC-10 của đặc tả. Mỗi giả thuyết (H1–H6) và mỗi yêu cầu (QO, F, N, S) có một dòng, đi từ nguồn lý thuyết tới chỗ cài đặt, cách kiểm và kết quả.

**Quy ước.**

- Đường dẫn tính từ thư mục gốc `croc-quic`.
- Số dòng ứng với mã nguồn của binary đã đo, ghi trong `benchmark/results/build/source-20261214T132031Z.json` (croc-quic `53e5fc6e301b`).
- [P1] là Langley et al., SIGCOMM 2017. [P2] là Zhang et al., WWW 2024. Hai bài được tóm tắt và đối chiếu ở `docs/research/literature-review.md`. Các mục RFC được phân tích ở `docs/research/quic-rfc-analysis.md`.
- Mọi con số ở cột kết quả trỏ được tới một tệp trong `benchmark/results/`. Cách tính và bảng đầy đủ nằm ở `docs/report.md`.
- Một ô ghi **chờ** nghĩa là bằng chứng phải lấy từ lần chạy trên binary cuối, và lần chạy đó chưa xong.
- **đạt (test)** nghĩa là mọi test ở cột kiểm chứng qua trong CI `benchmark/results/ci/20261214-131544/`, cả khi chạy với `-race`. CI này chạy trên đúng mã nguồn của binary cuối. Đường dẫn `acceptance/…` tính từ `benchmark/results/`.

## 1. Giả thuyết

| Mã | Nguồn | Cơ chế trong croc-quic | Kiểm chứng | Kết quả |
|---|---|---|---|---|
| H1: thiết lập phiên nhanh hơn, chênh lệch tăng theo RTT | [P1] §3.1 (bắt tay gộp), §6.2 (Hình 7); RFC 9001 §1 (bắt tay 1-RTT); RFC 9000 §2 (stream mở bằng cách gửi dữ liệu) | Mỗi client dùng chung một kết nối QUIC cho mọi stream tới relay (`src/quictransport/dialer.go:160-234`). Stream control và N stream data mở trên kết nối đó (`src/comm/comm.go:49-89`, `src/croc/croc.go:2705-2751`). Stream data vào room bằng fast admission, không bắt tay PAKE lại với relay (`src/tcp/capability.go:89-158`) | E2: T_setup = T3 − T0 và T1 − T0 ở RTT 1–300 ms. E1 và E8 là kiểm chứng phụ | chờ |
| H2: ở RTT ≥ 50 ms, QUIC 4 stream không chậm hơn TCP 4 kết nối | [P1] §6.5 (Hình 9), §6.8; [P2] §3.2–3.3 | Cửa sổ flow control tự tăng tới 16 MiB mỗi stream và 32 MiB mỗi kết nối, lớn hơn BDP 1 Gbit/s × 100 ms (`src/quictransport/params.go:78-87`). Bộ điều khiển tắc nghẽn Reno của quic-go giữ nguyên (D9) | E2: goodput ở RTT 50, 100, 200, 300 ms | chờ |
| H3: ở mất gói ≥ 1%, QUIC có thể thua vì chỉ có một cwnd | [P1] §3.6 (mulTCP), §8; RFC 9002 §7 | Một kết nối mang N stream, nên N stream dùng chung một cwnd. Nhánh đối chứng là cờ ẩn `--experiment-conn-per-stream`: mỗi stream đi trên một kết nối riêng (`src/cli/cli.go:213`, `src/quictransport/dialer.go:24-28, 160-170`) | E3: mất gói 0–5% ở RTT 20 ms, thêm 0, 1, 5% ở RTT 100 ms. E5: ba nhánh, N = 1–32, mất gói 0% và 1% | chờ |
| H4: ở mất gói 1%, chờ chunk P95 với 4 stream thấp hơn với 1 stream | [P1] §3.2; RFC 9000 §2.2 | Hàng đợi chunk chung; mỗi stream data có một worker lấy chunk kế tiếp (`src/croc/chunk_queue.go:17-73, 83-120`). Receiver ghi chunk bằng `WriteAt` theo vị trí ghi trong chunk (`src/croc/croc.go:3564-3602`) | E5: khoảng giữa hai lần hoàn tất chunk liên tiếp ở receiver (mốc `chunk-done`, `src/croc/croc.go:3622`), so N = 4 với N = 1 | chờ |
| H5: QUIC tốn nhiều CPU mỗi GiB hơn; ở 1 Gbit/s CPU có thể là nút cổ chai | [P1] §6.7–6.8; [P2] §3, §5 (Bảng 4) | quic-go v0.66.0 có GSO, đọc UDP theo lô 8 gói (`internal/udp/conn_linux.go:27` của quic-go) và xử lý tối đa 32 gói mỗi vòng lặp kết nối (`connection.go:1015` của quic-go). Relay kết thúc hai kết nối QUIC, nên phải giải mã rồi mã hóa lại mọi gói | E4: băng thông 10–1.000 Mbit/s. E7: 1 Gbit/s, RTT 1 ms, GSO bật và tắt, pprof. CPU-giây lấy từ cgroup của từng nút | chờ |
| H6: relay cần 1 cổng UDP thay vì 5 cổng TCP; mỗi client giữ 1 kết nối | [P1] §3.3, §3.7; RFC 9000 §5.1 | Relay nghe đúng một socket UDP (`src/quictransport/listener.go:60-76`, gọi ở `src/tcp/tcp.go:283-285`). Mỗi client mở một kết nối QUIC cho cả phiên (D1) | AC-3: `ss -tuanp` giữa phiên trên ba nút | đạt: relay chỉ nghe UDP 9009, mỗi client đúng 1 socket UDP, 0 socket TCP (`acceptance/AC-3/result.json`); mỗi client có một luồng UDP duy nhất tới relay (`acceptance/RFC-pcap/result.json`) |

## 2. QUIC-only

| Mã | Nguồn | Cài đặt | Kiểm chứng | Kết quả |
|---|---|---|---|---|
| QO-1: mọi giao tiếp ứng dụng đi trên QUIC v1 qua UDP | Đặc tả QO-1; RFC 9000, 9001 | Client mở mọi kết nối qua `comm.NewConnectionContext` → `Dialer.DialStream` (`src/comm/comm.go:49-89`, `src/quictransport/dialer.go:125-158`). Relay chỉ nghe bằng `quictransport.Listen` (`src/tcp/tcp.go:283-285`). Chỉ phiên bản 1 (`src/quictransport/params.go:99, 116`) | AC-2: tcpdump ở 4 giao diện. AC-3: `ss`. AC-4: nftables chỉ mở UDP 9009. Kiểm pcap ở `RFC-pcap` | đạt: 0 gói TCP (AC-2), 0 socket TCP (AC-3), chỉ mở UDP 9009 vẫn truyền được (AC-4), 4 capture chỉ có QUIC v1 (RFC-pcap) |
| QO-2: không fallback; UDP bị chặn thì thoát mã khác 0 trong ≤ 15 s, thông báo nêu UDP | Đặc tả QO-2; RFC 9308 §2 | `HandshakeIdleTimeout` 5 s: quic-go bỏ bắt tay sau 5 s không nhận được gì và sau 10 s nếu chưa xong (`src/quictransport/params.go:66-70`). `describeDialError` nêu UDP và câu "croc-quic does not fall back to TCP" (`src/quictransport/dialer.go:236-255`) | AC-5: chặn UDP 9009 ở relay. Test `TestUnreachableRelayErrorNamesUDP` (`src/quictransport/quictransport_test.go:614`) | đạt: sender thoát mã 1 sau 5,2 s, thông báo nêu UDP và QUIC, 0 gói TCP (`acceptance/AC-5/result.json`); test: đạt |
| QO-3: không còn đường dial/listen TCP, DERP, proxy; không có `--transport=tcp` | Đặc tả QO-3 | Mã TCP, proxy, local relay, multicast và DERP đã gỡ (`docs/architecture/migration-plan.md` §3). `--transport` chỉ nhận `auto`, `relay`, `derp`. `derp` được giữ để dòng lệnh cũ vẫn chạy, rồi hạ về relay QUIC (`src/croc/croc.go:196-214, 492`). Kết nối ngoài QUIC duy nhất còn lại là truy vấn DNS để phân giải tên relay (`src/models/constants.go:178-183`), loại trừ theo QO-1 | Review mã. Test `TestTransportRejectsInvalidValuesAndIncompatibleCLIOptions` (`src/cli/cli_test.go:547`), `TestServeIsNotRegistered` (`:619`). AC-3 | đạt (test; AC-3) |
| QO-4: dùng quic-go đã ghim, không tự cài QUIC | Đặc tả QO-4 | `go.mod` ghim `github.com/quic-go/quic-go v0.66.0`; `go.sum` khóa hash; Dockerfile chạy `go mod verify`. Mọi đọc ghi dữ liệu đi qua stream của quic-go (`src/quictransport/stream.go`). croc-quic không tự truyền lại hay sắp thứ tự trên UDP | Review `go.mod` và `src/quictransport` | đạt |

## 3. Chức năng

| Mã | Nguồn | Cài đặt | Kiểm chứng | Kết quả |
|---|---|---|---|---|
| F-1: gửi một tệp, nhiều tệp, thư mục; hash khớp | Đặc tả F-1 | Giữ nguyên luồng tệp của croc | `TestAC6EveryShapeArrivesIntact` (`src/croc/acceptance_test.go:246`): tệp rỗng, 1 byte, thư mục, tên Unicode, 1.000 tệp. AC-6-lab: tệp 5 GiB. Mỗi lượt đo kiểm SHA-256 mọi tệp nhận được (trường `check` của `runs.jsonl`) | test: đạt; AC-6-lab: chờ |
| F-2: `--streams` từ 1 đến 32, mặc định 4 | Đặc tả F-2 | Cờ ở `src/cli/cli.go:211`; giới hạn ở `src/quictransport/params.go:61-64`, kiểm tại `src/croc/quic_streams.go:98-105`. Receiver dùng số stream của sender, nhận qua feature PAKE (`src/croc/quic_streams.go:19-40, 122-134`) | `TestReceiverFollowsSenderChunkSizeAndStreams` (`src/croc/quic_options_test.go:62`), `TestNoMultiplexingCombinations` (`src/croc/no_multiplexing_test.go:13`). E5 chạy N = 1, 2, 4, 8, 16, 32 | test: đạt; E5: chờ |
| F-3: lập lịch chunk không trùng, không sót; chunk đến không theo thứ tự được ghi đúng vị trí | Đặc tả F-3; RFC 9000 §2.2 | `requestedChunkQueue` giao mỗi vị trí cho đúng một worker (`src/croc/chunk_queue.go:17-73`). Receiver kiểm biên bằng `chunkFits` rồi ghi `WriteAt` (`src/croc/croc.go:3564-3602`) | 5 test ở `src/croc/chunk_queue_test.go:13-113`; `TestChunkFitsDeclaredFileSize` (`src/croc/chunk_bounds_test.go:8`); `TestBundleReceiveUniqueExactOutOfOrderChunks` (`src/croc/bundle_test.go:379`) | đạt (test) |
| F-4: RAM đỉnh khi gửi 5 GiB ≤ 1,2 lần khi gửi 100 MiB | Đặc tả F-4 | Sender đọc bằng `ReadAt` vào bộ đệm của từng worker; receiver ghi thẳng xuống tệp. Bộ nhớ chỉ phụ thuộc N và kích thước chunk | AC-8-lab: VmHWM của sender, receiver và relay | chờ |
| F-5: goroutine bị chặn theo N; không rò goroutine hay fd sau phiên | Đặc tả F-5 | Mỗi stream data một worker (`src/croc/chunk_queue.go:83-120`). Đóng phiên đóng mọi stream và kết nối (`src/croc/quic_streams.go:136-157`) | `TestAC8SessionLeavesNoGoroutineOrDescriptor` (`src/croc/acceptance_test.go:535`): goleak và số fd. AC-8-lab: fd và luồng của relay về mức nghỉ | test: đạt; AC-8-lab: chờ |
| F-6: ngắt ở khoảng 50% rồi chạy lại cùng mã thì chỉ truyền phần thiếu | Đặc tả F-6; D5 | Receiver tính dải chunk còn thiếu (`utils.MissingChunksFile`, `src/croc/croc.go:3105-3117`); sender chỉ gửi các dải đó (`:2959-2964`) | `TestAC6InterruptedTransferResumes` (`src/croc/acceptance_test.go:325`); `TestReconnectResumesControlDrop`, `TestReconnectResumesDataDrop` (`src/croc/croc_test.go:2356, 2361`). AC-6-lab: SIGKILL receiver hoặc relay ở khoảng 50%, rồi chạy lại | test: đạt; AC-6-lab: chờ |
| F-7: Ctrl-C ở một bên thì bên kia vào CANCELLED trong ≤ 5 s | Đặc tả F-7; D7 | `Dialer.CancelWith` gắn dialer với context của người dùng (`src/quictransport/dialer.go:259-284`). Khi hủy, mọi stream đóng bằng mã 1 và relay chuyển mã sang stream ghép cặp (`src/tcp/tcp.go:882-888`) | `TestSenderCancelStopsReceiverPromptly` (`src/croc/cancel_code_test.go:22`); `TestWaitingSendExitsPromptlyOnInterrupt`, `TestSecondInterruptForcesImmediateExit` (`main_test.go:22, 137`). AC-6-lab: Ctrl-C ở sender | test: đạt; AC-6-lab: chờ |
| F-8: relay phục vụ nhiều phiên đồng thời và áp giới hạn | Đặc tả F-8 | Xem S-8 | `TestAC6TenConcurrentSessionsSucceed` (`src/croc/acceptance_test.go:410`), `TestAC6JoinOverTheRelayLimitIsRefused` (`:456`) | đạt (test) |
| F-9: CLI giữ như v11; thêm `--streams`, `--chunk-size`, `--tls-cert`, `--tls-key`, `--ca-cert`, `--relay-cert-sha256`, `--qlog` | Đặc tả F-9 | Cờ mới ở `src/cli/cli.go:157-159, 211-216`. `--web-url` và `--qrcode` còn nhận nhưng không có tác dụng, và phần mô tả cờ ghi rõ điều đó | Các test của `src/cli/cli_test.go`, `src/cli/pq_test.go`, `src/cli/unix_receive_message_test.go` | đạt (test) |
| F-10: README ghi rõ không tương thích với croc TCP | Đặc tả F-10 | Khối cảnh báo ở đầu `README.md` | Review | đạt |

## 4. Chất lượng mã

| Mã | Nguồn | Cài đặt | Kiểm chứng | Kết quả |
|---|---|---|---|---|
| N-1: `go test ./...` và `go test -race ./...` xanh trên Linux | Đặc tả N-1 | — | AC-1: `benchmark/ci/run-ci.sh`, log ở `benchmark/results/ci/` | đạt: `benchmark/results/ci/20261214-131544/summary.txt` (`go test` 72 s, `-race` 173 s, 0 data race) |
| N-2: ghim Go, quic-go và mọi dependency; build tái lập từ Dockerfile | Đặc tả N-2 | `go.mod`, `go.sum`; `Dockerfile` | AC-1: build image | ghim: đạt (`go.mod`, `go.sum`); build từ Dockerfile: chờ |
| N-3: mỗi tham số QUIC có căn cứ | Đặc tả N-3; D9 | `docs/design/quic-params.md` §1–3 (BDP và từng tham số), §4 (số đo) | Review | chờ (§4 điền sau chiến dịch) |
| N-4: không dùng API quic-go đã deprecated | Đặc tả N-4 | — | `go vet` và staticcheck trong `run-ci.sh` | đạt: vet và staticcheck 2026.2.2 rc = 0 (`benchmark/results/ci/20261214-131544/`) |
| N-5: giữ license và copyright của croc | Đặc tả N-5 | `LICENSE` (MIT, bản quyền của Zack Scholl) giữ nguyên; `THIRD_PARTY_NOTICES.md` | Review | đạt |
| N-6: thay đổi tối thiểu cấu trúc repo | Đặc tả N-6 | Gói mới chỉ có `src/quictransport` (vận chuyển QUIC) và `src/benchtiming` (mốc đo). `src/tcp` (relay) và `src/comm` được viết lại tại chỗ. `src/crypt`, `src/pake`, `src/pakekey`, `src/compress` không đổi so với `b58e88b7` | `git diff --stat b58e88b7 -- src/crypt src/pake src/pakekey src/compress` rỗng | đạt |

## 5. Bảo mật

| Mã | Nguồn | Cài đặt | Kiểm chứng | Kết quả |
|---|---|---|---|---|
| S-1: giữ PAKE, mã hóa đầu-cuối, kiểm hash; không thêm thuật toán mật mã | Đặc tả S-1 | Các gói mật mã không đổi (xem N-6). TLS 1.3 của QUIC chỉ là lớp bảo vệ thêm cho chặng client–relay | Diff rỗng như N-6; các test AC-7 | đạt (diff; các test AC-7) |
| S-2: relay chỉ thấy ciphertext | Đặc tả S-2; D4 | Relay chép byte giữa hai stream, không giải mã lớp đầu-cuối (`src/tcp/tcp.go:855-904`) | `TestRelaySeesOnlyCiphertext` (`src/croc/relay_privacy_test.go:141`), `TestAC7RelaySeesNoPlaintextAndLogsHoldNoSecrets` (`src/tcp/ac7_security_test.go:383`) | đạt (test) |
| S-3: xác thực chứng chỉ relay theo ba chế độ; `InsecureSkipVerify` chỉ trong test | Đặc tả S-3; RFC 9001 §4.4 | CA hệ thống, `--ca-cert`, `--relay-cert-sha256` (`src/quictransport/trust.go:29-198`). Chế độ ghim đặt `InsecureSkipVerify` và kiểm lại toàn bộ trong `VerifyConnection` (`trust.go:157-198`) | `TestPinnedSelfSignedRelayIsAccepted`, `TestWrongPinIsRejected`, `TestSelfSignedRelayIsRejectedWithoutTrustOption`, `TestPrivateCATrust`, `TestClientTLSConfigNeverSkipsVerification` (`src/quictransport/quictransport_test.go:183-686`); `TestAC7RelayPinMismatchIsRejected` (`src/tcp/ac7_security_test.go:210`) | **lệch câu chữ**: xem mục 7 |
| S-4: ALPN `croc-quic/1`; ALPN khác bị từ chối | Đặc tả S-4; RFC 9001 §8.1 | `ALPN` (`src/quictransport/params.go:21`); `NextProtos` ở hai phía (`trust.go:123, 204`) | `TestALPNMismatchIsRejected` (`quictransport_test.go:270`), kiểm mã 0x178 | đạt (test) |
| S-5: tắt 0-RTT | Đặc tả S-5; RFC 9001 §4.6 | `Allow0RTT: false` (`params.go:125`); relay dùng `Listen`, không dùng `ListenEarly` (`listener.go:90`); client gọi `quic.DialAddr` (`dialer.go:225`) và không có `ClientSessionCache` (`trust.go:125`) | Review cấu hình. pcap: 0 gói 0-RTT | đạt: cấu hình; 0 gói 0-RTT trong 4 capture (`acceptance/RFC-pcap/result.json`, `no_0rtt`) |
| S-6: không ghi mã, khóa, mật khẩu relay vào log hay qlog | Đặc tả S-6 | Lý do đóng kết nối là chuỗi cố định (`src/croc/quic_streams.go:136-157`). Lỗi trả cho người dùng được che mã và khóa dẫn xuất | `TestAC7RelaySeesNoPlaintextAndLogsHoldNoSecrets` (grep toàn bộ log tìm mã và khóa); `TestClientErrorsRedactSharedCodeAndDerivedSecrets` (`src/croc/croc_test.go:192`) | đạt (test) |
| S-7: SSLKEYLOG và qlog chỉ bật qua cờ, mặc định tắt, có cảnh báo | Đặc tả S-7 | `--tls-keylog`, `--qlog`; cảnh báo ra stderr (`src/cli/cli.go:524-529`) | `TestKeyLogIsWrittenOnlyWhenRequested` (`quictransport_test.go:648`), `TestRelayQlogOnlyWhenAsked` (`src/quictransport/qlog_test.go:16`) | đạt (test) |
| S-8: relay giới hạn kết nối mỗi IP, phiên mở, bắt tay đang chờ, stream mỗi kết nối, timeout message đầu | Đặc tả S-8 | Mỗi giới hạn có một cờ (`src/cli/cli.go:154-171`, `src/tcp/defaults.go:5-28`; bảng ở `docs/design/protocol.md` §3.6). Kết nối QUIC đồng thời mỗi IP nguồn: 72; vượt thì quic-go gửi CONNECTION_REFUSED trước khi tạo trạng thái (`src/quictransport/admission.go:87-100`). Room đang chờ: 128; vượt thì đuổi room chờ lâu nhất (`src/tcp/tcp.go:135-180`). Bắt tay relay đang dở: 256 toàn relay và 72 mỗi IP nguồn (`src/tcp/pending_handshakes.go:7-43`, gọi ở `src/tcp/tcp.go:332`). Stream mỗi kết nối: 66 (`src/quictransport/params.go:89-92, 123`). Frame đầu phải tới trong 1 phút, cả bắt tay trong 5 phút (`src/tcp/tcp.go:339-343`) | `TestAdmissionCountsAndReleases`, `TestRelayRefusesConnectionsOverThePerSourceCap` (`src/quictransport/admission_test.go:32, 129`); `TestMaxRoomsOpenOption`, `TestAdmitToRoomEvictsOldestWaitingRoom`, `TestPendingHandshakeLimitRejectsExcessConnections`, `TestPendingHandshakeDeadlineClosesIdleAndPartialConnections` (`src/tcp/tcp_test.go:21, 175, 303, 337`); `TestPendingHandshakeLimiterBoundsAndCleanup`, `TestFirstMessageDeadlineClosesIncompleteFrames` (`src/tcp/pending_handshakes_test.go:27, 317`); `TestStreamCreditFollowsTheConfiguration` (`src/quictransport/stream_limit_test.go:16`); `TestAC6JoinOverTheRelayLimitIsRefused` (`src/croc/acceptance_test.go:456`) | đạt (test) |
| S-9: Retry khi số bắt tay đang chờ vượt ngưỡng (SHOULD) | Đặc tả S-9; RFC 9000 §8.1.2 | Relay gửi Retry khi số bắt tay QUIC đang dở ≥ `--retry-above`, mặc định 128 (`src/quictransport/admission.go:77-79`, `src/quictransport/listener.go:72-76`). Bộ đếm tăng khi quic-go tạo kết nối, giảm khi listener nhận kết nối đã bắt tay xong hoặc khi kết nối đóng (`admission.go:87-125`, `listener.go:125`). `--retry` vẫn ép Retry cho mọi kết nối | `TestRetryOnlyAboveTheHandshakeThreshold` (`src/quictransport/admission_test.go:192`), ngưỡng 1: client tới khi đang có một bắt tay dở nhận Retry, client tới khi không còn bắt tay dở thì không; `TestRetryRelayCompletesTransfer` (`src/croc/acceptance_test.go:580`) | đạt (test) |
| S-10: stream chưa AUTHENTICATED hoặc chưa PAIRED bị hủy với mã 2 hoặc 3 | Đặc tả S-10; D7 | Bắt tay relay thất bại thì stream đóng bằng `closeStreamWithCode`: sai mật khẩu → 2, hết hạn → 5, lỗi khác → 3 (`src/tcp/tcp.go:353-375, 923-931`). Stream chưa qua bắt tay không bao giờ được ghép | `TestAC7WrongCodeWritesNoFileByte` (`src/tcp/ac7_security_test.go:185`): PAKE giữa hai peer thất bại, bên kia nhận mã 2 qua relay | đạt (test) |

## 6. Quyết định thiết kế D1–D9

Chi tiết cài đặt từng quyết định ở `docs/design/protocol.md`; bảng lệch ở §8 của tài liệu đó.

| Quyết định | Cài đặt | Khớp đặc tả |
|---|---|---|
| D1 kết nối | 1 kết nối QUIC v1 mỗi client mỗi phiên, relay 1 cổng UDP, ALPN `croc-quic/1` (`protocol.md` §1) | khớp |
| D2 control stream | stream hai chiều đầu tiên; khung tin của croc giữ nguyên (`protocol.md` §2) | khớp |
| D3 data stream | stream **hai chiều**, đi qua bắt tay relay với room `<room>-<j>`; không có header `version \| stream_index` | lệch, lý do ở `protocol.md` §8 |
| D4 relay | ghép theo room, chép byte với bộ đệm 64 KiB, áp lực ngược bằng flow control của QUIC (`protocol.md` §3.4) | khớp |
| D5 tin cậy | QUIC lo truyền lại; resume bằng dải chunk còn thiếu | khớp |
| D6 lập lịch chunk | hàng đợi chung cho N worker trong một tệp; không xen kẽ chunk giữa các tệp (SHOULD) | lệch phần SHOULD |
| D7 đóng và lỗi | FIN khi xong; mã 0–6 trong RESET_STREAM, STOP_SENDING, CONNECTION_CLOSE; relay chuyển mã (`protocol.md` §5) | khớp |
| D8 máy trạng thái | trạng thái ngầm qua mốc và cờ vòng đời; không có kiểu FSM riêng (`protocol.md` §7) | lệch hình thức |
| D9 tham số QUIC | từ BDP, ghi ở `docs/design/quic-params.md` | khớp |

## 7. Các chỗ lệch

- **S-3, chế độ ghim:** `InsecureSkipVerify` có mặt trong mã sản phẩm, vì kiểm chuỗi chuẩn của Go từ chối chứng chỉ tự ký trước khi callback nào chạy. Việc kiểm không bị bỏ: `VerifyConnection` luôn chạy và đòi vân tay khớp pin, chứng chỉ còn hạn. Chi tiết ở `docs/rfc-compliance.md`, mục Lệch.
- **D3, D6, D8:** xem `docs/design/protocol.md` §8.
