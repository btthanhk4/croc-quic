# Phân tích RFC QUIC cho Croc-QUIC

*Tài liệu nghiên cứu. Đối chiếu RFC 9000, 9001, 9002 và 9308 với thiết kế Croc-QUIC: croc v11.7.2 chuyển toàn bộ transport TCP sang QUIC v1 bằng quic-go v0.66.0. Lập ngày 14/12/2026.*

## 0. Nguồn và quy ước

**Nguồn RFC.** Toàn văn tải từ `https://www.rfc-editor.org/rfc/rfc{9000,9001,9002,9308}.txt`. Các mục được trích đều đọc trực tiếp; vài câu then chốt được đối chiếu thêm với bản HTML. "§" là số mục trong các văn bản này.

**Nguồn quic-go.** `go doc` của `github.com/quic-go/quic-go` v0.66.0 (Go 1.27.5) và mã nguồn module.

**Nhãn.**
- **[go doc]**: tài liệu API quic-go.
- **[mã nguồn: tệp]**: quan sát trong mã nguồn quic-go v0.66.0 hoặc Go 1.27.5.
- **(kiến thức nền)**: không lấy từ văn bản đã đọc.
- **(chưa kiểm chứng)**: chưa xác nhận được.
- **(đề xuất)**: quyết định của nhóm, không phải yêu cầu RFC.
- PHẢI / KHÔNG ĐƯỢC / NÊN / CÓ THỂ tương ứng MUST / MUST NOT / SHOULD / MAY.

**Thiết kế được phân tích.** Mỗi client mở một kết nối QUIC v1 tới UDP 9009 của relay (ALPN `croc-quic/1`, TLS 1.3, xác thực relay bằng CA công khai, tệp CA riêng hoặc pin SHA-256; không 0-RTT, migration, HTTP/3). Stream hai chiều đầu tiên là control stream, sau đó là N data stream (1–32, mặc định 4). Relay ghép stream theo (session, chỉ số), chép byte, không giải mã PAKE + AES-GCM. Mã lỗi ứng dụng: 0 hoàn tất, 1 hủy, 2 xác thực thất bại, 3 lỗi giao thức, 4 peer rời đi, 5 hết thời gian, 6 lỗi nội bộ.

## 1. Stream

### 1.1. Stream ID và hai bit thấp

Stream ID là số 62 bit, duy nhất trong một kết nối và KHÔNG ĐƯỢC dùng lại (RFC 9000 §2.1). Hai bit thấp xác định loại stream (§2.1, Table 1):
- Bit 0x01 là bên khởi tạo: 0 = client, 1 = server.
- Bit 0x02 là hướng: 0 = hai chiều, 1 = một chiều.

Stream cùng loại có ID tăng dần. Dùng một ID lệch thứ tự sẽ ngầm mở mọi stream cùng loại có ID nhỏ hơn (§2.1, §3.2). Mọi stream của Croc-QUIC thuộc loại 0x00 (client khởi tạo, hai chiều), nên có ID 0, 4, 8, … (suy ra từ §2.1).

Relay ghép theo (session, chỉ số) thay vì theo ID vì hai lý do:
- ID chỉ có nghĩa trong một kết nối (§2.1), còn sender và receiver là hai kết nối khác nhau.
- RFC 9308 §4 khuyên ứng dụng "query for these properties rather than attempting to infer them from the stream ID", và không giả định ID của stream chưa được cấp phát.

`OpenStream`/`OpenStreamSync` của quic-go không báo gì cho peer. Peer chỉ `AcceptStream` được khi stream đã có dữ liệu, hoặc đã bị reset hay đóng [go doc]. Vì vậy client phải ghi header (session, chỉ số) ngay sau khi mở stream (đề xuất).

### 1.2. Hướng và thứ tự

- Stream một chiều chỉ chở dữ liệu từ bên khởi tạo; stream hai chiều cho phép cả hai phía gửi (§2.1).
- QUIC không bảo đảm thứ tự giữa các stream (§2).
- Trong một stream, endpoint PHẢI giao byte theo thứ tự và đệm phần đến lệch thứ tự, trong giới hạn flow control (§2.2). Ranh giới STREAM frame không được giữ nguyên (§2.2).
- RFC 9308 §4: "A single stream provides ordering"; "Multiple streams provide concurrency".

⇒ Mỗi khối dữ liệu phải mang offset trong tệp (đề xuất).

### 1.3. Trạng thái (RFC 9000 §3)

- **Phần gửi** (§3.1): Ready → Send → Data Sent (đã gửi FIN) → Data Recvd (đã được ACK hết; trạng thái cuối). Ứng dụng hủy hoặc nhận STOP_SENDING ⇒ RESET_STREAM → Reset Sent → Reset Recvd.
- **Phần nhận** (§3.2): Recv → Size Known (đã nhận FIN) → Data Recvd → Data Read (trạng thái cuối); nhận RESET_STREAM ⇒ Reset Recvd → Reset Read.
- **Stream hai chiều** được coi là "closed" khi cả hai phần đều ở trạng thái cuối (§3.4).

Trong quic-go, `Stream.Close()` chỉ đóng chiều gửi [go doc]. Vì vậy chiều ngược (receiver → sender) cũng phải được `Close()` hoặc `CancelRead`. Nếu không, stream treo ở trạng thái half-closed và vẫn chiếm hạn mức stream (đề xuất, dựa trên §3.4 và §19.11).

### 1.4. FIN, RESET_STREAM và STOP_SENDING

**FIN.** Kết thúc sạch bằng STREAM frame có bit FIN (§2.4). Final size luôn được truyền tin cậy, bất kể stream kết thúc theo cách nào (§4.5).

**RESET_STREAM (0x04).**
- Chấm dứt đột ngột phần gửi; frame mang mã lỗi ứng dụng và Final Size.
- Sau đó bên gửi ngừng gửi và gửi lại STREAM frame của stream này; bên nhận có thể bỏ dữ liệu đã nhận (§19.4).
- Chỉ chấm dứt một chiều (§4.4).
- "MUST only be instigated by the application protocol" (§11.2).

