# Giao thức croc-quic: thiết kế D1–D9 và cách đã cài đặt

Tài liệu mô tả giao thức mà croc-quic thực sự nói trên dây, đối chiếu với các quyết định thiết kế D1–D9 của đặc tả (Phần B). Mọi trích dẫn `đường-dẫn:dòng` tính từ thư mục gốc `croc-quic`. Tham số QUIC (cửa sổ, timeout, lý do chọn) nằm ở `quic-params.md` cùng thư mục; bảng đối chiếu RFC ở `docs/rfc-compliance.md`.

Quy ước nhãn như các tài liệu kiến trúc: **Code cho thấy** là điều đọc trực tiếp từ dòng được trích; **Kiểm thử cho thấy** là điều có test hoặc lượt đo chứng minh (ghi tên test); **Lệch đặc tả** là chỗ cài đặt khác quyết định thiết kế, kèm lý do.

## 0. Tóm tắt

- Mỗi client mở đúng một kết nối QUIC v1 tới một cổng UDP duy nhất của relay (mặc định 9009). ALPN là `croc-quic/1`, TLS 1.3, không 0-RTT (D1, S-4, S-5).
- Mỗi kết nối TCP mà croc v11 từng mở (control và data channel `j`) trở thành một stream hai chiều do client mở trên kết nối đó. Khung tin của croc (`croc` + độ dài 4 byte + payload) giữ nguyên trên stream (D2; **lệch** D3, xem mục 8).
- Relay chạy nguyên vòng phục vụ và bắt tay của croc trên từng stream. Nó ghép stream của hai peer theo tên room (`<room>` cho control, `<room>-<j>` cho data `j`), không bao giờ theo stream ID, rồi chép byte hai chiều với bộ đệm 64 KiB. Relay không giải mã lớp mã hóa đầu-cuối (D4).
- Bảy mã lỗi ứng dụng 0–6 đi trong RESET_STREAM, STOP_SENDING và CONNECTION_CLOSE. Relay chuyển mã của stream này sang stream đã ghép với nó, nên peer bên kia biết lý do ngay (D7).
- Giữa hai bản croc-quic từ 17/12, phần truyền tệp chạy theo đường ống `croc-quic-pipeline-1`: data stream mở ngay trong lúc PAKE, đơn vị dữ liệu đầu tiên đi liền sau danh sách tệp, và receiver xin trước các đơn vị tiếp theo. Gặp bản cũ hơn thì dùng giao thức tuần tự của croc (mục 4.2).
- Số data stream (`--streams`, mặc định 4, từ 1 tới 32) và kích thước chunk (`--chunk-size`, mặc định 32 KiB như croc) do sender quyết định. Sender công bố hai giá trị này trong danh sách feature của PAKE; receiver làm theo (D6, D9).

## 1. Kết nối QUIC (D1)

### 1.1. Relay: một socket UDP

**Code cho thấy:** `croc relay` có một cờ `--port` (UDP, mặc định 9009) (`src/cli/cli.go:157`). `server.run` mở đúng một listener QUIC trên địa chỉ đó (`src/tcp/tcp.go:263-296`). `quictransport.Listen` buộc một `net.UDPConn` vào một `quic.Transport` rồi gọi `Transport.Listen` với cấu hình TLS của relay (`src/quictransport/listener.go:57-95`).

`StreamListener` biến các stream mà client mở thành `net.Conn`, trả ra theo thứ tự đến. Nhờ đó vòng `serve` vốn viết cho TCP chạy không đổi (`src/quictransport/listener.go:38-55`, `src/quictransport/listener.go:116-167`, `src/tcp/tcp.go:319-451`). Mỗi kết nối QUIC có một goroutine `AcceptStream`; mỗi stream được bọc thành `StreamConn` và đẩy vào kênh chung.

So với croc v11 (5 listener TCP, cổng 9009–9013), relay chỉ cần mở một cổng UDP (H6). Bằng chứng đo nằm ở `benchmark/results/acceptance/` (AC-3).

### 1.2. TLS và tin cậy relay

**Code cho thấy:**

- Cả hai phía đặt `MinVersion: TLS 1.3` và `NextProtos: ["croc-quic/1"]` (`src/quictransport/trust.go:120-126`, `src/quictransport/trust.go:200-207`). quic-go từ chối bắt tay khi ALPN không khớp.
- Relay trình chứng chỉ từ `--tls-cert`/`--tls-key`. Thiếu hai cờ này thì relay tự sinh chứng chỉ ECDSA P-256 tự ký và in vân tay SHA-256 của nó (`src/tcp/tcp.go:298-313`, `src/quictransport/trust.go:224-267`).
- Client có ba chế độ tin cậy (`src/quictransport/trust.go:23-39`):
  1. mặc định: chứng chỉ phải chuỗi tới root của hệ thống;
  2. `--ca-cert`: tệp CA thay root của hệ thống. Lab dùng CA riêng tạo bởi `benchmark/harness/devca.sh`;
  3. `--relay-cert-sha256`: chỉ nhận chứng chỉ lá có SHA-256 trùng một pin, có kiểm thời hạn hiệu lực, và kiểm chuỗi tới CA nếu có thêm `--ca-cert` (`src/quictransport/trust.go:146-198`).
- Không có cờ nào bỏ qua kiểm tra chứng chỉ.

