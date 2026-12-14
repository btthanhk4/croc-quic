# Phân tích transport TCP của croc v11.7.2 và kiểm kê điểm mạng

Nguồn duy nhất là bản checkout gốc `C:\Users\Admin\ltm-final\croc-v11.7.2` (tag `v11.7.2`, commit `b58e88b7`). Mọi trích dẫn `đường-dẫn:dòng` tính từ thư mục gốc của checkout đó. Tài liệu này đi kèm `original-architecture.md` (cùng thư mục) và dùng lại kịch bản tham chiếu của nó: hai máy ở hai mạng khác nhau, cùng chạy v11.7.2, relay công cộng mặc định 5 cổng, tổng dung lượng dưới 128 MiB, không `--confirm`, receiver có `--yes`.

Quy ước nhãn: **Code cho thấy** là điều đọc trực tiếp từ dòng được trích; **Suy luận** là kết luận rút từ thứ tự gửi/nhận trong code hoặc từ hiểu biết chung về TCP/QUIC, chưa đo; **Chưa xác minh** là điều không kiểm được trong checkout. Ký hiệu: `r_S` là RTT sender–relay, `r_R` là RTT receiver–relay, `P = r_S + r_R` là một vòng sender–relay–receiver.

Tóm tắt:

- Code cho thấy mỗi client mở 5 kết nối TCP tới 5 cổng relay (`src/croc/croc.go:1989`, `src/croc/croc.go:3003`); relay nối từng cặp bằng `io.Copy` (`src/tcp/tcp.go:802-824`).
- Từ lúc receiver bắt đầu tới chunk đầu tiên có khoảng `3 r_R + 7 P + 2..5 r_S`, cộng các trễ cố định. Phần lớn số vòng này thuộc giao thức ứng dụng, không thuộc bắt tay TCP (Suy luận, mục 2).
- QUIC chỉ bớt được phần mở data channel (khoảng 1 tới 5 `r_S`) nếu giữ nguyên giao thức ứng dụng (Suy luận, mục 2.3).
- Bốn kết nối data có bốn cửa sổ tắc nghẽn riêng. Đây là lợi thế thông lượng của bản TCP mà một kết nối QUIC duy nhất sẽ mất (Suy luận, mục 4).

## 1. Kiểm kê mọi chỗ dial, listen hoặc tạo lưu lượng mạng

Cách làm: tìm các mẫu `net.Dial`, `DialContext`, `Listen`, `Accept`, `http...Do`, `websocket`, `peerdiscovery`, `LookupTXT`, `LookupHost`, `DialTCPPort`, `StartContext` trong `src`, `internal`, `cmd`, `main.go`, bỏ `_test.go`, rồi đọc từng chỗ. Kiểm kê không liệt kê từng lời gọi `comm.Send`/`Receive`; mọi lưu lượng ứng dụng của luồng chính đều đi qua dòng A2.

Cột cuối dùng bốn nhãn: **Thay bằng QUIC**, **Bỏ**, **Giữ vì là DNS**, **Ngoài phạm vi**.

### A. Luồng chính: client tới relay, relay, local relay