**STOP_SENDING (0x05).**
- Báo rằng dữ liệu đến đang bị bỏ theo yêu cầu của ứng dụng, và đề nghị peer ngừng gửi (§19.5).
- Bên nhận frame PHẢI trả RESET_STREAM nếu stream ở Ready hoặc Send, CÓ THỂ hoãn ở Data Sent, và NÊN chép mã lỗi (§3.5).
- Muốn đóng cả hai chiều: gửi RESET_STREAM cho chiều mình gửi và STOP_SENDING cho chiều kia (§3.5).
- Dữ liệu đến sau STOP_SENDING vẫn được tính vào flow control (§3.5).

**Ánh xạ sang quic-go.**

| Thao tác | Frame QUIC | Nguồn |
|---|---|---|
| `Close()` | FIN | [go doc] |
| `CancelWrite(code)` | RESET_STREAM | [mã nguồn: send_stream.go] |
| `CancelRead(code)` | STOP_SENDING | [mã nguồn: receive_stream.go] |

- Thao tác trên stream đã bị hủy trả `*StreamError{StreamID, ErrorCode, Remote}` [go doc].
- Khi nhận STOP_SENDING, quic-go tự gửi RESET_STREAM với cùng mã lỗi [mã nguồn: send_stream.go, `handleStopSendingFrame`], khớp §3.5.

**Hủy phiên** (đề xuất). Phía hủy gọi `CancelWrite(1)` và `CancelRead(1)` trên mọi data stream, rồi báo qua control stream. Relay chuyển nguyên mã lỗi từ stream i của bên này sang stream i của bên kia. Lý do: §11.2 để giao thức ứng dụng tự định nghĩa cách xử lý stream bị hủy sớm.

### 1.5. Giới hạn stream

Endpoint giới hạn số stream **tích lũy** peer được mở: chỉ ID nhỏ hơn `max_streams * 4 + first_stream_id_of_type` hợp lệ; giới hạn đầu đặt bằng transport parameter, sau đó nâng bằng MAX_STREAMS, riêng cho hai chiều và một chiều (RFC 9000 §4.6). Vượt giới hạn gây STREAM_LIMIT_ERROR; giới hạn không giảm được và tính cả stream đã đóng (§4.6, §19.11).

Trong quic-go, `MaxIncomingStreams` là số stream hai chiều **đồng thời** (mặc định 100, âm = cấm), và peer được mở stream mới ngay khi một stream hoàn tất nếu `RequireStreamCreditRelease = false` (mặc định) [go doc]. Đây đúng là cách "increase limits as streams are closed" của §4.6.

Đề xuất: relay đặt `MaxIncomingStreams = 33` (1 + 32) để giới hạn cam kết tài nguyên (RFC 9308 §4.5) và `MaxIncomingUniStreams = -1`; client đặt `MaxIncomingStreams = -1` và dùng `OpenStreamSync` để chờ thay vì nhận `StreamLimitReachedError` [go doc].

## 2. Flow control

### 2.1. Cơ chế (RFC 9000 §4.1–§4.5)

- **Hai cấp.** Cấp stream ngăn một stream chiếm hết bộ đệm; cấp kết nối giới hạn tổng byte STREAM trên mọi stream. Bên gửi KHÔNG ĐƯỢC vượt cả hai (§4.1).
- **Giới hạn ban đầu** do `initial_max_data` và `initial_max_stream_data_bidi_local/remote` đặt. Nếu thiếu tham số cấp stream, giới hạn là 0 (§4.1, §18.2).
- **Nâng giới hạn** bằng MAX_STREAM_DATA/MAX_DATA (offset tuyệt đối). Vi phạm gây lỗi FLOW_CONTROL_ERROR (§4.1).
- **Bên gửi bị chặn** NÊN gửi STREAM_DATA_BLOCKED/DATA_BLOCKED, nhưng bên nhận KHÔNG ĐƯỢC chờ các frame này mới cấp thêm credit. Bên nhận có thể tự điều chỉnh (autotuning) theo RTT và tốc độ tiêu thụ (§4.1, §4.2).
- **Stream bị reset**: final size vẫn được tính vào flow control cấp kết nối (§4.4, §4.5), nên hủy stream không làm mất credit.

### 2.2. BDP

Nếu peer không luôn có credit lớn hơn bandwidth-delay product, thông lượng sẽ bị flow control giới hạn. Ngoài ra, mất gói tạo lỗ trong bộ đệm nhận, khiến ứng dụng không tiêu thụ được dữ liệu (§4.3). Thông lượng xấp xỉ cửa sổ / RTT (kiến thức nền).

Hai kịch bản:
- 100 Mbit/s × 300 ms = **3,75 MB**.
- 1 Gbit/s × 100 ms = **12,5 MB**.

### 2.3. Mặc định quic-go v0.66.0 và ánh xạ

| Trường `quic.Config` | Tương ứng RFC | Mặc định [go doc] | Mã nguồn |
|---|---|---|---|
| `InitialStreamReceiveWindow` | `initial_max_stream_data_bidi_*` (§18.2) | 512 KB | `(1<<10)*512` = 524.288 B [params.go] |
| `MaxStreamReceiveWindow` | trần MAX_STREAM_DATA (§4.2) | 6 MB | `6*(1<<20)` = 6.291.456 B |
| `InitialConnectionReceiveWindow` | `initial_max_data` (§18.2) | 512 KB | **Lệch**: `DefaultInitialMaxData = 1.5 × 512 KiB` = 786.432 B [params.go, config.go]; go doc còn ghi nhầm "stream-level" |
| `MaxConnectionReceiveWindow` | trần MAX_DATA (§4.2) | 15 MB | `15*(1<<20)` = 15.728.640 B |
| `MaxIncomingStreams` | `initial_max_streams_bidi`/MAX_STREAMS (§4.6) | 100 | đồng thời |
| `MaxIncomingUniStreams` | `initial_max_streams_uni` | 100 | đồng thời |

| Kịch bản | Trần 6 MiB/stream | Trần 15 MiB/kết nối | Kết luận |
|---|---|---|---|
| 100 Mbit/s × 300 ms | ≈ 168 Mbit/s | ≈ 419 Mbit/s | Mặc định đủ |
| 1 Gbit/s × 100 ms | ≈ 503 Mbit/s | ≈ 1,26 Gbit/s | N = 1 không đạt 1 Gbit/s; trần kết nối chỉ dư ~26% |

