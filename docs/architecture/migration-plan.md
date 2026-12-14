# Kế hoạch chuyển croc v11.7.2 từ TCP sang chỉ-QUIC

Tài liệu nối hai tài liệu phân tích cùng thư mục (`original-architecture.md`, `transport-analysis.md`) với thiết kế ở `docs/design/protocol.md`. Nó ghi lại kế hoạch đã thực hiện: đi từ kiến trúc nào tới kiến trúc nào, xử lý từng điểm mạng trong bảng kiểm kê ra sao, làm theo thứ tự nào, và mỗi bước được kiểm chứng bằng gì. Mã các điểm mạng (A1…F14) là mã của bảng kiểm kê trong `transport-analysis.md` mục 1.

## 1. Mục tiêu và ràng buộc

- **QO-1:** mọi lưu lượng giữa client và relay, và giữa hai peer qua relay, đi trên QUIC v1. Lưu lượng TCP còn lại chỉ được là DNS.
- **QO-2:** không có đường dự phòng TCP. UDP bị chặn hoặc bắt tay QUIC thất bại thì thoát với mã khác 0 trong tối đa 15 s, kèm thông báo nêu UDP và nguyên nhân.
- **QO-3:** giữ nguyên bảo mật đầu-cuối của croc (PAKE giữa hai peer, AES-GCM từng chunk). Relay vẫn không đọc được nội dung.
- **QO-4:** đo được và so được với bản gốc. Hai hệ thống phải được đo bằng cùng một bộ mốc thời gian, nên bản gốc nhận một bản vá chỉ-đo (`benchmark/baseline-patch/`).

## 2. Kiến trúc trước và sau

Trước: mỗi client mở 5 kết nối TCP tới 5 cổng của relay (1 control + 4 data, với bộ cổng mặc định 9009–9013). Relay có một listener TCP cho mỗi cổng.

```mermaid
flowchart LR
    subgraph S[Sender]
        s0[control]:::c
        s1[data 0]
        s2[data 1]
        s3[data 2]
        s4[data 3]
    end
    subgraph R[Relay croc v11: 5 listener TCP]
        p0[":9009"]
        p1[":9010"]
        p2[":9011"]
        p3[":9012"]
        p4[":9013"]
    end
    subgraph C[Receiver]
        c0[control]:::c
        c1[data 0]
        c2[data 1]
        c3[data 2]
        c4[data 3]
    end
    s0 -- TCP --> p0
    s1 -- TCP --> p1
    s2 -- TCP --> p2
    s3 -- TCP --> p3
    s4 -- TCP --> p4
    p0 -- TCP --- c0
    p1 -- TCP --- c1
    p2 -- TCP --- c2
    p3 -- TCP --- c3
    p4 -- TCP --- c4
    classDef c stroke-width:2px
```

Sau: mỗi client mở một kết nối QUIC tới một cổng UDP. Control và N data channel là N + 1 stream trên kết nối đó. Relay ghép stream theo tên room.

```mermaid
flowchart LR
    subgraph S[Sender]
        sq(("1 kết nối QUIC"))
    end
    subgraph R[Relay croc-quic: 1 socket UDP :9009]
        L[StreamListener] --> H[bắt tay relay từng stream] --> P{ghép theo room}
    end
    subgraph C[Receiver]
        cq(("1 kết nối QUIC"))
    end
    sq -- "stream: room&lt;r&gt;, &lt;r&gt;-0 … &lt;r&gt;-(N−1)" --> L
    cq -- "stream: room&lt;r&gt;, &lt;r&gt;-0 … &lt;r&gt;-(N−1)" --> L
    P -- "chép byte 64 KiB/chiều, chuyển mã lỗi" --> P
```

Giữ nguyên: framing `croc` + độ dài, bắt tay relay (PAKE `siec`, mật khẩu, room), fast admission bằng capability, PAKE và mã hóa giữa hai peer, giao thức tệp/chunk, resume theo dải chunk. Thay: lớp vận chuyển dưới `comm.Comm` và listener của relay.