| # | file:line | Giao thức | Mục đích | Bản chỉ-QUIC |
|---|---|---|---|---|
| A1 | `src/comm/comm.go:115` | TCP | Điểm dial chung của luồng chính khi không có proxy: control, data, probe, local relay, thử IP LAN | Thay bằng QUIC |
| A2 | `src/comm/comm.go:204-225`, `src/comm/comm.go:242-298` | TCP | Ghi và đọc frame cho mọi message | Thay bằng QUIC: framing chạy trên stream |
| A3 | `src/tcp/tcp.go:264-265` | TCP | Relay `Listen` trên từng cổng | Thay bằng QUIC: listener UDP |
| A4 | `src/tcp/tcp.go:283` | TCP | `Accept` từng kết nối | Thay bằng QUIC: accept connection và stream |
| A5 | `src/tcp/tcp.go:366` | TCP | Keepalive `0x01` cho peer đang chờ | Thay bằng QUIC (frame trên stream hoặc keepalive của QUIC) |
| A6 | `src/tcp/tcp.go:802-824` | TCP | Pipe `io.Copy` hai chiều giữa hai peer | Thay bằng QUIC: nối hai stream |
| A7 | `src/tcp/tcp.go:839-877` | TCP | Probe `ping`/`pong` đo độ trễ relay | Thay bằng QUIC |
| A8 | `src/tcp/tcp.go:894-913` | TCP | `ConnectToTCPServerControlContext`: dial và relay handshake | Thay bằng QUIC |
| A9 | `src/tcp/tcp.go:923-965` | TCP | Data channel: fast admission, fallback dial mới | Thay bằng QUIC: stream trên kết nối sẵn có |
| A10 | `src/tcp/tcp.go:977-1095` | TCP | Relay handshake: PAKE `siec`, password, room | Thay bằng QUIC: chạy trên stream control |
| A11 | `src/cli/cli.go:1439-1481` | TCP | Lệnh `croc relay`: một server cho mỗi cổng | Thay bằng QUIC: một listener UDP |
| A12 | `src/cli/cli.go:905` | TCP | Sender chọn relay công cộng bằng probe | Thay bằng QUIC |
| A13 | `src/publicrelay/publicrelay.go:71` | TCP (qua hàm probe truyền vào) | Chạy đua probe | Thay bằng QUIC theo A7 |
| A14 | `src/croc/relay_dial.go:82-84`, `src/croc/relay_dial.go:160` | TCP | Race dial tới relay rồi handshake | Thay bằng QUIC |
| A15 | `src/croc/croc.go:1585` | TCP loopback | Sender nối vào local relay của chính nó | Thay bằng QUIC |
| A16 | `src/croc/croc.go:1846` | TCP | Kết nối lại control sau khi đứt | Thay bằng QUIC |
| A17 | `src/croc/croc.go:2267` | TCP | Receiver thử từng IP LAN của sender | Thay bằng QUIC |
| A18 | `src/croc/croc.go:3041-3047` | TCP | Mở data channel `<room>-<j>` | Thay bằng QUIC: stream |
| A19 | `src/croc/local_relay.go:38`, `src/croc/local_relay.go:84` | TCP | Listener của local relay | Thay bằng QUIC |
| A20 | `src/croc/local_relay.go:79-80` | TCP loopback | Dial thử 100 ms xem cổng đã có listener | Thay bằng QUIC: kiểm tra cổng UDP |
| A21 | `src/croc/ctx.go:33` | TCP | Chạy relay server trên listener local | Thay bằng QUIC |

### B. Proxy

| # | file:line | Giao thức | Mục đích | Bản chỉ-QUIC |
|---|---|---|---|---|
| B1 | `src/comm/comm.go:67-87` | TCP qua SOCKS5 | `--socks5` | Bỏ |
| B2 | `src/comm/comm.go:88-108` | TCP qua HTTP CONNECT | `--connect` | Bỏ |
| B3 | `src/comm/comm.go:133-167` | TCP | `dialProxyContext` dùng cho B1, B2 | Bỏ |

### C. DNS

| # | file:line | Giao thức | Mục đích | Bản chỉ-QUIC |
|---|---|---|---|---|
| C1 | `src/comm/comm.go:113` | DNS | Phân giải tên relay khi bật `--internal-dns` | Giữ vì là DNS |
| C2 | `src/comm/comm.go:115` (ngầm trong `net.Dialer`) | DNS | Phân giải tên relay bằng resolver mặc định | Giữ vì là DNS |
| C3 | `src/models/constants.go:158-161` | DNS | Resolver hệ điều hành trong chế độ DNS nội bộ | Giữ vì là DNS |
| C4 | `src/models/constants.go:178-185` | DNS tới máy chủ `:53` | Hỏi DNS công cộng | Giữ vì là DNS |
| C5 | `src/models/txt.go:16` | DNS | TXT qua resolver hệ điều hành | Giữ vì là DNS |
| C6 | `src/models/txt.go:19-21`, `src/models/txt.go:29-32` | DNS qua TCP | TXT tới DNS công cộng khi `--internal-dns` | Giữ vì là DNS |
| C7 | `src/comm/dns.go:16-21` | DNS qua TCP qua proxy | TXT khi có proxy, mượn `NewConnectionContext` | Giữ vì là DNS, nhưng phải tách khỏi `NewConnectionContext` hoặc bỏ cùng proxy |
| C8 | `src/publicrelay/directory.go:83` | DNS TXT | Danh mục `relays.getcroc.com` | Giữ vì là DNS |