**Đề xuất (cần đo):**
- `MaxStreamReceiveWindow = 16 MiB`: lớn hơn 12,5 MB, nên ngay cả N = 1 cũng không bị flow control chặn.
- `MaxConnectionReceiveWindow = 24 MiB`: bằng 1,5 × trần stream, cùng hệ số `ConnectionFlowControlMultiplier = 1.5` mà quic-go dùng [mã nguồn: params.go].
- Giữ cửa sổ khởi đầu mặc định, vì autotuning tự nới tới trần [go doc].

**Relay.** Flow control chặn bên gửi độc hại chiếm bộ nhớ (§4), với đánh đổi giữa tài nguyên cam kết và overhead (§4.2); relay phục vụ nhiều client có thể dùng `AllowConnectionWindowIncrease` để chặn việc nới cửa sổ khi bộ nhớ căng [go doc]. Mỗi chặng có flow control riêng và credit được cấp theo dữ liệu đã tiêu thụ (§4.1), nên receiver chậm đẩy áp lực ngược về sender và relay không cần bộ đệm vô hạn (suy luận thiết kế).

### 2.4. Deadlock (RFC 9308 §4.4)

Deadlock xảy ra khi bên nhận không đọc dần mà chờ đủ một thông điệp lớn (kể cả khi chưa chạm giới hạn stream, vì credit kết nối có thể bị stream khác dùng hết), hoặc khi dữ liệu ở các stream phụ thuộc nhau mà stream đến trước bị bỏ không đọc; một số trường hợp gỡ được bằng STOP_SENDING hoặc RESET_STREAM (§4.4). Phòng tránh (đề xuất): mỗi stream có một goroutine đọc liên tục, control stream luôn được đọc, relay chép từng cặp stream độc lập.

## 3. Thiết lập kết nối và TLS

### 3.1. Bắt tay 1-RTT

QUIC gộp bắt tay mật mã và transport, chở trong CRYPTO frame; QUIC v1 (0x00000001) dùng TLS. Bắt tay PHẢI cung cấp trao đổi khóa có xác thực (server luôn được xác thực, client tùy chọn), trao đổi transport parameters có xác thực và thương lượng giao thức ứng dụng có xác thực qua ALPN (RFC 9000 §7); luồng 1-RTT có thể chỉ gồm bốn datagram UDP (§7.1, Figure 5). Thông điệp handshake và alert của TLS chạy thẳng trên QUIC, thay cho record layer (RFC 9001 §3, §4). Bắt tay **complete** khi đã gửi Finished và đã xác minh Finished của peer (RFC 9001 §4.1.1); **confirmed** ở server khi complete (server PHẢI gửi HANDSHAKE_DONE), ở client khi nhận HANDSHAKE_DONE (§4.1.2).

**Chỉ TLS 1.3.** Client KHÔNG ĐƯỢC đề nghị phiên bản cũ hơn 1.3, và endpoint PHẢI chấm dứt kết nối nếu thương lượng ra phiên bản cũ hơn (RFC 9001 §4.2). quic-go đặt `MinVersion = tls.VersionTLS13` [mã nguồn: internal/handshake/tls_config_go126.go]; `crypto/tls` bỏ mọi phiên bản dưới 1.3 khi chạy QUIC [mã nguồn Go: crypto/tls/common.go].

Chỉ bản Early (`ListenAddrEarly`) trả kết nối "before the handshake completes" [go doc]. ⇒ Relay dùng `ListenAddr`.

### 3.2. ALPN

**Yêu cầu RFC.**
- RFC 9000 §7: "Endpoints MUST explicitly negotiate an application protocol."
- RFC 9001 §8.1: endpoint PHẢI dùng ALPN (trừ khi có cơ chế khác). Nếu không thương lượng được, PHẢI đóng kết nối ngay bằng `no_application_protocol` (0x0178), ở cả phía client.

**Thực thi.**
- quic-go bắt buộc `tls.Config.NextProtos` [go doc].
- `crypto/tls` thực thi §8.1 cho QUIC ở cả hai phía: `negotiateALPN` và `checkALPN` có chú thích "RFC 9001, Section 8.1", và server gửi `alertNoApplicationProtocol` [mã nguồn Go: handshake_server.go, handshake_client.go, handshake_server_tls13.go].

**Thiết kế.**
- Đặt `NextProtos = ["croc-quic/1"]` ở cả hai phía.
- Khi đổi định dạng giao thức thì đổi token (ví dụ `croc-quic/2`). ALPN cho phép nhiều ứng dụng dùng chung một cổng UDP (RFC 9308 §8).

**Hạn chế.** RFC 9308 §8 viết "Applications using QUIC are required to register an ALPN token". Token `croc-quic/1` chưa được đăng ký.

### 3.3. Xác thực peer (RFC 9001 §4.4)

"A client MUST authenticate the identity of the server", thường bằng cách kiểm tra danh tính trong chứng chỉ do bên tin cậy cấp. Server CÓ THỂ yêu cầu client xác thực, nhưng KHÔNG ĐƯỢC dùng post-handshake client authentication (§4.4).

Ba chế độ xác thực (API `crypto/tls`: kiến thức nền):
1. CA công khai: `RootCAs` của hệ thống + `ServerName`.
2. Tệp CA riêng: nạp tệp vào `RootCAs`.
3. Pin SHA-256: so băm chứng chỉ lá trong `VerifyConnection`; sai thì hủy. Không bao giờ bật `InsecureSkipVerify` mà thiếu bước kiểm pin (đề xuất).

Không xác thực client ở tầng TLS: sender và receiver xác thực nhau bằng PAKE bên trong stream.

**Kích thước chuỗi chứng chỉ.** Chuỗi lớn tốn byte trong khi server chỉ được gửi 3 byte cho mỗi byte nhận trước khi xác thực địa chỉ; RFC gợi ý bớt tên/extension, dùng khóa nhỏ như ECDSA hoặc nén chứng chỉ (ghi chú ở §4.4). Client mới gửi một Initial 1200 B thì relay chỉ được trả tối đa 3600 B (tính toán). ⇒ ECDSA P-256, chuỗi ngắn (đề xuất).

### 3.4. 0-RTT và replay

**Cơ chế.** 0-RTT cho phép client gửi dữ liệu trước khi bắt tay xong, nhờ session ticket và tham số của kết nối trước. TLS giới hạn 7 ngày kể từ kết nối gốc (RFC 9001 §4.6). Nếu 0-RTT bị từ chối, client PHẢI reset mọi stream (§4.6.2).