## 3. Xử lý từng nhóm điểm mạng

| Nhóm (`transport-analysis.md`) | Quyết định trong kế hoạch | Đã làm |
|---|---|---|
| A1–A2: dial và framing chung | thay bằng QUIC | `comm.NewConnectionContext` mở stream qua `quictransport.Dialer` (`src/comm/comm.go:62-90`); framing không đổi trên `StreamConn` |
| A3–A4, A11: listener của relay | một listener UDP | `quictransport.Listen` + `StreamListener`; `croc relay --port` (`src/tcp/tcp.go:255-288`) |
| A5: keep-alive `0x01` cho peer chờ | giữ, chạy trên stream | không đổi (`src/tcp/tcp.go:393-432`); thêm PING QUIC mỗi 10 s ở client |
| A6: pipe `io.Copy` | nối hai stream | bộ đệm 64 KiB có pool, chuyển mã lỗi giữa hai stream (`src/tcp/tcp.go:846-918`) |
| A7, A12–A13: probe `ping`, chọn relay công cộng | bỏ chọn relay công cộng; `ping` giữ trong relay | `src/publicrelay` bị xóa; `--relay` bắt buộc |
| A8–A10, A14, A16, A18: bắt tay, data channel, kết nối lại | thay bằng stream | data channel `j` là stream mới trên cùng kết nối, room `<room>-<j>` (`src/croc/croc.go:2705-2751`) |
| A15, A17, A19–A21: local relay, thử IP LAN | bỏ (mở cổng ngoài relay) | `DisableLocal` luôn bật; `--local`, `--ip` bị từ chối (`src/croc/quic_streams.go:91-97`) |
| B1–B3: proxy SOCKS5/HTTP CONNECT | bỏ (chỉ phục vụ TCP) | đã xóa khỏi `comm` |
| C1–C8: DNS | giữ | phân giải tên relay vẫn qua resolver; DNS qua TCP qua proxy (C7) mất cùng proxy |
| D1–D3: multicast trong LAN | bỏ cùng local relay | không còn lưu lượng multicast (AC-2) |
| E1–E8: tailcat/DERP | bỏ | `internal/tailcat` bị xóa; `src/tailcattransport` chỉ còn trả `ErrUnsupported`; `--transport derp` hạ về relay |
| F1–F14: cập nhật, web, store, SSH, IP công khai | bỏ, ngoài phạm vi | `cmd/croc-update`, `cmd/croc-web`, `internal/update`, `internal/sshclient`, `src/store*`, `src/web*`, `src/sshshare`, `src/diskusage`, thư mục `web/` bị xóa |

Các điểm cần giữ ý ở `transport-analysis.md` mục 7 đã được giải quyết như sau:

- DNS qua proxy mất cùng proxy.
- Pipe có ngữ nghĩa FIN rõ ràng (`protocol.md` mục 2 và 3.5).
- Số data stream không còn lấy từ banner của relay. Sender công bố N trong feature PAKE, vì relay QUIC chỉ có một cổng (`protocol.md` mục 4).
- Không còn multicast và local relay.

## 4. Thứ tự thực hiện và kiểm chứng

Mỗi bước chỉ bắt đầu khi bước trước đã có test xanh. Lệnh và kết quả từng bước ghi ở `docs/progress.md`.