### D. Discovery trong LAN

| # | file:line | Giao thức | Mục đích | Bản chỉ-QUIC |
|---|---|---|---|---|
| D1 | `src/croc/croc.go:1561` | UDP multicast | Sender quảng bá `croc` + cổng control local | Ngoài phạm vi, nhưng cổng quảng bá phải là cổng QUIC |
| D2 | `src/croc/croc.go:2115` | UDP multicast | Receiver tìm sender | Ngoài phạm vi, giữ nguyên |
| D3 | `src/utils/utils.go:389` | UDP | Lấy IP cục bộ khi `InterfaceAddrs` lỗi (`src/utils/utils.go:626-635`) | Ngoài phạm vi, giữ nguyên |

### E. Tailcat/DERP

| # | file:line | Giao thức | Mục đích | Bản chỉ-QUIC |
|---|---|---|---|---|
| E1 | `src/tailcattransport/endpoint_supported.go:48` | HTTPS, netcheck | `Prepare`: chọn region DERP | Bỏ |
| E2 | `src/tailcattransport/endpoint_supported.go:104` | DERP, WireGuard trên UDP | Server tailcat của sender | Bỏ |
| E3 | `src/tailcattransport/endpoint_supported.go:223` | TCP ảo trong WireGuard | Dial 8 luồng dữ liệu | Bỏ |
| E4 | `internal/tailcat/tailcat.go:860-868` | HTTPS | Tải DERP map | Bỏ |
| E5 | `internal/tailcat/tailcat.go:1343-1373` | UDP (`ListenPort: 0`) | Engine WireGuard userspace | Bỏ |
| E6 | `internal/tailcat/tailcat.go:1726-1740` | TCP ảo | `Dial`, `DialTCPPort` qua netstack | Bỏ |
| E7 | `internal/tailcat/pickregion.go:33-37` | UDP, HTTPS (netcheck) | Đo các region | Bỏ |
| E8 | `src/croc/tailcat_data_transport.go:54`, `src/croc/tailcat_data_transport.go:62` | gọi E2, E3 | Listen/dial tailcat cho data | Bỏ: build tag `croc_no_tailcat` hoặc ép `--transport relay` |

### F. Tính năng phụ