**Lệch đặc tả (S-3):** chế độ pin đặt `InsecureSkipVerify = true` trong code sản phẩm (`src/quictransport/trust.go:163`). Lý do: chứng chỉ được pin thường tự ký, và bước kiểm chuỗi chuẩn của `crypto/tls` từ chối nó trước khi bất kỳ callback nào chạy. Kiểm tra không bị bỏ: `VerifyConnection` luôn chạy, kể cả khi `InsecureSkipVerify` bật, và bắt tay thất bại nếu vân tay lá không khớp pin hoặc chứng chỉ ngoài thời hạn hiệu lực (`src/quictransport/trust.go:164-198`). **Kiểm thử cho thấy** (`src/quictransport/quictransport_test.go`, AC-7):

- pin sai bị từ chối (`TestWrongPinIsRejected`);
- chứng chỉ tự ký bị từ chối khi không có tùy chọn tin cậy (`TestSelfSignedRelayIsRejectedWithoutTrustOption`);
- ALPN khác bị từ chối (`TestALPNMismatchIsRejected`);
- mọi cấu hình TLS phía client đều có kiểm tra chứng chỉ (`TestClientTLSConfigNeverSkipsVerification`).

### 1.3. Phiên bản, 0-RTT, Retry

**Code cho thấy:**

- Chỉ QUIC v1: `Versions: []quic.Version{quic.Version1}` (`src/quictransport/params.go:137-167`).
- 0-RTT tắt ở cả hai phía. Client không có `ClientSessionCache`, nên không có vé phiên để resume (`src/quictransport/trust.go:125`). Relay đặt `Allow0RTT: false` và dùng `Listen`, không phải `ListenEarly` (`src/quictransport/params.go:154-168`, `src/quictransport/listener.go:95`).
- Retry (S-9, RFC 9000 §8.1.2) bật theo tải. Relay gửi Retry khi số bắt tay QUIC đang dở chạm ngưỡng `--retry-above` (mặc định 128, đặt 0 để tắt). Còn `--retry` bắt mọi client đi qua Retry. Khi bật, quic-go gọi `Transport.VerifySourceAddress` cho mỗi gói Initial không có token; hàm này đọc bộ đếm bắt tay đang dở (`src/quictransport/admission.go:77-79`, `src/quictransport/listener.go:74-78`, cờ ở `src/cli/cli.go:160-161`). Retry làm client tốn thêm một RTT, nhưng relay không giữ trạng thái nào cho tới khi client chứng minh được địa chỉ. Bộ đếm tăng khi quic-go tạo kết nối (`ConnContext`) và giảm khi listener nhận kết nối đã bắt tay xong, hoặc khi kết nối đóng giữa chừng (`src/quictransport/admission.go:87-125`, `src/quictransport/listener.go:130`).
- quic-go trả một Retry cho mỗi gói Initial không có token. ClientHello mang key share X25519MLKEM768 mặc định của Go dài hơn một gói Initial, nên client nhận hai Retry và chỉ xử lý gói đầu (RFC 9000 §17.2.5.2). `TestRetryOnlyAboveTheHandshakeThreshold` kiểm tra: client tới lúc đang có một bắt tay dở với ngưỡng 1 phải qua Retry; client tới lúc không còn bắt tay dở nào thì không.

### 1.4. Vòng đời kết nối phía client

**Code cho thấy:** `Dialer` giữ một kết nối cho mỗi cặp (địa chỉ relay, tên máy chủ TLS). Mọi `DialStream` của một lượt truyền mở stream trên kết nối đó, nên một lượt truyền chỉ tốn một lần bắt tay QUIC (`src/quictransport/dialer.go:34-56`, `src/quictransport/dialer.go:127-217`). Hai lời gọi đồng thời chờ chung một lần dial. Kết nối đã chết được quên đi và dial lại một lần.

**Gọi relay sẵn.** `ConnectAhead` (`src/croc/relay_ahead.go`) bắt đầu bắt tay QUIC trong lúc người dùng còn gõ mã, hoặc trong lúc sender còn liệt kê tệp. Client của lượt truyền sau đó dùng lại đúng `Dialer` và kết nối ấy, nên mỗi client vẫn chỉ có một kết nối (AC-3).

- Chỉ phần bắt tay QUIC và TLS chạy trước. Mật khẩu relay, tên room và khung PAKE chỉ đi khi đã có mã.
- Kết nối sẵn được dùng lại khi relay, tên máy chủ và mọi tùy chọn tin cậy giống hệt lượt truyền thật. Nếu liên kết nhận đổi sang relay khác, kết nối cũ bị đóng và client gọi relay mới.
- Không gọi sẵn khi có nhiều relay ứng viên, có địa chỉ IPv6 riêng, hoặc ở chế độ thí nghiệm N kết nối.
- Hệ quả: relay thấy IP của client và một kết nối rảnh trước khi người dùng nhập mã. Bỏ ngang câu hỏi mã thì kết nối được đóng.

Đóng kết nối (`src/quictransport/dialer.go:352-416`):

- Thành công (mã 0): đóng mọi stream bằng FIN, chờ relay kết thúc chúng (tối đa 3 s, `closeDrainTimeout`), rồi gửi CONNECTION_CLOSE mã 0 với lý do "transfer finished". Bước chờ này bảo đảm tin nhắn cuối của croc tới relay trước CONNECTION_CLOSE.
- Mã khác 0: hủy mọi stream bằng RESET_STREAM/STOP_SENDING mang mã đó, rồi gửi CONNECTION_CLOSE cùng mã. Chuỗi lý do cố định ("cancelled by user", "peer left"…), không chứa bí mật (S-6, `src/croc/quic_streams.go:133-154`).

Relay khi dừng gửi CONNECTION_CLOSE mã 4 ("relay shutting down") cho mọi kết nối, kể cả kết nối còn trong hàng chờ accept của quic-go. Nhờ vậy client biết ngay, không phải chờ hết idle timeout (`src/quictransport/listener.go:133-138`, `src/quictransport/listener.go:179-207`).