**Rủi ro.** Biện pháp chống replay của TLS 1.3 là "imperfect"; giao thức ứng dụng nào dùng 0-RTT PHẢI mô tả cách dùng và biện pháp chống replay, và "Disabling 0-RTT entirely is the most effective defense against replay attack" (RFC 9001 §9.2). Ứng dụng phải chủ động chọn 0-RTT và cần một profile cho dữ liệu gửi an toàn (RFC 9308 §3, §3.1).

**Lý do tắt.**
1. Thông điệp đầu trên control stream (vào session, khởi động PAKE) tạo trạng thái ở relay và không idempotent. Nếu bị replay, nó có thể chiếm chỗ của session (phân tích của nhóm).
2. Phiên truyền tệp dài, nên bớt một RTT không đáng kể (phân tích của nhóm).
3. Tránh được nghĩa vụ đặc tả chống replay theo §9.2.
4. Session ticket cho phép liên kết các kết nối của cùng một client (RFC 9001 §4.5, §9.1).

**Hành vi của quic-go.** `Allow0RTT` ("Only valid for the server") có zero value false [go doc; mã nguồn: config.go]; khi đó server phát ticket không cho early data và từ chối 0-RTT [mã nguồn: internal/handshake/crypto_setup.go], còn listener thường bỏ gói 0-RTT [mã nguồn: server.go]. Phía client, `Transport.Dial` chạy "not using 0-RTT", chỉ `DialEarly` mới thử [go doc]. Kiểm chứng: `ConnectionState().Used0RTT == false` [go doc].

## 4. Xác thực địa chỉ, khuếch đại và Retry

**Giới hạn khuếch đại.**
- Trước khi xác thực một địa chỉ, endpoint PHẢI gửi tới địa chỉ đó không quá **ba lần** lượng dữ liệu đã nhận (RFC 9000 §8, §8.1, §21.1.1.1).
- Server PHẢI đếm mọi byte payload của datagram quy cho kết nối, kể cả datagram bị bỏ (§8.1).
- Client PHẢI đệm datagram chứa Initial lên ít nhất 1200 byte (§8.1). QUIC KHÔNG ĐƯỢC dùng nếu đường truyền không hỗ trợ datagram 1200 byte (§14).
- Khi đã xử lý thành công một gói Handshake của peer, endpoint có thể coi địa chỉ của peer là đã xác thực (§8.1).
- Client PHẢI gửi gói khi PTO hết hạn, để tránh deadlock khi server chạm giới hạn 3× (§8.1).

**Retry.**
- Server gửi token, client PHẢI lặp lại token đó trong mọi Initial gửi sau. Retry còn giúp server hoãn chi phí lưu trạng thái (§8.1.2).
- Đây là cơ chế trao đổi token rẻ để xác thực địa chỉ trước khi làm tính toán tốn kém, với giá một vòng truyền (§21.1.1.2).
- RFC 9001 §9.3 nêu ba lớp chống phản xạ: đệm ClientHello, giới hạn 3×, và ACK của gói Handshake được xác thực.

**Áp dụng cho relay.** Relay công khai trên UDP 9009 là mục tiêu DoS và khuếch đại.
- quic-go tự thực thi giới hạn 3× (`amplificationFactor = 3`) [mã nguồn: internal/ackhandler/sent_packet_handler.go].
- quic-go tự đệm Initial: `InitialPacketSize` 1280 B, lùi về 1200 B khi cần [go doc].
- Retry bật qua `Transport.VerifySourceAddress`. Tài liệu khuyên chỉ dùng khi số kết nối tới cao bất thường, ví dụ bọc hàm `Allow` của một `rate.Limiter` [go doc].
- ⇒ Relay tự tạo `quic.Transport` và bật Retry theo ngưỡng (đề xuất).

**Version negotiation.** Server gửi gói Version Negotiation khi không hỗ trợ phiên bản client chọn (RFC 9000 §6, §6.1); client chỉ hỗ trợ một phiên bản PHẢI bỏ lần kết nối khi nhận gói này, trừ hai ngoại lệ (§6.2). QUIC v1 có mã 0x00000001 (§15). Giao thức ứng dụng cần tính cách quản lý các phiên bản QUIC; HTTP/3 chỉ gắn "h3" với v1 (RFC 9308 §8). Không đặt `Versions` thì quic-go "uses all versions available" [go doc], tức `Version1` và `Version2` [mã nguồn: internal/protocol/version.go]. ⇒ Đặt `Config.Versions = []quic.Version{quic.Version1}` để `croc-quic/1` chỉ chạy trên QUIC v1 (đề xuất).

## 5. Connection migration

**Quy định RFC.**
- Connection ID giúp kết nối sống sót khi IP hoặc cổng thay đổi (RFC 9000 §9).
- Endpoint KHÔNG ĐƯỢC khởi xướng migration trước khi bắt tay được xác nhận (§9).
- Chỉ client được migrate, trừ trường hợp preferred address (§9.6) (RFC 9000 §9; RFC 9308 §9).
- NAT rebinding là việc middlebox đổi địa chỉ. Khi thấy địa chỉ peer thay đổi, endpoint PHẢI thực hiện path validation, trừ khi địa chỉ đó đã được xác thực trước đây (§9, §9.3).
- Sau khi xác nhận địa chỉ mới, endpoint PHẢI reset congestion controller và ước lượng RTT, trừ khi chỉ cổng thay đổi (thường do NAT rebinding) (§9.4).

**Vì sao không dựa vào migration.**
1. Path validation tốn ít nhất 1 RTT và congestion control bị reset (RFC 9308 §9). Cả hai làm nhiễu benchmark.
2. Ở quic-go, migration chủ động đi qua `Conn.AddPath` ("adds a path for connection migration") [go doc]; Croc-QUIC không gọi hàm này.
3. quic-go không dùng preferred_address [mã nguồn: connection.go, chú thích "We don't support connection migration yet"].
4. Mục tiêu đồ án là thay transport, không phải hỗ trợ di động.