```mermaid
flowchart TD
    B0[0. Đo nền: đọc code, kiểm kê A–F, mốc T0–T6] --> B1
    B1[1. Gói quictransport: dialer, listener, stream, trust, params + unit test] --> B2
    B2[2. comm trên stream; relay trên StreamListener, 1 cổng UDP] --> B3
    B3[3. Data channel = stream; N và chunk qua feature PAKE] --> B4
    B4[4. Gỡ tính năng ngoài QUIC: proxy, local relay, multicast, tailcat, web, store, ssh, update, relay công cộng] --> B5
    B5[5. Mã lỗi 0–6, hủy bằng Ctrl-C, chuyển mã qua relay] --> B6
    B6[6. Bản vá đo cho baseline, harness 3 nút, cổng P3] --> B7
    B7[7. Nghiệm thu AC-2…AC-5: chỉ-QUIC bằng 4 cách độc lập] --> B8
    B8[8. Chiến dịch E1–E8, phân tích, tinh chỉnh P8, báo cáo]
```

| Bước | Kiểm chứng |
|---|---|
| 1 | `src/quictransport/quictransport_test.go`: pin, CA, ALPN, chia sẻ kết nối, mã reset, CONNECTION_CLOSE, đóng listener, đóng có drain, `Close` cắt `Read`, lỗi UDP bị chặn, keylog, cấu hình |
| 2 | test của `src/tcp` (giới hạn bắt tay, admission, capability, listener) chạy trên QUIC |
| 3 | `src/croc/quic_options_test.go`, `no_multiplexing_test.go`, `chunk_bounds_test.go`; truyền đầu-cuối trong `croc_test.go` |
| 4 | build không còn các gói đã xóa; `relay_only_build_test.go`; AC-2 (không lưu lượng ngoài UDP tới relay và DNS) |
| 5 | `cancel_code_test.go` (receiver dừng ≤ 5 s sau khi sender hủy) |
| 6 | `benchmark/baseline-patch/README.md`; lượt pilot `benchmark/results/raw/PILOT*` |
| 7 | `benchmark/results/acceptance/` |
| 8 | `benchmark/results/raw/E*`, `benchmark/results/processed/E*`, `docs/report.md` |

## 5. Tương thích và triển khai

croc-quic không nói chuyện được với croc v11, ở cả hai chiều:

- client v11 dial TCP, relay croc-quic chỉ nghe UDP;
- client croc-quic chỉ đề nghị ALPN `croc-quic/1`.

Cả hai peer và relay phải cùng là croc-quic (F-10, cảnh báo ở `README.md`). Không có dữ liệu lưu trữ nào phải chuyển đổi; quay lui chỉ là dùng lại binary croc v11 và relay TCP. Cách chạy relay (Docker, systemd, chứng chỉ, tường lửa UDP) ở `docs/deployment.md`.

## 6. Rủi ro đã lường trước

| Rủi ro | Hệ quả | Cách xử lý |
|---|---|---|
| Mạng chặn UDP | không truyền được | thoát với lỗi nêu UDP và nói rõ không lùi về TCP sau `HandshakeIdleTimeout` = 5 s, trong hạn 15 s của QO-2 (`TestUnreachableRelayErrorNamesUDP`); tài liệu triển khai yêu cầu mở UDP 9009 |
| Một kết nối = một cửa sổ tắc nghẽn | thông lượng dưới mất gói có thể kém 4 kết nối TCP (H3) | đo ở E3, E5; nhánh `quic-conns` (N kết nối QUIC, cờ ẩn `--experiment-conn-per-stream`) tách tác động của số cửa sổ khỏi tác động của giao thức |
| QUIC tốn CPU hơn TCP (mã hóa, xử lý gói ở không gian người dùng) | CPU có thể thành nút cổ chai ở 1 Gbit/s (H5) | đo ở E4, E7 kèm CPU profile; GSO đo riêng |
| Điều khiển tắc nghẽn khác nhau (Reno của quic-go, CUBIC của Linux) | so sánh không chỉ khác giao thức | ghi rõ trong báo cáo; không đổi thuật toán của bên nào |
| Bản vá đo làm lệch hành vi baseline | so sánh không công bằng | bản vá chỉ thêm lời gọi đo, kiểm được bằng `git diff --stat` (`benchmark/baseline-patch/README.md`) |