## 2. Stream (D2, D3)

**Code cho thấy:**

- Chỉ client mở stream, và tất cả là stream hai chiều. Client đặt `MaxIncomingStreams: -1`: relay không mở được stream nào về phía client (`src/quictransport/params.go:135-150`). Relay cho mỗi kết nối tối đa 66 stream hai chiều đồng thời: 1 control + 32 data, nhân đôi để chừa chỗ cho lần kết nối lại chồng lên stream cũ (`src/quictransport/params.go:101-104`).
- Stream đầu tiên mà client mở là control: `Send` và `Receive` gọi `NewConnection` cho room `<room>` trước mọi data channel (D2). Data channel `j` (từ 0 tới N−1) là một stream mới trên cùng kết nối, đi qua bắt tay relay với room `<room>-<j>` (`src/croc/croc.go:2825-2833`, `src/comm/comm.go:62-90`).
- `StreamConn` thỏa `net.Conn`, nên `comm.Comm` (khung tin của croc) chạy không đổi trên stream (`src/quictransport/stream.go:19-24`).

Ngữ nghĩa đóng stream (`src/quictransport/stream.go:108-203`):

| Thao tác | Frame QUIC | Dùng khi |
|---|---|---|
| `Close` | FIN; client còn đọc tiếp tối đa 3 s chờ FIN của relay, rồi STOP_SENDING mã 0 | kết thúc bình thường |
| `Close` sau khi người dùng hủy | như `CloseWithError(1)` | Ctrl-C (F-7) |
| `CloseGracefully(code)` | FIN cho dữ liệu đã xếp hàng + STOP_SENDING mang `code` | relay từ chối bắt tay: lời đáp "bad password" vẫn tới client |
| `CloseWithError(code)` ở relay | RESET_STREAM + STOP_SENDING mang `code` | chuyển tiếp lỗi của peer |
| `CloseWithError(code)` ở client | RESET_STREAM mang `code`, rồi đọc tiếp tới khi relay đáp | hủy, báo lỗi của mình |

`Close` đánh thức một `Read` đang chặn đúng như `net.Conn` yêu cầu. quic-go chỉ cho một `Read` chạy một lúc, nên `Close` đặt read deadline về hiện tại thay vì `CancelRead`, rồi mới đọc cạn (`src/quictransport/stream.go:113-169`). Lỗi đọc/ghi được bọc thành `ClosedError`, giữ lại mã ứng dụng, cho biết mã đến từ peer hay từ phía mình, và cho biết có phải timeout không (`src/quictransport/stream.go:244-295`).

Client chờ relay đáp vì QUIC chỉ báo CONNECTION_CLOSE một lần: gói đó mất thì peer bên kia phải đợi hết 30 s idle timeout mới biết. RESET_STREAM thì được gửi lại tới khi có ACK. `Dialer.Close` với mã khác 0 vì vậy chờ các stream được relay kết thúc, tối đa 2 PTO + 1 RTT và không quá 1 s, rồi mới đóng kết nối (`TestCancelSurvivesLostPackets`: mất 3 gói ngay lúc hủy, peer vẫn biết trong vòng 5 s).

## 3. Relay: bắt tay, ghép room, chép byte (D4)

### 3.1. Bắt tay relay trên từng stream

**Code cho thấy:** relay đọc frame đầu tiên của stream (giới hạn kích thước, hạn `--first-message-timeout`), rồi rẽ nhánh (`src/tcp/tcp.go:504-652`):

1. `ping` → trả `pong`. Đây là phép đo độ trễ relay của croc.
2. Yêu cầu fast admission (`croc-fast-admission-v1:` + token + room) → kiểm token rồi nhận room ngay, không PAKE (mục 3.2).
3. Yêu cầu vào trực tiếp (`croc-quic-direct/1` + JSON gồm mật khẩu relay và room) → kiểm mật khẩu bằng so sánh thời gian hằng, trả banner, địa chỉ IP công khai của client và token capability, rồi nhận room (`src/tcp/direct.go`). Đây là cách client từ 17/12 dùng. Nó tốn một vòng client–relay.
4. Ngược lại là bắt tay relay đầy đủ của croc, dành cho client cũ: PAKE `siec` với khóa yếu → salt → mật khẩu relay mã hóa AES-GCM → relay trả banner và địa chỉ IP công khai của client (kèm token capability nếu có) → client gửi tên room đã mã hóa.

**Vì sao bỏ được PAKE với relay:** croc v11 cần nó vì TCP của croc không mã hóa. Ở đây mọi stream nằm trong TLS 1.3 với relay đã được kiểm chứng chỉ, nên mật khẩu relay và tên room không lộ trên đường. Relay cũ không hiểu khung đầu tiên thì đóng stream; client mở stream khác và chạy PAKE (`ErrDirectAdmissionUnsupported`). Chỉ EOF được coi là dấu hiệu relay cũ.

**Khung gửi sớm.** Receiver gửi luôn hai khung dành cho peer (`handshake` và lời đề nghị PAKE) ngay sau yêu cầu vào phòng, không chờ relay trả lời (`handshakeDirect`, `earlyReceiverFrames`). Relay chỉ đọc đúng một khung trước khi ghép room, nên hai khung này nằm lại trong bộ đệm của stream và tới peer ngay khi room được ghép. Nếu relay từ chối, chúng bị bỏ cùng stream.

Tên room là chuỗi hex của một digest dẫn xuất từ mã bí mật (`src/codephrase/codephrase.go:258`, `src/codephrase/codephrase.go:323`), tách khỏi passphrase của PAKE giữa hai peer. Relay chỉ thấy digest này, không thấy mã (AC-7).