**NAT rebinding và keep-alive.**
- Server quic-go vẫn nhận gói từ địa chỉ mới của client qua path manager [mã nguồn: connection.go, "Only the client can migrate between paths, so only the server receives packets from different addresses"], nên NAT rebinding thụ động nhiều khả năng không làm rớt kết nối (chưa kiểm chứng).
- RFC 9308 §9 khuyến nghị mạnh connection ID khác 0 byte cho server khi client có thể ở sau NAT; `quic.Transport` mặc định dùng connection ID 4 byte [go doc: `Transport.ConnectionIDLength`].
- RFC 9308 §3.2: trạng thái NAT có thể hết hạn chỉ sau 30 giây rỗi; connection ID chỉ giúp khi một đầu giữ nguyên địa chỉ và đầu kia là bên gửi trước sau khi hết hạn; ánh xạ ứng dụng phải nói rõ bên nào gửi keep-alive. Cũng mục này dẫn RFC 8085 §3.5: chu kỳ keep-alive tối thiểu 15 giây (RFC 8085 chưa đọc trực tiếp). RFC 9000 §10.1.2: thực tế cần gửi gói khoảng 30 giây một lần để đa số middlebox giữ trạng thái UDP.
- ⇒ Chỉ client gửi keep-alive, `KeepAlivePeriod = 15 s`: đúng mức tối thiểu trên và bằng nửa `MaxIdleTimeout` 30 s, vì quic-go lấy giá trị nhỏ hơn giữa hai số này [go doc; mã nguồn: connection.go]. Relay giữ địa chỉ công khai cố định (đề xuất).

## 6. Kết thúc kết nối

### 6.1. Idle timeout

**Quy định RFC.**
- Giá trị hiệu lực là giá trị nhỏ hơn giữa hai `max_idle_timeout`. Khi hết hạn, kết nối bị đóng im lặng (RFC 9000 §10.1).
- Nếu cả hai bên bỏ tham số hoặc đặt bằng 0, idle timeout bị tắt (§18.2).
- Timer khởi động lại khi xử lý thành công một gói nhận được, hoặc khi gửi gói ack-eliciting đầu tiên kể từ lần nhận gần nhất. Idle timeout PHẢI ≥ 3 PTO (§10.1).
- Bên gửi bị flow control chặn lâu hơn idle timeout có thể bị đóng kết nối, nên NÊN định kỳ gửi các frame BLOCKED (§4.1).

**quic-go.**
- `MaxIdleTimeout` mặc định 30 s, `HandshakeIdleTimeout` mặc định 5 s; bắt tay chưa xong sau 2× giá trị này thì bị hủy [go doc].
- Idle timeout là giá trị nhỏ hơn giữa giá trị cục bộ và của peer, và không dưới 3 PTO [mã nguồn: connection.go].
- Lỗi trả về là `IdleTimeoutError` hoặc `HandshakeTimeoutError` [go doc].

Mã 5 của ứng dụng dành cho hạn chờ ở tầng ứng dụng; idle timeout của QUIC thì đóng kết nối im lặng, không mang mã nào.

### 6.2. Immediate close và mã lỗi ứng dụng

**CONNECTION_CLOSE.**
- Đóng ngay mọi stream; stream còn mở coi như bị reset ngầm (RFC 9000 §10.2, §19.19).
- Bên gửi vào closing state, bên nhận vào draining state; cả hai NÊN kéo dài ít nhất 3 PTO (§10.2, §10.2.1).
- Loại 0x1c báo lỗi tầng QUIC hoặc NO_ERROR. Loại 0x1d báo lỗi ứng dụng và chỉ đi trong gói 0-RTT/1-RTT; trong lúc bắt tay thì dùng 0x1c với APPLICATION_ERROR (§19.19).

**Mã lỗi.**
- Mã lỗi là số không dấu 62 bit (§20).
- Mã ứng dụng dùng chung cho RESET_STREAM, STOP_SENDING và CONNECTION_CLOSE loại 0x1d (§20.2).
- Không gian mã ứng dụng độc lập với QUIC và dùng lại được cho cả lỗi stream lẫn lỗi kết nối (RFC 9308 §6).

**Không có đóng êm.** QUIC không cung cấp cơ chế đóng êm; ứng dụng phải tự định nghĩa (RFC 9308 §10). Theo §10.2, ứng dụng hai phía thống nhất trước, rồi mới yêu cầu QUIC đóng kết nối.

| Mã | Tên | Cách dùng (đề xuất) |
|---|---|---|
| 0 | completed | `CloseWithError(0, …)` sau khi receiver xác nhận trên control stream |
| 1 | user cancel | `CancelWrite(1)` và `CancelRead(1)` mọi stream, rồi `CloseWithError(1, …)` |
| 2 | auth failed | PAKE thất bại ⇒ `CloseWithError(2, …)` |
| 3 | protocol error | Thông điệp sai ⇒ reset stream; nếu control stream hỏng ⇒ đóng kết nối |
| 4 | peer left | Relay báo cho phía còn lại |
| 5 | timeout | Hạn chờ ở tầng ứng dụng |
| 6 | internal | Lỗi nội bộ (I/O đĩa, …) |

**Quy tắc.**
- Đóng hoặc hủy một data stream không bao giờ dẫn tới `CloseWithError`, vì lỗi ứng dụng có thể cô lập trong một stream (RFC 9000 §11, §11.2).
- Chỉ đóng kết nối khi control stream (stream "critical") hỏng hoặc khi phiên kết thúc (RFC 9308 §4).
- Sender KHÔNG gọi `CloseWithError(0)` trước khi receiver xác nhận: CONNECTION_CLOSE sẽ reset ngầm các stream còn dữ liệu (suy ra từ §10.2).

**API quic-go.**
- `Conn.CloseWithError(ApplicationErrorCode, string)` gửi cả chuỗi lý do cho peer [go doc].
- Peer nhận `*ApplicationError{Remote, ErrorCode, ErrorMessage}` [go doc; mã nguồn: internal/qerr].
- `Transport.Close()` cắt kết nối mà **không** gửi CONNECTION_CLOSE [go doc]. ⇒ Khi tắt relay phải gọi `CloseWithError` cho từng kết nối trước.

### 6.3. Stateless reset

- Stateless reset là phương án cuối cho endpoint đã mất trạng thái: một datagram kết thúc bằng token 16 byte khó đoán (RFC 9000 §10.3).
- Không dùng cho lỗi trên kết nối còn trạng thái; khi còn gửi được thì PHẢI dùng CONNECTION_CLOSE (§10.3, §11).
- quic-go không gửi stateless reset nếu thiếu `Transport.StatelessResetKey`, và tài liệu khuyên nên cấu hình khóa này [go doc].
- ⇒ Relay dùng một khóa cố định lưu trên đĩa. Khi relay khởi động lại, client nhận `StatelessResetError` ngay [go doc] thay vì phải chờ idle timeout (đề xuất).