| # | file:line | Giao thức | Mục đích | Bản chỉ-QUIC |
|---|---|---|---|---|
| F1 | `src/cli/updatecheck.go:161` | HTTPS | Kiểm tra phiên bản ở `api.github.com` (`src/cli/updatecheck.go:22`) | Ngoài phạm vi; tắt khi đo |
| F2 | `internal/update/release.go:125` | HTTPS | Lấy thông tin phát hành và tải bản cập nhật (`internal/update/update.go:125`, `internal/update/update.go:168`) | Ngoài phạm vi |
| F3 | `src/utils/utils.go:368-372` | HTTP | IP công khai khi `--debug` | Ngoài phạm vi |
| F4 | `src/utils/utils.go:665` | TCP | `FindOpenPorts`, không có caller ngoài test | Ngoài phạm vi (code chết) |
| F5 | `src/cli/receive_link.go:93-98` | HTTPS | Lấy `config.js` của link nhận | Ngoài phạm vi |
| F6 | `src/storeclient/client.go:187`, `src/storeclient/client.go:212`, `src/storeclient/client.go:752` | HTTPS | Stored transfer | Ngoài phạm vi |
| F7 | `src/publicrelay/umami.go:196`, `src/publicrelay/umami.go:204` | HTTPS | Thống kê sự kiện relay | Ngoài phạm vi |
| F8 | `src/webrelay/webrelay.go:201-205`, `src/webrelay/webrelay.go:222` | HTTP | Server cầu nối trình duyệt (`cmd/croc-web/main.go:21`, `src/webcli/webcli.go:151-164`) | Ngoài phạm vi |
| F9 | `src/webrelay/webrelay.go:381-385` | TCP | Cầu nối dial tới relay TCP | Ngoài phạm vi, nhưng hỏng nếu relay chỉ còn QUIC |
| F10 | `src/webrelay/webrelay.go:391`, `src/webrelay/webrelay.go:401` | WebSocket | Phía trình duyệt | Ngoài phạm vi |
| F11 | `src/store/service.go:709` | HTTP | Handler API lưu trữ gắn vào F8 | Ngoài phạm vi |
| F12 | `src/sshshare/client.go:354-356`, `src/sshshare/host_deps.go:60` | TCP | `croc ssh` đi qua relay bằng API của `src/tcp` | Ngoài phạm vi, nhưng phụ thuộc A8 |
| F13 | `src/sshshare/client.go:404`, `src/sshshare/host_deps.go:99` | TCP ảo, DERP | SSH qua tailcat | Ngoài phạm vi |
| F14 | `internal/sshclient/client.go:91` | SSH trên kết nối có sẵn | Client SSH | Ngoài phạm vi |

## 2. Số round trip trước byte dữ liệu đầu tiên

### 2.1 Code cho thấy

Bảng dưới theo thứ tự chờ trên đường găng, tính từ lúc receiver chạy, khi sender đã chờ sẵn trong phòng (trường hợp thường gặp vì sender phải gửi code cho receiver trước).

| Bước | Diễn biến | Chi phí trên đường găng | Nguồn |
|---|---|---|---|
| 0 | Receiver tra DNS TXT danh mục relay (trong CLI, trước `newClient`) | 1 truy vấn DNS | `src/cli/cli.go:1289`, `src/publicrelay/directory.go:83` |
| 1 | Chờ cố định trước khi dial relay công cộng | 75 ms | `src/croc/relay_dial.go:20`, `src/croc/relay_dial.go:222-231` |
| 2 | Phân giải tên relay, bắt tay TCP | DNS + 1 `r_R` | `src/comm/comm.go:115` |
| 3 | PAKE `siec` với relay | 1 `r_R` | `src/tcp/tcp.go:986-991` |
| 4 | salt, password, room gửi liền; chờ banner rồi `ok` | 1 `r_R` | `src/tcp/tcp.go:1012-1092` |
| 5 | Local probe `pake1` tới `pake2` | 1 `P` | `src/croc/receiver_probe.go:36-40` |
| 6 | `ips?` tới danh sách IP | 1 `P` | `src/croc/receiver_probe.go:86-90` |
| 7 | Thử TCP tuần tự tới từng IP của sender | tới 500 ms mỗi IP | `src/croc/croc.go:2240-2267` |
| 8 | `handshake` + offer, chờ `PAKESelect` | 1 `P` | `src/croc/croc.go:2287`, `src/croc/pq.go:187-196` |
| 9 | PQ bước 1, chờ bước 2 | 1 `P` | `src/croc/pq.go:204-218`, `src/croc/pq.go:110-124` |
| 10 | Bước 3 + `PAKEConfirm` A, chờ `PAKEConfirm` B + `SASInit` | 1 `P` | `src/croc/pq.go:155-158`, `src/croc/croc.go:2974-2999` |
| 11 | `SASInit` của receiver tới sender | 0,5 `P` | `src/croc/sas.go:95-104` |
| 12 | Sender mở 4 data channel song song và chờ đủ | 2 `r_S` (fast admission) hoặc 5 `r_S` (token hỏng) | `src/tcp/tcp.go:923-965`, `src/croc/croc.go:3074` |
| 13 | `SenderInfo` tới receiver, `RecipientReady` về sender | 1 `P` | `src/croc/croc.go:3338-3352`, `src/croc/croc.go:3489-3492` |
| 14 | Chunk đầu tiên tới receiver | 0,5 `P` | `src/croc/croc.go:4045` |