### 3.2. Fast admission cho data stream

**Code cho thấy:** khi control stream đi qua bắt tay đầy đủ, relay cấp một token HMAC-SHA256 (`src/tcp/capability.go:89-113`). Token gắn với:

- phiên bản relay (`Instance`);
- IP nguồn;
- room cha;
- số data stream tối đa;
- hạn 30 s;
- một nonce.

Data stream gửi token kèm room `<cha>-<j>`. Relay kiểm chữ ký, nguồn, hạn, hậu tố `j` < tối đa, và chống phát lại theo cặp (nonce, `j`) (`src/tcp/capability.go:115-158`). Data stream nhờ đó bỏ được một PAKE mỗi stream. Đây là tính năng sẵn có của croc v11, giữ nguyên.

Fast admission chỉ bật khi relay được tạo kèm `tcp.WithFastAdmission`. Lệnh `croc relay` làm vậy (`src/cli/cli.go:1182-1212`), nên mọi số đo trong lab đều có nó. Relay dựng bằng `tcp.RunCtx` (`src/tcp/ctx.go:56-58`) thì không có: mỗi data stream đi qua bắt tay đầy đủ và tính vào giới hạn theo nguồn của mục 3.6. Vì thế các test nghiệm thu (`src/croc/acceptance_test.go`, `src/tcp/ac7_security_test.go`) dựng relay với đúng các tùy chọn của lệnh `croc relay`.

### 3.3. Ghép room

**Code cho thấy** (`src/tcp/tcp.go:140-185`, `src/tcp/tcp.go:654-766`):

- Peer đầu tiên tạo room và nhận "ok". Trong lúc chờ, relay gửi byte keep-alive `0x01` cho nó mỗi giây (`src/tcp/tcp.go:410-449`).
- Peer thứ hai nhận "ok" và bắt đầu ống chép.
- Peer thứ ba nhận "room full".
- Khi số room đang chờ đạt `--max-rooms-open` (mặc định 128), room chờ lâu nhất bị đuổi.

Ghép theo tên room, không theo stream ID hay thứ tự. Stream data `j` của sender gặp đúng stream data `j` của receiver, dù hai bên mở chúng theo thứ tự nào.

### 3.4. Chép byte và áp lực ngược

**Code cho thấy:** `pipeWithProtocol` chạy hai `io.CopyBuffer`, mỗi chiều một bộ đệm 64 KiB lấy từ pool (`src/tcp/tcp.go:872-918`). Relay không có hàng đợi riêng. Khi peer nhận đọc chậm, cửa sổ luồng QUIC của stream đích đầy, `Write` của relay chặn, relay ngừng đọc stream nguồn, và cửa sổ của stream nguồn không được mở rộng nữa. Áp lực ngược đi từ đầu nhận về tận đầu gửi, chỉ bằng cơ chế kiểm soát luồng của QUIC (RFC 9000 §4). Bộ nhớ mỗi cặp stream ở relay bị chặn trên bởi 2 × 64 KiB cộng cửa sổ nhận của quic-go (D4).

### 3.5. Chuyển tiếp lỗi

**Code cho thấy:** chiều chép nào kết thúc trước quyết định số phận cặp stream (`src/tcp/tcp.go:901-914`, `src/quictransport/stream.go:297-320`):

- FIN sạch (EOF), hoặc mã 0 → không hủy; FIN được chuyển tiếp khi room bị xóa.
- RESET_STREAM/CONNECTION_CLOSE có mã ≠ 0 → hủy cả hai stream với đúng mã đó.
- Kết nối mất không có mã: idle timeout → mã 5; stateless reset hoặc lỗi transport → mã 4.

### 3.6. Từ chối và giới hạn (S-8, S-9, S-10)

**Code cho thấy:**

- Bắt tay relay thất bại thì stream bị đóng bằng `CloseGracefully` (qua `closeStreamWithCode`) với mã lý do (`src/tcp/tcp.go:361-383`, `src/tcp/tcp.go:949-957`): sai mật khẩu relay → 2; hết hạn bắt tay → 5; mọi lỗi giao thức khác → 3. Lời đáp đã xếp hàng (ví dụ "bad password" đã mã hóa) vẫn tới client trước FIN; STOP_SENDING mang mã chặn dữ liệu tiếp theo. Stream chưa qua bắt tay không bao giờ được ghép, nên stream trên một kết nối chưa xác thực hoặc chưa ghép chỉ có thể kết thúc bằng mã 2, 3 hoặc 5 (S-10).
- Giới hạn của relay đều có cờ (`src/cli/cli.go:155-172`, `src/tcp/defaults.go:5-28`):

| Giới hạn | Mặc định | Vượt thì |
|---|---|---|
| Kết nối QUIC đồng thời, mỗi IP nguồn (`--max-conns-per-source`) | 72 | relay từ chối kết nối mới bằng CONNECTION_REFUSED trước khi bắt tay; client báo "relay … refused the QUIC connection" (`src/quictransport/admission.go:87-100`, `src/quictransport/dialer.go:262-263`) |
| Bắt tay QUIC đang dở, toàn relay (`--retry-above`) | 128 | relay trả Retry, client phải chứng minh địa chỉ (§1.3) |
| Bắt tay relay đang dở, toàn relay | 256 | stream bị đóng, sự kiện `relay-handshake-rejected` |
| Bắt tay relay đang dở, mỗi IP nguồn | 72 | như trên |
| Từ lúc nhận stream tới frame đầu | 1 phút | mã 5 |
| Toàn bộ bắt tay | 5 phút | mã 5 |
| Room đang chờ | 128 | đuổi room chờ lâu nhất |
| Lượt vào room mỗi IP nguồn / mỗi room | 30 trong 1 phút | trả "rate limited" (`src/tcp/admission.go:37-79`) |
| Stream đồng thời mỗi kết nối | 66 | quic-go không cấp thêm credit stream |