## 7. Mất gói và kiểm soát tắc nghẽn (RFC 9002)

### 7.1. Không nhập nhằng khi truyền lại

- Packet number không lặp lại trong một packet number space và tăng ít nhất 1 sau mỗi gói (RFC 9000 §12.3; RFC 9002 §3).
- Gói bị mất không được gửi lại nguyên vẹn; thông tin cần gửi lại được đưa vào frame mới, trong gói mới (RFC 9000 §13.3).
- TCP gộp thứ tự truyền và thứ tự giao nên gặp "retransmission ambiguity". QUIC tách hai thứ tự này: packet number chỉ thứ tự truyền, offset STREAM chỉ thứ tự giao. Nhờ vậy QUIC đo RTT chính xác hơn và dễ nhận ra truyền lại thừa (RFC 9002 §4.2).

### 7.2. Phát hiện mất gói

**Điều kiện mất gói** (§6.1). Gói bị coi là mất khi:
- chưa được ACK, đang in flight, và được gửi trước một gói đã được ACK;
- đồng thời được gửi sớm hơn gói đó ít nhất kPacketThreshold gói, hoặc đã gửi đủ lâu.

**Ngưỡng.**
- kPacketThreshold khuyến nghị 3, KHÔNG NÊN nhỏ hơn 3 (§6.1.1).
- Ngưỡng thời gian = `max(kTimeThreshold * max(smoothed_rtt, latest_rtt), kGranularity)`, với kTimeThreshold = 9/8 và kGranularity = 1 ms (§6.1.2).

**PTO.**
- `PTO = smoothed_rtt + max(4*rttvar, kGranularity) + max_ack_delay` (§6.2.1).
- PTO hết hạn không có nghĩa là mất gói: endpoint gửi 1–2 datagram thăm dò rồi nhân đôi PTO (§6.2, §6.2.1).
- RTT ban đầu 333 ms nên PTO lúc bắt tay là 1 s (§6.2.2).
- PTO không làm sập cwnd; chỉ persistent congestion mới làm vậy (§4.7, §7.6).

**quic-go** [mã nguồn: internal/ackhandler/sent_packet_handler.go].
- `packetThreshold = 3`.
- Ngưỡng thời gian bắt đầu ở 9/8 RTT, tự tăng tới 2 RTT khi phát hiện mất gói giả (§6.1 cho phép điều này).
- PTO tối đa 60 s.

### 7.3. Bộ điều khiển mặc định

**RFC 9002.** §7 mô tả bộ điều khiển giống TCP NewReno; bên gửi được dùng thuật toán khác (ví dụ CUBIC) nếu tuân thủ RFC 8085 §3.1. Cửa sổ khởi đầu NÊN bằng 10 × max_datagram_size, giới hạn ở max(14.720 B, 2 × max_datagram_size) (§7.2). Ba trạng thái là slow start, recovery và congestion avoidance (§7.3): vào recovery thì PHẢI đặt ssthresh = ½ cwnd, và recovery nhằm giảm cửa sổ tối đa một lần mỗi vòng (§7.3.2); congestion avoidance theo AIMD, tăng tối đa một datagram cho mỗi cửa sổ được ACK (§7.3.3). Bên gửi NÊN dùng pacing (§7.7).

**quic-go v0.66.0** dùng `NewRenoSender` [mã nguồn: sent_packet_handler.go, internal/congestion/reno_sender.go; thư mục `internal/congestion` chỉ chứa Reno, HyStart, pacer và tệp phụ].

| Tham số | RFC 9002 | quic-go v0.66.0 |
|---|---|---|
| Cửa sổ khởi đầu | 12.800 B (datagram 1280 B) (§7.2) | 32 gói × 1280 B = 40.960 B |
| Hệ số giảm khi mất gói | 0,5 (§7.3.2) | 0,7 |
| Cửa sổ tối thiểu | 2 datagram (§7.2) | 2 gói (khớp) |
| Cửa sổ tối đa | không quy định | 10.000 gói [params.go] |
| Slow start | tiêu chuẩn | HyStart |
| Pacing | ví dụ N = 1,25 (§7.7) | 2× cwnd/srtt trong slow start, 1,25× khi khác |
| Mất gói giả | – | khôi phục cửa sổ cũ (`OnSpuriousLoss`) |

IW lớn hơn mức NÊN của §7.2, còn β = 0,7 khác mức ½ của §7.3.2. §7 cho phép thuật toán khác nếu tuân RFC 8085 §3.1, nhưng quic-go có tuân hay không thì chưa kiểm chứng (chưa đọc RFC 8085). Hai điểm này ảnh hưởng trực tiếp tới số đo và phải được ghi vào báo cáo.

**Trần cửa sổ** (tính toán). 10.000 × 1280 B ≈ 12,8 MB. Vì vậy, bất kể flow control, một kết nối quic-go khó vượt:
- ≈ 1,02 Gbit/s ở RTT 100 ms;
- ≈ 341 Mbit/s ở RTT 300 ms.

Trần này bằng `maxDatagramSize × 10.000` [mã nguồn: reno_sender.go], và quic-go chạy PMTUD (RFC 8899) trừ khi đặt `DisablePathMTUDiscovery`, trên hệ thống cho đặt bit DF [go doc], nên trần thực có thể cao hơn; kích thước datagram thực tế: chưa kiểm chứng.

### 7.4. Một cwnd cho N stream: giả thuyết

**Cơ sở.**
- "The congestion controller is per path" (RFC 9002 §7).
- RTT và congestion control là thuộc tính của đường truyền (§6), và dùng chung cho mọi packet number space (§4.1).
- Không có migration nên mỗi kết nối chỉ có một path. Suy ra control stream và N data stream **dùng chung một cwnd** trên mỗi chặng.
- RFC 9308 §4.1: lưu lượng cần xử lý mạng khác nhau nên đi trên 5-tuple khác, tức nhiều kết nối QUIC.
- croc gốc (commit b58e88b7, v11.7.2) mở nhiều kết nối TCP song song tới relay (`c.conn` trong `src/croc/client_state.go`; cổng mặc định 9009–9013 trong `src/cli/cli.go`). Mỗi kết nối TCP có cwnd riêng (kiến thức nền).