Ghi chú cho bảng:

- Danh sách ở bước 7 gồm mọi địa chỉ IPv4 và IPv6 không phải loopback hay link-local của sender (`src/utils/utils.go:642-644`).
- Bước 12 tốn 5 `r_S` khi fast admission hỏng: lần thử hỏng tốn 2 (TCP và một vòng yêu cầu), lần làm lại tốn 3. Token chỉ sống 30 s kể từ handshake control của sender (`src/tcp/capability.go:20`, `src/tcp/capability.go:96`, `src/tcp/tcp.go:558-561`), và relay chỉ cấp token khi frame room tới trong cửa sổ 5 ms (`src/tcp/tcp.go:529-541`).
- Receiver cũng mở data channel của mình (2 `r_R`) từ cuối bước 10, song song với bước 11–12.
- Với PAKE chỉ SPAKE2 (`--pake spake2` hoặc peer cũ), bước 8 và 9 gộp lại, bớt 1 `P`.

### 2.2 Suy luận: tổng và phần thuộc transport

Tổng thời gian ≈ `3 r_R + 7 P + (2 hoặc 5) r_S`, cộng 75 ms, hai truy vấn DNS và thời gian thử IP LAN. Khi đối xứng (`r_S = r_R = r`, `P = 2r`) con số là 19 `r`, hoặc 22 `r` khi token hỏng.

**Suy luận**: token thường hỏng ở phía sender. Sender vào phòng ngay khi `Send` chạy (`src/croc/croc.go:1986-1989`), trước khi receiver có code, nên chỉ cần receiver bắt đầu chậm hơn khoảng 30 s là token của sender hết hạn.

Phân rã 19 `r`:

| Loại | Số vòng | Thành phần |
|---|---|---|
| Bắt tay TCP | 2 `r` (3 khi token hỏng) | control của receiver; data của sender |
| Relay admission (ứng dụng) | 3 `r` (5 khi token hỏng) | PAKE `siec`, banner/`ok`, fast admission |
| Giao thức giữa hai peer | 14 `r` | local probe, PAKE, SAS, file info, chunk |

**Suy luận**, chưa đo: trên WAN, mỗi lần thử tới một IP riêng của sender thường chỉ kết thúc khi chạm timeout 500 ms. Với 2–3 IP, bước 7 có thể lâu hơn mọi phần trên cộng lại; nếu SYN bị từ chối ngay thì tốn ít hơn.

### 2.3 Suy luận: QUIC thay đổi được gì

- croc không dùng TLS trên TCP. Bắt tay QUIC 1-RTT vì vậy tốn ngang bắt tay TCP cho kết nối đầu tiên. 0-RTT chỉ có khi đã có session ticket từ lần nối trước tới cùng relay; khả năng này của quic-go chưa xác minh.
- Data channel thành stream trên kết nối có sẵn: bước 12 còn khoảng 0–1 `r_S`, tùy việc vào phòng cho stream có phải chờ `ok` hay không.
- Relay admission có thể gộp vào bắt tay QUIC, nhưng đó là thay đổi giao thức chứ không phải tự có.
- 7 `P` của giao thức giữa hai peer giữ nguyên nếu không sửa giao thức.

Kết luận: trong kịch bản tham chiếu, chuyển nguyên trạng sang QUIC bớt khoảng 1–5 `r_S` trên 19–22 `r`, tức khoảng 5–25%. Ba hằng số lớn khác (75 ms, thử IP LAN, DNS) không thuộc transport.

## 3. Năm cổng relay

Code cho thấy:

- Relay mặc định nghe 5 cổng TCP và đòi ít nhất 2 (`src/cli/cli.go:213-215`, `src/cli/cli.go:1381-1399`).
- Mỗi cổng là một `server` riêng (`src/tcp/tcp.go:168`), có map phòng, bộ giới hạn handshake và bộ giới hạn join riêng (`src/tcp/tcp.go:34`, `src/tcp/tcp.go:41`, `src/tcp/tcp.go:48`).
- Chỉ bộ capability của fast admission là dùng chung, và relay chỉ cấp token khi mọi cổng đã đăng ký (`src/cli/cli.go:1435`, `src/tcp/options.go:157-166`, `src/tcp/capability.go:80-82`).
- Client ánh xạ data channel `j` vào cổng `RelayPorts[j]` theo banner (`src/croc/croc.go:2012`, `src/croc/croc.go:3039`).