Data stream có capability chỉ tính vào giới hạn theo room, không tính vào giới hạn theo nguồn. Nếu không, một lượt truyền 32 stream sẽ tự chặn mình (`src/tcp/admission.go:62-65`).

Capability chỉ sống 30 s, còn sender thường chờ receiver lâu hơn thế. Sau 30 s, 32 data stream của sender từng bị tính là 32 lượt vào của client mới và chạm mức 30 lượt mỗi phút. Vì vậy relay nhớ room điều khiển của từng kết nối QUIC (`controlRooms`, `src/tcp/control_rooms.go`): stream vào `<room>-<j>` trên đúng kết nối đã vào `<room>` được tính như có capability, mỗi `j` một lần. Mục nhớ này bị xóa khi kết nối đóng. Client không đưa ra token đã quá 25 s.

Hai giới hạn đầu nằm ở tầng QUIC, trước mọi giới hạn của bắt tay relay. Mỗi peer giữ một kết nối QUIC cho cả lượt truyền (§1.4), nên mức 72 bằng 72 lượt truyền đồng thời sau cùng một địa chỉ NAT, ngang giới hạn bắt tay relay theo nguồn. Bộ đếm theo nguồn tính cả kết nối đang bắt tay. Địa chỉ nguồn lúc đó chưa được kiểm chứng, nên kẻ giả địa chỉ có thể chiếm chỗ của một IP khác. Chỗ đó được trả khi bắt tay hết hạn. Nếu kẻ đó mở nhiều bắt tay hơn ngưỡng Retry, relay đòi chứng minh địa chỉ, và kẻ giả địa chỉ không qua được bước này. Harness đo chạy relay với `--max-conns-per-source 0`. Lý do: chế độ N kết nối × 1 stream của E5 mở tới 33 kết nối mỗi peer, và một lượt bị ngắt vì timeout để kết nối của nó lại relay tới hết idle timeout (`benchmark/harness/bench.py:394-402`). Ngưỡng Retry giữ mặc định. Lượt nhiều bắt tay nhất là E5 với N = 32: 66 bắt tay cùng lúc, dưới ngưỡng 128, nên không lượt đo nào phải đi qua Retry.

## 4. Lớp ứng dụng croc trên stream

### 4.1. Phần chung với croc

**Code cho thấy:** phần trên stream control là giao thức croc: PAKE giữa hai peer (mã hóa đầu-cuối), thông tin tệp, yêu cầu của receiver, các chunk mã hóa AES-GCM trên data stream. croc-quic thêm ba feature vào danh sách feature trao đổi trong PAKE (`src/croc/tailcat_negotiation.go`):

- `croc-quic-streams=N`: số data stream, N từ 1 tới 32;
- `croc-quic-chunk=B`: số byte dữ liệu tệp mỗi chunk, từ 4 KiB tới 16 MiB;
- `croc-quic-pipeline-1`: hiểu đường ống ở mục 4.2.

**PAKE ít lượt hơn.** Với `--pake auto`, lời đề nghị SPAKE2 của receiver mang kèm bước 1 của PAKE hậu lượng tử trong trường `x` (`src/croc/pq.go`, `src/pakekey/PQ.md`). Sender chọn một trong hai:

- nếu hỗ trợ PQ, nó trả lời thẳng bằng bước 2; không còn lượt `pake-select` (bớt một RTT đầu-cuối);
- nếu không, nó bỏ qua trường lạ và đi tiếp với SPAKE2.

Mỗi bên chỉ hoàn tất một nhánh và hủy trạng thái của nhánh kia, nên mỗi lượt chạy vẫn chỉ cho kẻ tấn công một lần đoán mã. Cả hai lời chào đều đã che mật khẩu như trước. Relay cắt trường `x` thì phiên quay về cách cũ; relay sửa nó thì bản ghi (transcript) lệch và phiên hỏng (`TestEarlyPQFrame`, `TestAlteredEarlyPQFrameFailsTheTransfer`).

Receiver ghi nhận hai giá trị này (`src/croc/pq.go:62-107`) và dùng chúng thay cho `--streams`/`--chunk-size` của chính nó (`src/croc/quic_streams.go:75-85`, `src/croc/quic_streams.go:119-131`). Giá trị ngoài khoảng bị bỏ qua (`src/croc/quic_streams.go:25-40`, `src/croc/quic_streams.go:58-73`). `--no-multiplexing` nghĩa là 1 stream.

Phân phối chunk (D6): với mỗi tệp, `requestedChunkQueue` giao từng offset cho đúng một worker. Mỗi data stream có một worker lấy chunk tiếp theo từ hàng đợi chung (`src/croc/chunk_queue.go:13-32`). Stream nào nhanh thì lấy nhiều chunk hơn.

### 4.2. Đường ống truyền tệp (`croc-quic-pipeline-1`)

Giao thức của croc đi từng đơn vị dữ liệu một, mỗi đơn vị là một tệp lớn hoặc một gói tệp nhỏ: receiver xin, sender báo, receiver báo sẵn sàng, dữ liệu đi, hai bên xác nhận. Đường truyền rảnh hai tới ba RTT cho mỗi đơn vị, và byte đầu tiên cũng phải chờ ngần ấy sau PAKE. Khi cả hai bên công bố `croc-quic-pipeline-1`, các data stream bận liên tục từ danh sách tệp tới byte cuối (`src/croc/pipeline.go`, `pipeline_send.go`, `pipeline_receive.go`).