**H1.** Khi mất gói ngẫu nhiên, croc-QUIC (1 kết nối × N stream) có thể thua croc gốc (N kết nối TCP). Lý do:
- Mỗi lần vào recovery, quic-go nhân cwnd của cả kết nối (mọi stream trên chặng đó) với 0,7 [mã nguồn: reno_sender.go]; với N kết nối TCP, chỉ cửa sổ của kết nối gặp mất gói bị giảm (kiến thức nền).
- QUIC giảm cwnd một lần ở mỗi vòng có mất gói, còn TCP có thể chỉ giảm một lần qua nhiều vòng (RFC 9002 §4.3).
- Theo công thức Mathis (≈ MSS/(RTT·√p)), N luồng TCP độc lập đạt cỡ N lần một luồng; Linux mặc định dùng CUBIC (kiến thức nền).

**Yếu tố có lợi cho QUIC:** không nhập nhằng khi truyền lại (RFC 9002 §4.2), không reneging (§4.4), nhiều ACK range thay vì ba khối SACK của TCP (§4.5), hiệu chỉnh độ trễ ACK (§4.6), PTO không làm sập cwnd (§4.7), không có HOL giữa các stream (RFC 9000 §13).

**Cách đo.** cwnd của QUIC qua qlog `recovery:metrics_updated` (`CongestionWindow`) hoặc `ConnectionStats().CongestionWindow` [go doc]; TCP qua `ss -ti`.

## 8. Head-of-line blocking

**QUIC loại bỏ HOL giữa các stream**: khi mất gói, chỉ stream có dữ liệu trong gói đó phải chờ truyền lại (RFC 9000 §13; RFC 9308 §4).

**QUIC không loại bỏ:**
1. **HOL trong một stream.**
   - Dữ liệu phải giao theo thứ tự, nên phần đến sau một lỗ phải chờ trong bộ đệm (RFC 9000 §2.2).
   - Bên nhận có thể không tiến được và giữ lại credit cho tới khi dữ liệu liền mạch (RFC 9308 §4.3).
   - Lỗ trong bộ đệm ngăn việc giải phóng bộ đệm (RFC 9000 §4.3).
2. **Gói chở frame của nhiều stream.** Mất gói đó thì chặn tất cả các stream liên quan (RFC 9000 §13). Mức độ quic-go trộn stream trong một gói: chưa kiểm chứng.
3. **Chung cwnd.** Mất gói ở một stream làm giảm tốc mọi stream (mục 7.4). Nhóm gọi đây là "HOL tầng tắc nghẽn".
4. **Chung credit kết nối.** Dữ liệu chưa đọc vẫn chiếm credit (RFC 9000 §4.1; RFC 9308 §4.4).

⇒ Tăng N giảm HOL trong từng stream nhưng không giảm tác động của cwnd chung. Benchmark cần quét N = 1, 2, 4, 8, 16, 32.

## 9. Ghi chú áp dụng từ RFC 9308

**Chặn UDP, không có dự phòng** (§2, §17).
- 3–5% mạng chặn toàn bộ UDP. Ứng dụng phải chấp nhận thất bại hoặc có dự phòng, và dự phòng không được âm thầm làm yếu bảo mật.
- Croc-QUIC cố ý **không có dự phòng TCP**, nên phải báo lỗi rõ ràng và phân biệt các trường hợp [kiểu lỗi: go doc]:
  - `HandshakeTimeoutError`: nghi UDP bị chặn;
  - lỗi xác thực chứng chỉ;
  - ALPN không khớp (0x0178);
  - `VersionNegotiationError`.
- Ví dụ thông báo (đề xuất): "Không thiết lập được QUIC tới relay qua UDP/9009 sau 5 s. Mạng có thể chặn UDP; croc-quic không có chế độ dự phòng TCP." Cách này giống lời khuyên ở §2: hủy kết nối và báo người dùng khi không có kênh an toàn.

**Cổng** (§8, §8.1).
- QUIC không bắt buộc cổng UDP nào. RFC gợi ý ứng dụng có dự phòng TCP dùng cổng UDP trùng số với cổng TCP.
- Croc-QUIC không có dự phòng nhưng giữ số 9009 của croc gốc cho dễ cấu hình (đề xuất); 9009 không phải cổng IANA đăng ký cho croc (kiến thức nền).
- Tường lửa có thể chặn cổng không ánh xạ được tới dịch vụ đã đăng ký (§8).
- Client nên dùng cổng nguồn tạm thời 49152–65535 và tránh các cổng 53, 123, 1900, 5353, 11211 (§8.1). `DialAddr` tạo một socket UDP mới [go doc], với cổng do hệ điều hành cấp (kiến thức nền).

**Các ghi chú khác** đã nằm ở mục tương ứng: dùng stream (§4–§4.5) ở mục 1, 2.4 và 7.4; 0-RTT (§3) ở 3.4; phiên bản (§8) ở 4; keep-alive (§3.2) và connection ID (§9) ở 5; mã lỗi (§6) và đóng kết nối (§10) ở 6.2.

## 10. Bảng kiểm tuân thủ

Công cụ kiểm chứng:
- **qlog**: bật bằng `Config.Tracer = qlog.DefaultConnectionTracer`, ghi tệp vào `QLOGDIR` [mã nguồn: qlog/qlog_dir.go].
- **tcpdump/tshark**: loại gói header dài (Initial, 0-RTT, Handshake, Retry), gói Version Negotiation và kích thước datagram đọc được mà không cần khóa (kiến thức nền).
- **Wireshark + `tls.Config.KeyLogWriter`**: xem frame bên trong (kiến thức nền).