**Suy luận**:

- Relay phải mở 5 cổng TCP vào; mạng chỉ cho ra 80/443 sẽ chặn croc.
- Mỗi lần truyền tiêu 5 lượt handshake ở 5 server khác nhau, nên giới hạn 64 handshake mỗi cổng được tính riêng trên từng cổng.
- Fast admission sinh ra để bớt chi phí của 4 kết nối data (`src/tcp/capability.go:52-72`). Khi data channel là stream, cơ chế này thừa.
- Bản QUIC chỉ cần 1 cổng UDP, nhưng gặp rủi ro mới: mạng chặn hoặc bóp UDP, và NAT thường xóa ánh xạ UDP nhanh hơn TCP. Keepalive `0x01` mỗi giây (`src/tcp/tcp.go:366`) đang giữ ánh xạ NAT cho peer chờ; bản QUIC cần keepalive tương đương.

## 4. Cửa sổ tắc nghẽn độc lập cho từng kết nối

Code cho thấy:

- Mỗi client giữ 1 kết nối control và tới 8 kết nối data, 4 với relay mặc định (`src/croc/croc.go:3003`).
- Relay kết thúc TCP ở cả hai phía rồi chép byte giữa hai socket (`src/tcp/tcp.go:798`, `src/tcp/tcp.go:808`).
- Chunk được chia động qua `claim` (`src/croc/chunk_queue.go:49-61`), mỗi kết nối data có một worker gửi (`src/croc/chunk_queue.go:108-117`).

**Suy luận**:

- Mỗi kết nối TCP có slow start và cửa sổ tắc nghẽn riêng. Lúc đầu, 4 kết nối data mở rộng tổng cửa sổ nhanh khoảng 4 lần một luồng. Khi mất gói, chỉ kết nối bị mất giảm cửa sổ, nên tổng tốc độ giảm ít.
- Tổng thông lượng gần bằng 4 lần một luồng TCP cùng RTT và tỉ lệ mất (theo công thức Mathis), và chiếm nhiều băng thông hơn các luồng khác ở điểm nghẽn.
- Relay chia đường thành hai chặng có vòng điều khiển riêng: chặng sender–relay theo `r_S`, chặng relay–receiver theo `r_R`. Mất gói được phục hồi trong RTT của chặng, không phải `P`. `io.Copy` bị chặn khi phía ghi đầy, nên áp lực ngược truyền từng chặng.
- Một kết nối QUIC chứa nhiều stream dùng chung một bộ điều khiển tắc nghẽn: bắt đầu bằng một cửa sổ ban đầu, và một lần mất gói làm chậm mọi stream. Trên đường BDP lớn có mất gói, một kết nối QUIC có thể chậm hơn 4 luồng TCP của croc. Muốn ngang bằng, bản QUIC cần nhiều kết nối hoặc chỉnh thuật toán tắc nghẽn. Thuật toán mặc định của quic-go và của hệ điều hành đo chưa xác minh.
- Relay QUIC kết thúc hai phía vẫn giữ cấu trúc hai chặng. Nhưng comment ở `src/tcp/tcp.go:796-797` cho thấy bản TCP tận dụng đường chuyển tiếp tối ưu của nền tảng khi `io.Copy` giữa hai `net.Conn`. Relay QUIC phải giải mã rồi mã hóa lại từng gói trong userspace, nên tốn CPU hơn.
- Vì vậy giả thuyết của đồ án nên tách thành hai phép đo riêng: thời gian thiết lập và thông lượng khi mất gói.

## 5. Head-of-line blocking trong mỗi kết nối

Code cho thấy:

- Framing đọc đủ 8 byte header rồi đủ body bằng `io.ReadFull` (`src/comm/comm.go:259`, `src/comm/comm.go:292`).
- Mỗi kết nối data có một worker nhận (`src/croc/croc.go:3067-3068`, `src/croc/croc.go:3795`) và một worker gửi, worker gửi bị chặn trong `Send` khi socket đầy (`src/croc/croc.go:4045`).
- Receiver ghi theo vị trí (`src/croc/croc.go:3891`).
- File chỉ xong khi đủ mọi chunk được yêu cầu (`src/croc/croc.go:3904-3906`).
- Control nằm ở kết nối riêng, chỉ số 0 (`src/croc/croc.go:495`).

**Suy luận**:

- Trong một kết nối, một segment mất chặn mọi byte sau nó tới khi được truyền lại: ít nhất một RTT của chặng, hoặc tới RTO nếu fast retransmit không kích hoạt. Một chunk 32 KiB chiếm khoảng 23 segment 1.460 byte, nên một lần mất làm trễ chunk đó và mọi chunk xếp sau nó trong bộ đệm socket.
- Work-stealing giảm thiệt hại: worker bị chặn ngừng `claim`, kết nối khác nhận thêm việc. Tuy vậy các chunk đã nằm trong bộ đệm của kết nối bị chặn vẫn phải chờ, nên thời điểm xong file bị kéo dài ở phần đuôi.
- Không có head-of-line blocking giữa các kết nối, và mất gói trên data không chặn control. Mất gói trên chính kết nối control vẫn làm trễ `RecipientReady`, `CloseSender` và các message khác.
- Với QUIC, stream có thứ tự độc lập: gói mất chỉ chặn các stream có frame trong gói đó. Ánh xạ mỗi data channel thành một stream giữ mức cách ly như hiện tại, nhưng chung một bộ điều khiển tắc nghẽn. Gộp toàn bộ data vào một stream thì tệ hơn bản TCP 4 kết nối. Cách quic-go xếp frame của nhiều stream vào một gói chưa xác minh.

## 6. Hành vi khi mất gói và RTT cao

Code cho thấy các mốc thời gian chờ:

| Chờ | Giá trị | Nguồn |
|---|---|---|
| Dial mặc định | 30 s | `src/comm/comm.go:56` |
| Race dial control | 5 s | `src/croc/relay_dial.go:155` |
| Mỗi relay ứng viên (receiver, relay công cộng) | 3 s | `src/croc/relay_dial.go:51` |
| Probe relay của sender | 1 s | `src/publicrelay/publicrelay.go:13` |
| Thử mỗi IP LAN | 500 ms | `src/croc/croc.go:2267` |
| Local probe | ngân sách 500 ms (relay tự chỉ định) hoặc 5 s (relay công cộng), hạn đọc 5 s | `src/croc/croc.go:416-417`, `src/croc/croc.go:1772-1790`, `src/croc/relay_dial.go:56` |
| SAS | 30 s | `src/croc/sas.go:82` |
| Message đầu, cả handshake tại relay | 1 phút, 5 phút | `src/tcp/defaults.go:9-10` |
| Đọc frame | 3 h; riêng body 10 phút | `src/comm/comm.go:315`, `src/comm/comm.go:37` |
| Token fast admission | 30 s | `src/tcp/capability.go:20` |
| Thử lại khi đứt | 10 lần | `src/croc/croc.go:79` |

Code không có ACK hay truyền lại ở tầng ứng dụng cho chunk. Độ tin cậy dựa hoàn toàn vào TCP và vòng thử lại cả phiên (`src/croc/croc.go:865-912`).

**Suy luận** khi RTT cao:

- Thời gian thiết lập tăng tuyến tính theo khoảng 19–22 `r`. Với `r = 150 ms`, riêng phần này khoảng 2,9–3,3 s.
- Ở chế độ relay tự chỉ định, nếu `P` vượt 500 ms thì local probe hết ngân sách sau `pake2` và receiver bỏ bước thử IP LAN (`src/croc/croc.go:2230-2235`). Ở chế độ relay công cộng, ngân sách là 5 s.