| Bước | Ai | Nội dung |
|---|---|---|
| 1 | cả hai | Mở N data stream ngay khi thấy peer có feature, tức trong lúc PAKE còn chạy. Chưa gửi hay đọc gì trên đó trước khi peer chứng minh nó biết mã |
| 2 | sender | `fileinfo`: danh sách tệp, gửi ngay khi PAKE xong. Không chờ băm: hash còn thiếu đi sau trong `file-hashes` |
| 3 | sender | Đơn vị số 1 (tệp đầu, hoặc gói các tệp nhỏ đầu) đi liền sau danh sách, tối đa 8 MiB (`earlyCredit`). Receiver giữ phần này trong cửa sổ nhận QUIC cho tới khi người dùng trả lời |
| 4 | receiver | Để dữ liệu đó nằm yên trong bộ đệm QUIC tới khi người dùng đồng ý và nơi ghi đã được kiểm, rồi trả lời `go` hoặc `drop` trong `pull` đầu tiên |
| 5 | receiver | `pull`: xin trước các đơn vị tiếp theo, tổng tối đa 32 MiB hoặc 64 đơn vị đang chờ; xin thêm khi dữ liệu tới |
| 6 | receiver | `finished` sau khi mọi tệp đã ghi xong và đúng hash. Đây là tin nhắn cuối, không ai trả lời nó |

- **Đơn vị dữ liệu:** một tệp, hoặc một gói tệp nhỏ. Tệp tới 1 MiB vào gói; mỗi gói tối đa 2 MiB và 1.024 tệp.
- **Khung dữ liệu**, nằm trọn trong phần mã hóa AES-GCM: 4 byte (số của đơn vị dịch trái một bit, bit 0 báo có nén), 8 byte vị trí trong đơn vị, rồi dữ liệu của một chunk. Chunk của nhiều đơn vị có thể đi xen kẽ trên N stream.
- **Chống sửa và phát lại:** receiver giữ một bitmap cho mỗi đơn vị và từ chối chunk trùng, chunk ngoài phạm vi hoặc của đơn vị chưa xin.
- **Kiểm hash:** một gói được kiểm hash trong bộ nhớ trước khi bất kỳ tệp nào của nó được ghi. Tệp lớn được ghi khi dữ liệu tới, băm cùng lúc, và chỉ được tính là xong khi hash đúng. Bước đọc lại cả tệp để băm của croc không còn.
- **Giới hạn:** receiver xin nhiều hơn 4 lần cửa sổ 64 đơn vị trong một `pull` thì sender coi là lỗi giao thức, không cấp phát theo số đó.
- **Ghi đè:** tệp có sẵn chỉ bị đổi kích thước khi chunk đầu tiên của nó tới. Lượt truyền hỏng hoặc bị hủy sớm không đụng tới các tệp chưa đến lượt. Câu trả lời ghi đè của người dùng được nhớ qua các lần nối lại.
- **`--stdout`:** mỗi tệp được in một lần, ngay khi xong, rồi bị xóa khỏi đĩa. Mất kết nối hay bị hủy giữa chừng cũng không để lại tệp dở.
- **Nén:** như croc, mỗi chunk của tệp nén được thì nén bằng DEFLATE. croc chỉ mã hóa Huffman; croc-quic dùng DEFLATE mức 1, tức tìm cả đoạn lặp, nên mã nguồn và JSON còn 13–31 % thay vì 59–65 %. Định dạng không đổi, client cũ đọc được (`src/compress/compress.go`).
- **Không fsync:** croc-quic không ép hệ điều hành ghi xuống đĩa sau mỗi tệp, như `cp` hay `curl`. Mất điện ngay sau khi nhận xong thì tệp vừa nhận có thể chưa nằm trên đĩa; croc v11 có fsync.
- **Không dùng đường ống khi:** sender chạy `--ask`, chọn `--hash` khác xxhash, peer là bản cũ, hoặc đặt `CROC_NO_PIPELINE=1` (chỉ dùng để so sánh).

### 4.3. Tiếp tục lượt truyền dở

Tiếp tục lượt truyền dở (D5): giữ nguyên cơ chế của croc. Receiver tính dải chunk còn thiếu của tệp đang dở (`utils.MissingChunksFile`) và gửi cho sender trong yêu cầu; sender chỉ gửi các dải đó (`src/croc/croc.go:3318-3330`, `src/croc/croc.go:3152-3157`). Dải chunk là dạng nén của bitmap trong D5. Độ tin cậy từng byte do QUIC lo; croc không gửi lại gì ở tầng ứng dụng.

## 5. Mã lỗi ứng dụng (D7)

Định nghĩa ở `src/quictransport/params.go:25-60`. Phía client ánh xạ lỗi sang mã ở `src/croc/quic_streams.go:195-222`. Hai phép ánh xạ cần nêu riêng: PAKE giữa hai peer thất bại (lỗi `errPasswordMismatch`, `src/croc/croc.go:619`) → 2; một chunk không qua kiểm AEAD, tức dữ liệu bị sửa trên đường → 3.

| Mã | Tên | Ai gửi | Peer bên kia phản ứng |
|---|---|---|---|
| 0 | completed | client khi xong; STOP_SENDING sau FIN | kết thúc bình thường |
| 1 | cancelled by user | client bị Ctrl-C (context hủy) | dừng hẳn, không kết nối lại (F-7) |
| 2 | authentication failed | relay (sai mật khẩu relay); client (PAKE giữa hai peer thất bại) | dừng hẳn |
| 3 | protocol error | relay (bắt tay hỏng); client | dừng hẳn |
| 4 | peer left | relay (peer mất, relay tắt); client (lỗi ngắt kết nối) | được phép kết nối lại theo logic của croc |
| 5 | timeout | relay (hết hạn bắt tay, idle timeout); client | được phép kết nối lại |
| 6 | internal error | client (lỗi khác, ví dụ không ghi được tệp) | dừng hẳn |