| # | Yêu cầu (nguồn) | quic-go / ứng dụng phải làm | Kiểm chứng |
|---|---|---|---|
| 1 | Stream ID duy nhất, 2 bit thấp chỉ loại (9000 §2.1) | Ghép theo (session, index), không suy từ ID (9308 §4) | Unit test relay với thứ tự mở xáo trộn; qlog: ID ≡ 0 mod 4 |
| 2 | Chỉ có thứ tự trong một stream (9000 §2.2) | Mỗi khối mang offset tệp | Test N = 1…32, so SHA-256 tệp |
| 3 | FIN là kết thúc sạch (9000 §2.4, §3.1) | `Close()` cả hai chiều, đọc tới `io.EOF` | qlog: STREAM có fin; không còn stream treo |
| 4 | RESET_STREAM/STOP_SENDING mang mã ứng dụng, chép mã (9000 §3.5, §11.2, §19.4, §19.5) | `CancelWrite`/`CancelRead`; quic-go tự trả RESET_STREAM | Peer nhận `StreamError{ErrorCode:1, Remote:true}`; frame `reset_stream`/`stop_sending` |
| 5 | Hủy stream không đóng kết nối (9000 §4.4, §11.2) | Không `CloseWithError` khi một data stream lỗi | Reset 1/4 stream; 3 stream còn lại xong |
| 6 | Không vượt giới hạn stream (9000 §4.6, §19.11) | Relay `MaxIncomingStreams = 33`; client `OpenStreamSync` | Stream thứ 34 bị chặn; qlog `max_streams`, `streams_blocked` |
| 7 | Tôn trọng flow control (9000 §4.1) | quic-go thực thi | qlog: không có FLOW_CONTROL_ERROR |
| 8 | Credit ≥ BDP (9000 §4.3) | Trần 16/24 MiB (đề xuất) | netem 1 Gbit/100 ms, 100 Mbit/300 ms; đếm `stream_data_blocked`, `data_blocked` |
| 9 | Tránh deadlock (9308 §4.4) | Đọc mọi stream đồng thời | Làm chậm 1 stream; các stream khác vẫn chạy |
| 10 | Chỉ TLS 1.3 (9001 §4.2) | quic-go `MinVersion` TLS 1.3 | `ConnectionState().TLS.Version` |
| 11 | ALPN bắt buộc, lỗi 0x0178 (9000 §7; 9001 §8.1) | `NextProtos = ["croc-quic/1"]` | Client sai ALPN ⇒ lỗi 0x178; qlog `alpn_information` |
| 12 | Client PHẢI xác thực server (9001 §4.4) | Ba chế độ; pin fail-closed | Test âm: sai CA, sai tên, sai pin ⇒ thất bại |
| 13 | Tắt 0-RTT (9001 §4.6, §9.2; 9308 §3) | `Allow0RTT = false`, không dùng API Early | `Used0RTT == false`; tcpdump không có gói 0-RTT |
| 14 | Khuếch đại ≤ 3×, Initial ≥ 1200 B (9000 §8, §8.1, §14) | quic-go thực thi | tcpdump: kích thước Initial; byte server gửi trước khi xác thực ≤ 3× byte nhận |
| 15 | Retry chống DoS (9000 §8.1.2) | `VerifySourceAddress` + rate limiter | Test tải: qlog có Retry, client vẫn kết nối |
| 16 | Không migrate sớm; path validation (9000 §9) | Không gọi `AddPath` | Proxy UDP đổi cổng nguồn: qlog `path_challenge`/`path_response` |
| 17 | Idle timeout = min, ≥ 3 PTO (9000 §10.1) | `MaxIdleTimeout` 30 s; client keep-alive 15 s | Rút mạng ⇒ `IdleTimeoutError`; phiên chờ dài không rớt |
| 18 | CONNECTION_CLOSE 0x1d mang mã ứng dụng (9000 §10.2, §19.19, §20.2) | `CloseWithError` sau khi xác nhận | Peer nhận `ApplicationError{Remote:true}`; qlog `connection_closed` |
| 19 | Stateless reset chỉ là phương án cuối (9000 §10.3, §11) | `StatelessResetKey` cố định | `kill -9` relay rồi khởi động lại ⇒ `StatelessResetError` |
| 20 | Chỉ QUIC v1 (9000 §6, §15) | `Versions = [Version1]` | qlog `version_information`; Version = 0x00000001 |
| 21 | Không dự phòng TCP, báo lỗi rõ (9308 §2, §17) | Phân loại lỗi, in hướng dẫn | Chặn UDP 9009 bằng iptables ⇒ đúng thông báo, mã thoát ≠ 0 |
| 22 | Congestion control tuân RFC 8085 §3.1 (9002 §7) | quic-go Reno (β = 0,7; IW 32 gói; pacing) | qlog `metrics_updated`, `congestion_state_updated`, `packet_lost` |

## 11. Chưa kiểm chứng và hạn chế

1. Mặc định `InitialConnectionReceiveWindow`: go doc ghi 512 KB, mã nguồn tính ra 768 KiB. Cần đọc `initial_max_data` trong qlog `transport:parameters_set`.
2. Mức quic-go trộn frame của nhiều stream trong một gói: chưa kiểm chứng.
3. Kích thước datagram sau PMTUD, và do đó trần cwnd thực tế: chưa kiểm chứng.
4. Khả năng sống sót qua NAT rebinding thật: chưa kiểm chứng.
5. Các nhận định về CUBIC, công thức Mathis và nhiều luồng TCP song song: kiến thức nền.
6. Token ALPN chưa đăng ký, lệch RFC 9308 §8.
7. Bộ điều khiển của quic-go (IW 32 gói, β = 0,7) có tuân RFC 8085 §3.1 như RFC 9002 §7 yêu cầu hay không: chưa kiểm chứng; RFC 8085 chỉ được biết qua lời dẫn trong RFC 9002 và RFC 9308.

## Tài liệu tham khảo

- RFC 9000, *QUIC: A UDP-Based Multiplexed and Secure Transport*. https://www.rfc-editor.org/rfc/rfc9000
- RFC 9001, *Using TLS to Secure QUIC*. https://www.rfc-editor.org/rfc/rfc9001
- RFC 9002, *QUIC Loss Detection and Congestion Control*. https://www.rfc-editor.org/rfc/rfc9002
- RFC 9308, *Applicability of the QUIC Transport Protocol*. https://www.rfc-editor.org/rfc/rfc9308
- quic-go v0.66.0: `go doc` và mã nguồn `config.go`, `connection.go`, `server.go`, `send_stream.go`, `receive_stream.go`, `internal/protocol/{params,version}.go`, `internal/ackhandler/sent_packet_handler.go`, `internal/congestion/reno_sender.go`, `internal/handshake/{crypto_setup,tls_config_go126}.go`, `qlog/{qlog_dir,event}.go`.
- Go 1.27.5 `crypto/tls`: `common.go`, `handshake_server.go`, `handshake_client.go`, `handshake_server_tls13.go`.