**Suy luận** khi mất gói:

- Mỗi bắt tay TCP trên đường găng có thể chịu timeout truyền lại SYN, ban đầu khoảng 1 s theo RFC 6298; giá trị trên máy đo chưa xác minh.
- Hàm mở data channel chờ đủ 4 kết nối (`src/croc/croc.go:3074`), nên thời gian thiết lập là thời gian của kết nối chậm nhất.
- Message điều khiển nhỏ không tạo đủ duplicate ACK cho fast retransmit, nên mỗi gói điều khiển mất thường tốn một timeout, trừ khi hệ điều hành có cơ chế kiểu tail loss probe (chưa xác minh).
- QUIC cũng chờ PTO khi mất gói, nhưng có ít bắt tay hơn (1 thay vì 5 mỗi client).
- Ở pha dữ liệu, xem mục 4: 4 cửa sổ TCP riêng chịu mất gói tốt hơn một cửa sổ QUIC chung.

**Suy luận** cho phiên dài:

- Phòng bị dọn khi mở quá 3 h tính từ lúc peer đầu tạo phòng, kể cả phòng đang pipe (`src/tcp/tcp.go:158-162`, `src/tcp/tcp.go:401-405`). Thời gian sender chờ receiver cũng bị tính. Ví dụ 10 GB ở 1 MB/s mất khoảng 2,8 h, gần chạm giới hạn; khi đó control bị đóng và phiên rơi vào vòng thử lại.
- Peer chết mà không gửi RST chỉ bị phát hiện qua lỗi TCP hoặc hạn đọc 3 h. Hành vi keepalive TCP mặc định của Go chưa xác minh.
- Với QUIC, idle timeout tính trên cả kết nối. Vì control và data dùng chung một kết nối, keepalive trên control giữ được cả data.

## 7. Điểm cần giữ ý khi chuyển sang chỉ-QUIC

- `comm.LookupTXT` mượn `NewConnectionContext` để chạy DNS qua TCP khi có proxy (`src/comm/dns.go:16-21`). Đổi hàm này sang QUIC sẽ làm hỏng đường DNS đó.
- `croc ssh` và cầu nối trình duyệt dùng API hoặc relay TCP (`src/sshshare/client.go:354-356`, `src/webrelay/webrelay.go:381-385`).
- Proxy SOCKS5 và HTTP CONNECT chỉ phục vụ TCP (`src/comm/comm.go:67-108`). Khả năng chuyển UDP của SOCKS5 chưa xác minh.
- Phải tắt tailcat (mục E), nếu không thì tổng dung lượng từ 128 MiB vẫn có thể đi đường DERP (`src/croc/tailcat_negotiation.go:27`, `src/croc/tailcat_negotiation.go:243-259`).
- Pipe kết thúc ngay khi một chiều xong, không có half-close (`src/tcp/tcp.go:821`). Ngữ nghĩa FIN của stream QUIC cần quyết định rõ.
- Số data channel vẫn lấy từ banner (`src/croc/croc.go:2012`, `src/croc/croc.go:2293`, `src/croc/croc.go:3003`), nên relay QUIC vẫn phải công bố số stream.
- Multicast quảng bá cổng control local (`src/croc/croc.go:1550`). Bản QUIC phải quảng bá cổng UDP.
- Local relay dò cổng bận bằng dial TCP (`src/croc/local_relay.go:79-80`). Cách dò này không còn đúng với UDP.

## 8. Chưa xác minh

- Cấu hình cổng, phiên bản và việc bật fast admission của các relay công cộng đang chạy.
- Thuật toán tắc nghẽn và các tham số (cửa sổ ban đầu, PTO, idle timeout, 0-RTT) của quic-go và của hệ điều hành dùng khi đo.
- Hành vi mạng thật khi thử IP LAN qua WAN (timeout hay bị từ chối ngay); khả năng UDP của SOCKS5; keepalive TCP mặc định của Go.
- Mọi con số trong các mục Suy luận là ước lượng từ thứ tự message, chưa có phép đo.