`peerEndedTransfer` coi 1, 2, 3 và 6 từ phía bên kia là kết thúc hẳn. Vòng kết nối lại của croc dừng ngay thay vì chờ một peer đã đi. Relay không bao giờ tự sinh mã 6, nên mã này luôn do peer gửi khi chính nó hỏng (đĩa đầy, tệp nguồn đổi giữa chừng); trước 17/12 bên kia hiểu nhầm là rớt mạng và thử nối lại cho tới khi hết lượt.

**Mã phải đi trên stream, không chỉ trên CONNECTION_CLOSE.** Relay ghép stream, không ghép kết nối. Khi một stream kết thúc bằng FIN, relay coi cặp stream đã xong sạch (mục 3.5), và mã trong CONNECTION_CLOSE tới sau không còn đường tới peer. Vì vậy, khi một lượt truyền kết thúc vì lỗi, mọi stream của nó, kể cả control stream, đóng bằng mã của lỗi thay vì FIN. `Dialer.FailWith(code)` (`src/quictransport/dialer.go:296-313`) đổi mọi `StreamConn.Close` từ lúc đó thành RESET_STREAM + STOP_SENDING với mã ấy; `ClearFailure` trả lại FIN cho lượt sau. croc gọi `FailWith` qua `setStreamCloseCode` (`src/croc/quic_streams.go:156-179`) ở hai chỗ, trước khi stream bị đóng:

- khi `transfer()` trả về lỗi, trước khi đóng control stream rồi tới data stream (`src/croc/croc.go:2171-2180`, `src/croc/croc.go:2125-2132`);
- khi một worker báo lỗi qua `attempt.report`, trước khi report đóng control stream (`src/croc/croc.go:2113-2120`, `src/croc/croc.go:689-694`). Lỗi mất data stream là ngoại lệ, vẫn đóng bằng FIN: peer có thể đã đi, hoặc lượt truyền vừa xong.

**Khi bên lỗi đã nói rõ lý do.** Lỗi mang mã 6 đi kèm tin nhắn `error` của croc trên control stream. Nếu tin đó đã gửi, control stream kết thúc bằng FIN thay vì RESET_STREAM, vì RESET_STREAM có thể hủy chính tin nhắn chưa tới. Bên kia đọc theo hai quy tắc, để không nhầm một peer đã bỏ cuộc với rớt mạng:

- data stream kết thúc bất ngờ thì chờ control stream nói lý do, tối đa 1 s (`reasonGrace`). Mất mạng thật làm mọi stream hỏng cùng lúc nên không phải chờ;
- ghi vào control stream hỏng thì đọc nốt những gì peer đã gửi trước khi kết luận (`controlReader.lastWords`).

Trước 17/12, sender trả lời "không" ở câu hỏi của `--ask` làm receiver treo 9/12 lần thử (`TestSenderDeclines`).

Thứ tự này do test AC-7 chạy với `-race` phát hiện. Ở ca sai mã, bên phát hiện PAKE hỏng từng đóng control stream bằng FIN trước khi gửi mã, nên 5/10 lần bên kia chỉ thấy EOF thay vì mã 2. Sau khi sửa, `TestAC7WrongCodeWritesNoFileByte` và `TestAC7TamperedCiphertextFailsTheTransfer` qua 10/10 lần với `-race`: bên kia nhận mã 2, hoặc mã 3 khi ciphertext bị sửa.

## 6. Hủy bởi người dùng (F-7)

**Code cho thấy:**

1. Ctrl-C hủy context của lệnh. `Dialer.CancelWith(ctx)` đã gắn dialer vào context đó (`src/croc/ctx.go:74`, `src/quictransport/dialer.go:275-294`).
2. Từ lúc ấy mọi `StreamConn.Close` hủy stream bằng mã 1, không dùng FIN. Đây là chủ ý: code dọn dẹp của croc đóng stream ngay khi thấy hủy, và một FIN ở đây sẽ chạy đua với CONNECTION_CLOSE mang mã (`src/quictransport/stream.go:108-122`, `dialer.go:299-311`). Lượt truyền lỗi vì lý do khác dùng cùng cơ chế với mã của lỗi (mục 5).
3. Khi `Send`/`Receive` trả về, `closeQUIC` gửi CONNECTION_CLOSE mã 1, kể cả khi lỗi trả về là hệ quả của việc hủy chứ không phải `context.Canceled` (`src/croc/quic_streams.go:141-148`).
4. Relay nhận mã 1 trên stream của peer đó và hủy stream đã ghép với cùng mã (mục 3.5). Peer bên kia thấy `ClosedError{Code: 1, Remote: true}`, coi đó là kết thúc có chủ ý và dừng.

**Kiểm thử cho thấy** receiver dừng trong vòng 5 s sau khi sender bị hủy, đúng giới hạn của AC-6 (`TestSenderCancelStopsReceiverPromptly`, `src/croc/cancel_code_test.go:22`).

## 7. Trạng thái của một client (D8)

**Lệch đặc tả:** không có kiểu máy trạng thái tường minh. Các trạng thái của D8 tồn tại ngầm trong mốc thời gian, cờ vòng đời của croc (`src/croc/client_state.go:13-20`) và trạng thái của `quictransport`.

| Trạng thái D8 | Điều kiện trong code | Mốc đo |
|---|---|---|
| IDLE | chưa dial | — |
| CONNECTING | `Dialer.dial` đang chạy | T0 `dial-start`, `transport-dial-start` |
| CONNECTED | bắt tay QUIC xong (`quic.DialAddr` trả về) | T1 `transport-connected` |
| AUTHENTICATED | bắt tay relay xong trên control stream (nhận banner) | `relay-control-ready` (receiver) |
| PAIRED | relay trả "ok" và tin nhắn đầu tiên của peer tới | T2 `peer-first-message` |
| KEYED | PAKE giữa hai peer xong (`Step1ChannelSecured`) | T3 `peer-pake-complete` |
| TRANSFERRING | `Step2`…`Step4` | T4 `first-data-frame-received`, T5 `last-byte-written` |
| COMPLETED | `SuccessfulTransfer`, hash khớp; đóng mã 0 | T6 `transfer-verified` |
| FAILED / CANCELLED | lỗi; đóng với mã 2–6 / mã 1 | trường `error` trong dữ liệu thô |

## 8. Chỗ lệch so với đặc tả và lý do

| Quyết định | Đặc tả | Cài đặt | Lý do / hệ quả |
|---|---|---|---|
| D3 | data stream một chiều do sender mở, header `version \| stream_index` rồi tới frame | stream hai chiều, mỗi data stream đi qua bắt tay relay với room `<room>-<j>`, khung tin croc giữ nguyên | Giữ nguyên giao thức relay và cách ghép theo room của croc, nên relay vẫn chỉ chép byte và mã relay gần như không đổi. `stream_index` nằm trong tên room đã mã hóa thay vì header rõ. Cái giá: mỗi data stream tốn một trao đổi admission (fast admission, không PAKE), và chiều ngược của data stream chỉ mang byte điều khiển ít ỏi của croc. |
| D6 | hàng đợi chunk chung cho N worker; xen kẽ chunk của nhiều tệp (SHOULD) | hàng đợi chunk chung cho N worker; từ 17/12 nhiều đơn vị dữ liệu cùng nằm trên đường (mục 4.2). Với peer cũ: hàng đợi theo từng tệp, các tệp đi lần lượt | E8 đo bản tuần tự. |
| D8 | máy trạng thái có KEYED | trạng thái ngầm (mục 7) | Hành vi và mốc đo khớp D8, nhưng không có kiểu FSM riêng để kiểm thử chuyển trạng thái. |
| S-3 | `InsecureSkipVerify` chỉ trong test | có trong chế độ pin, kèm `VerifyConnection` bắt buộc | Mục 1.2. |
| D9 | tham số QUIC từ BDP | đúng như vậy | `quic-params.md`. |

Các tính năng của croc v11 không còn trong croc-quic vì chúng mở lưu lượng ngoài QUIC (QO-1): local relay và tìm peer trong LAN (`DisableLocal` luôn bật; `--local`/`--ip` bị từ chối ở `src/croc/quic_streams.go:91-97`), proxy SOCKS5/HTTP, tailcat/DERP, relay công cộng tự chọn. DNS để phân giải tên relay vẫn giữ. Không có dự phòng TCP (QO-2): khi UDP bị chặn, client báo lỗi nêu rõ UDP trong vòng 10 s (`src/quictransport/dialer.go:252-271`).

## 9. Trình tự một lượt truyền

```mermaid
sequenceDiagram
    autonumber
    participant S as Sender
    participant R as Relay (UDP 9009)
    participant C as Receiver
    C->>R: QUIC Initial … Handshake (TLS 1.3, ALPN croc-quic/1)
    C->>R: stream 0: vào trực tiếp (mật khẩu relay, room <room>), handshake, lời đề nghị PAKE
    R-->>C: banner + capability, "ok" (chờ peer, keep-alive 0x01 mỗi giây)
    S->>R: QUIC Initial … Handshake (T0 → T1)
    S->>R: stream 0: vào trực tiếp, room <room>
    R-->>S: "ok": hai control stream được ghép; lời đề nghị của receiver đã nằm sẵn (T2)
    S-)C: PAKE bước 2; features croc-quic-streams=N, croc-quic-chunk=B, croc-quic-pipeline-1
    par N data stream mỗi bên, j = 0 … N−1, trong lúc PAKE
        S->>R: stream mới: room <room>-<j>
        C->>R: stream mới: room <room>-<j>
    end
    C-)S: PAKE bước 3 và thẻ xác nhận A (T3 ở sender)
    S-)C: thẻ xác nhận B, danh sách tệp, đơn vị dữ liệu số 1 (T4)
    C->>C: người dùng đồng ý
    C-)S: pull: "go", các đơn vị tiếp theo
    S-)C: chunk AES-GCM trên N data stream (… T5)
    C->>C: hash đúng (T6)
    C-)S: finished
    S->>R: FIN mọi stream, CONNECTION_CLOSE mã 0
    C->>R: FIN mọi stream, CONNECTION_CLOSE mã 0
```

Sơ đồ là lượt giữa hai bản từ 17/12, receiver vào phòng trước. Bước 2 ghi rút gọn: receiver gửi yêu cầu vào phòng, `handshake` và lời đề nghị PAKE (SPAKE2 kèm bước 1 của PQ) trong một lượt. Với peer cũ, data stream mở sau PAKE, và mỗi tệp đi qua vòng yêu cầu–báo–sẵn sàng–xác nhận của croc.

Theo RFC 9000 §2.1, stream hai chiều do client mở có ID 0, 4, 8… theo thứ tự mở. Control stream là stream 0; các data stream mở song song nên ID của data stream `j` không cố định. Relay không dùng ID để ghép; ID chỉ xuất hiện trong log.
