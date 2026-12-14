# Kiến trúc gốc của croc v11.7.2: transport TCP qua relay

Nguồn duy nhất của tài liệu này là bản checkout gốc `C:\Users\Admin\ltm-final\croc-v11.7.2` (tag `v11.7.2`, commit `b58e88b7`). Mọi trích dẫn dạng `đường-dẫn:dòng` tính từ thư mục gốc của checkout đó. Tài liệu chỉ mô tả bản gốc, không mô tả bản QUIC.

Quy ước nhãn:

- **Code cho thấy**: đọc trực tiếp từ dòng được trích.
- **Suy luận**: rút ra từ thứ tự gửi/nhận trong code, chưa đo trên mạng thật.
- **Chưa xác minh**: nằm ngoài checkout (thư viện bên thứ ba, cấu hình relay công cộng đang chạy) hoặc chưa lần hết nhánh code.

Kịch bản tham chiếu dùng xuyên suốt: hai máy ở hai mạng khác nhau, cùng chạy v11.7.2, relay công cộng mặc định, tổng dung lượng dưới 128 MiB, không dùng `--confirm`, receiver chạy với `--yes` (`src/cli/cli.go:245`).

## 1. Thành phần và package

| Package | Vai trò trong một lần truyền | Điểm vào đã kiểm tra |
|---|---|---|
| `src/cli` | Đọc cờ, chọn relay công cộng, dựng `croc.Options`, chạy lệnh `relay` | `send` `src/cli/cli.go:706`, `receive` `src/cli/cli.go:1152`, `relay` `src/cli/cli.go:1340` |
| `src/croc` | Điều phối: local relay, discovery, PAKE giữa hai peer, data channel, hàng đợi chunk, resume, mốc thời gian | `newClient` `src/croc/croc.go:441`, `Send` `src/croc/croc.go:1897`, `Receive` `src/croc/croc.go:2159`, `transfer` `src/croc/croc.go:2317` |
| `src/tcp` | Relay server (phòng, giới hạn, pipe) và phía client của relay handshake | `serve` `src/tcp/tcp.go:272`, `clientHandshake` `src/tcp/tcp.go:442`, `clientCommunication` `src/tcp/tcp.go:589`, `HandshakeTCPServerCapability` `src/tcp/tcp.go:977` |
| `src/comm` | Framing trên `net.Conn`; dial trực tiếp, qua SOCKS5 hoặc HTTP CONNECT | `NewConnectionContext` `src/comm/comm.go:52`, `writeWithLimit` `src/comm/comm.go:204`, `readWithDeadlineInto` `src/comm/comm.go:242` |
| `src/message` | Message điều khiển: JSON, nén, mã hóa | `Message` `src/message/message.go:72`, `encodeWithLimit` `src/message/message.go:102` |
| `src/crypt` | PBKDF2 100 vòng, AES-GCM | `src/crypt/crypt.go:17`, `src/crypt/crypt.go:32`, `src/crypt/crypt.go:46` |
| `src/compress` | Nén flate cho message và chunk | `Compress` `src/compress/compress.go:47`, `CompressTo` `src/compress/compress.go:52` |
| `src/pakekey` | SPAKE2, PAKE hậu lượng tử, dẫn xuất khóa HKDF | `src/pakekey/pakekey.go:38-52`, `Derive` `src/pakekey/pakekey.go:104`, `src/pakekey/pq.go:20-21` |
| `src/codephrase` | Tách code thành tên phòng và passphrase | `Parse` `src/codephrase/codephrase.go:241` |
| `src/models` | Hằng số (relay mặc định, kích thước buffer), DNS nội bộ | `src/models/constants.go:16`, `src/models/constants.go:21-25`, `src/models/constants.go:91` |
| `src/publicrelay` | Danh mục relay từ DNS TXT, probe chọn relay | `src/publicrelay/directory.go:21`, `src/publicrelay/publicrelay.go:17-19`, `SelectFirst` `src/publicrelay/publicrelay.go:52` |
| `src/utils` | IP cục bộ, tìm chunk thiếu | `MissingChunksFile` `src/utils/utils.go:462`, `GetLocalIPs` `src/utils/utils.go:626` |
| `src/tailcattransport`, `internal/tailcat` | Đường DERP/WireGuard tùy chọn | `src/tailcattransport/endpoint_supported.go:43`, `internal/tailcat/tailcat.go:4-19` |
| `src/webrelay`, `src/webcli`, `src/sshshare`, `src/store`, `src/storeclient` | Tính năng phụ (trình duyệt, SSH, lưu trữ), không nằm trên đường `croc send`/`croc receive` | xem `transport-analysis.md` |

```mermaid
flowchart LR
    subgraph SND["Máy gửi: croc send"]
        CLIS["src/cli send()"]
        CS["src/croc Client.Send"]
        LRS["Local relay: src/tcp server, 5 listener"]
        MS["Multicast quảng bá (peerdiscovery)"]
    end
    subgraph RLY["croc relay: src/cli relay()"]
        P0["Cổng 9009: banner, phòng control"]
        PD["Cổng 9010-9013: phòng data room-j"]
    end
    subgraph RCV["Máy nhận: croc receive"]
        CLIR["src/cli receive()"]
        CR["src/croc Client.Receive"]
        MR["Multicast tìm sender"]
    end
    subgraph LIB["Thư viện dùng chung"]
        TCPC["src/tcp: handshake client, fast admission"]
        COMM["src/comm: framing, dial, proxy"]
        MSG["src/message, src/crypt, src/compress"]
        PK["src/pakekey, src/codephrase"]
        PUB["src/publicrelay, src/models DNS"]
    end
    CLIS --> CS
    CLIR --> CR
    CLIS --> PUB
    CLIR --> PUB
    CS --> LRS
    CS --> MS
    CR --> MR
    MR -.->|UDP multicast| MS
    CS --> TCPC
    CR --> TCPC
    TCPC --> COMM
    CS --> MSG
    CR --> MSG
    CS --> PK
    CR --> PK
    CS -->|1 TCP control| P0
    CS -->|4 TCP data| PD
    CR -->|1 TCP control| P0
    CR -->|4 TCP data| PD
    CR -.->|"LAN: TCP tới local relay"| LRS
    CS -.-|"tùy chọn: tailcat/DERP qua UDP"| CR
```

Code cho thấy ba quan hệ quan trọng cho việc đổi transport. Thứ nhất, mọi kết nối client của luồng chính đi qua `comm.NewConnectionContext`; nhánh không proxy gọi `net.Dialer.DialContext(..., "tcp", ...)` (`src/comm/comm.go:115`), nhánh proxy đi qua SOCKS5 (`src/comm/comm.go:80-87`) hoặc HTTP CONNECT (`src/comm/comm.go:101-108`). Thứ hai, relay công cộng (`src/cli/cli.go:1439-1481`) và local relay của sender (`src/croc/ctx.go:32-34`) dùng chung kiểu `server` của `src/tcp`. Thứ ba, trên đường relay, `src/croc` mở kết nối qua `src/tcp` hoặc gọi thẳng `comm.NewConnectionContext` (`src/croc/relay_dial.go:82-84`), rồi đọc ghi qua `*comm.Comm`; các chỗ nó tự mở socket là local relay (`src/croc/local_relay.go:38`, `src/croc/local_relay.go:79-84`) và multicast (`src/croc/croc.go:1561`, `src/croc/croc.go:2115`).

## 2. Luồng đầu-cuối một lần truyền qua relay

Trong sơ đồ, mũi tên giữa Sender và Receiver trên kênh control thực chất đi qua pipe của relay ở cổng 9009.

```mermaid
sequenceDiagram
    autonumber
    participant S as Sender
    participant C as Relay 9009 (control)
    participant D as Relay 9010-9013 (data)
    participant R as Receiver
    Note over S: newClient, băm file song song, local relay, multicast
    S->>C: kết nối TCP
    S->>C: PAKE siec (A)
    C-->>S: PAKE siec (B)
    S->>C: salt, password, room (gửi liền)
    C-->>S: banner + IP + capability
    C-->>S: ok (phòng mới, Sender chờ)
    loop mỗi 1 s tới khi có peer thứ hai
        C-->>S: frame 0x01
    end
    Note over R: multicast 200 ms chạy đua với dial relay (trễ 75 ms)
    R->>C: TCP, PAKE siec, salt, password, room
    C-->>R: banner + IP + capability, ok (peer thứ hai)
    Note over C: io.Copy hai chiều giữa hai socket
    R->>S: pake1
    S-->>R: pake2
    R->>S: ips? (mã hóa)
    S-->>R: cổng local relay + IP LAN (mã hóa)
    Note over R: thử TCP tới từng IP LAN, tối đa 500 ms mỗi IP
    R->>S: handshake + offer SPAKE2 kèm pake-pq-v3
    S-->>R: PAKESelect (PQ)
    R->>S: PQ bước 1
    S-->>R: PQ bước 2
    R->>S: PQ bước 3 + PAKEConfirm A
    S-->>R: PAKEConfirm B + SASInit
    R->>S: SASInit
    par Receiver mở data channel
        R->>D: 4 kết nối TCP, fast admission room-0..3
    and Sender mở data channel
        S->>D: 4 kết nối TCP, fast admission hoặc handshake đầy đủ
    end
    S->>R: SenderInfo (mã hóa)
    R->>S: RecipientReady (danh sách chunk cần)
    loop worker trên mỗi data channel lấy chunk từ hàng đợi chung
        S->>R: vị trí 8 byte + 32 KiB, AES-GCM (qua D)
    end
    R->>S: CloseSender
    S-->>R: CloseRecipient
    Note over R: preflight băm lại file vừa nhận
    R->>S: Finished
    S-->>R: Finished
    Note over C,D: một chiều io.Copy kết thúc thì deleteRoom đóng cả hai socket
```

### 2.1 CLI và chọn relay

Code cho thấy `send` và `receive` gán proxy toàn cục cho `comm` (`src/cli/cli.go:718-719`, `src/cli/cli.go:1164-1165`). Khi người dùng không chỉ định relay (`src/cli/cli.go:468-475`), cả hai phía tra DNS TXT `relays.getcroc.com` (`src/publicrelay/directory.go:21`, `src/publicrelay/directory.go:83`); lỗi thì dùng bốn relay dự phòng `1..4.getcroc.com:9009` (`src/publicrelay/publicrelay.go:17-19`). Sender đọc cache `best-relay` (`src/cli/cli.go:426`) hoặc chạy đua probe `ping`/`pong` tới mọi relay với timeout 1 s (`src/cli/cli.go:566-587`, `src/publicrelay/publicrelay.go:13`, `src/publicrelay/publicrelay.go:52-87`, `src/tcp/tcp.go:839-877`), rồi sinh code ánh xạ tới relay thắng (`src/cli/cli.go:455-461`). Receiver suy ra relay và danh sách ứng viên từ code (`src/cli/cli.go:1289-1296`). Sender tính 5 cổng cho local relay từ `--port 9009` và `--transfers 4` (`src/cli/cli.go:149-150`, `src/cli/cli.go:761-764`).

### 2.2 Khởi tạo client

`newClient` bắt đầu đồng hồ startup (`src/croc/croc.go:445`) và tách code (`src/croc/croc.go:486-492`). Tên phòng là hex SHA-256 của phần chọn phòng nối với chuỗi `croc`: từ đầu với code 3 từ, hai từ đầu với code 4 từ, 4 byte đầu với code kiểu cũ; phần còn lại là passphrase PAKE (`src/codephrase/codephrase.go:246-266`). Mảng kết nối có 16 phần tử: chỉ số 0 là control, chỉ số `j+1` là data channel `j` (`src/croc/croc.go:495`, `src/croc/croc.go:3058`). Receiver chuẩn bị SPAKE2 ngay lúc khởi tạo (`src/croc/croc.go:511-519`).

### 2.3 Kết nối control và relay handshake

Sender (`src/croc/croc.go:1986-2025`) và receiver (`src/croc/relay_dial.go:201-301`) cùng đi qua `connectRelayControlContext` (`src/croc/relay_dial.go:154-181`): chạy đua dial TCP tới địa chỉ IPv6 và IPv4 của relay, lệch nhau 50 ms, timeout 5 s (`src/croc/relay_dial.go:19`, `src/croc/relay_dial.go:155`), rồi chạy `HandshakeTCPServerCapability`:

1. Client gửi phần PAKE `siec` dựng từ weak key cố định `{1,2,3}` và chờ phần của relay (`src/tcp/tcp.go:436`, `src/tcp/tcp.go:981-991`; phía relay `src/tcp/tcp.go:471-483`).
2. Client gửi liền ba frame không chờ: salt, password mã hóa, room mã hóa (`src/tcp/tcp.go:1006-1041`). Khóa là PBKDF2 của khóa PAKE (`src/crypt/crypt.go:32`).
3. Relay so password (`src/tcp/tcp.go:509-523`), đọc room nếu nó tới trong 5 ms (`src/tcp/tcp.go:529-541`), rồi gửi banner dạng `cổng-data|||IP:port-client|||capability` đã mã hóa; phần capability chỉ có khi relay bật fast admission và room tới sớm (`src/tcp/tcp.go:552-570`). Banner của relay công cộng là danh sách cổng data `ports[1:]` (`src/cli/cli.go:1434`, `src/cli/cli.go:1468`).
4. Relay xếp phòng và gửi `ok`, `room full` hoặc `rate limited` (`src/tcp/tcp.go:589-688`); client kiểm tra ở `src/tcp/tcp.go:1074-1092`.

### 2.4 Ghép phòng và chuẩn bị phía receiver

Peer đầu tiên tạo phòng, nhận `ok` ngay, rồi relay gửi frame 1 byte `0x01` cho nó mỗi giây (`src/tcp/tcp.go:347-385`, `src/tcp/tcp.go:366`). Peer thứ hai nhận `ok`; relay chờ xác nhận của peer đầu rồi nối hai socket bằng `io.Copy` hai chiều (`src/tcp/tcp.go:648-683`, `src/tcp/tcp.go:802-824`).

Sender chờ trên control bằng `senderWaitForHandshake` (`src/croc/croc.go:1639-1759`): bỏ qua `0x01`, trả `pake1` bằng `pake2`, trả `ips?` bằng danh sách IP LAN mã hóa có cổng local relay đứng đầu (`src/croc/croc.go:1680`, `src/croc/croc.go:1687`), và thoát khi nhận chuỗi `handshake` (`src/croc/croc.go:1748-1750`).

Receiver, trước khi gửi `handshake`:

- chạy đua multicast discovery với dial relay công cộng trễ 75 ms (`src/croc/relay_dial.go:20`, `src/croc/relay_dial.go:201-301`);
- làm local probe: PAKE `pake1`/`pake2` rồi `ips?` (`src/croc/receiver_probe.go:15-103`), nằm trong bước kết nối relay khi dùng relay công cộng (`src/croc/relay_dial.go:55-57`) hoặc ngay sau đó (`src/croc/croc.go:2225-2229`);
- thử TCP tuần tự tới từng IP LAN của sender, mỗi IP tối đa 500 ms (`src/croc/croc.go:2266-2267`); thành công thì chuyển control sang local relay của sender;
- gửi `handshake` (`src/croc/croc.go:2287`) và lấy danh sách cổng data từ banner (`src/croc/croc.go:2290-2293`).

### 2.5 PAKE giữa hai peer, receiver khởi tạo

Receiver gửi offer SPAKE2 (curve `p384`, danh sách feature có `pake-pq-v3`) ngay sau `handshake` (`src/croc/croc.go:2363-2368`, `src/croc/pq.go:74-97`, `src/pakekey/pakekey.go:40`, `src/pakekey/negotiation.go:10`). Với `--pake auto` mặc định (`src/cli/cli.go:261`), sender thấy feature PQ thì trả `PAKESelect` (`src/croc/pq.go:187-196`), receiver khởi động lại bằng PAKE hậu lượng tử `cpaceoquake-p384-mlbuaskem1024` (`src/croc/pq.go:204-218`, `src/pakekey/pq.go:20-21`). Ba bước PQ nằm ở `src/croc/pq.go:98-159`: receiver gửi bước 1, sender trả bước 2, receiver gửi bước 3 kèm `PAKEConfirm` A. Sender gửi `PAKEConfirm` B (`src/croc/croc.go:2974-2980`). Chỉ các message loại PAKE được đi không mã hóa; loại khác bị từ chối khi chưa có khóa (`src/croc/croc.go:3158-3162`).

### 2.6 Dẫn xuất khóa và mã hóa

`pakekey.Derive` dùng HKDF-SHA256 sinh khóa mã hóa, hai khóa xác nhận, SAS root và session ID (`src/pakekey/pakekey.go:104-156`); bên A luôn là receiver (`src/pakekey/pakekey.go:76-78`). Sau xác nhận, client tạo `dataAEAD` AES-GCM (`src/croc/croc.go:2985-2990`), đánh dấu `peer-pake-complete` (`src/croc/croc.go:2998`) và gửi `SASInit` (`src/croc/sas.go:57-87`). Không có `--confirm` thì SAS xong ngay khi nhận `SASInit` của bên kia (`src/croc/sas.go:100-104`) và gọi `activateSecureChannel` (`src/croc/tailcat_negotiation.go:187-211`). Message điều khiển được mã hóa bằng `crypt.Encrypt` (`src/message/message.go:114-116`); chunk dữ liệu dùng `dataAEAD` (`src/croc/croc.go:4034-4039`).

### 2.7 Trao đổi thông tin file

Với relay, `activateSecureChannel` gọi `activateRelayDataChannels` (`src/croc/croc.go:3002-3014`). Sender chỉ gửi `SenderInfo` khi kênh đã "secured", tức data channel đã mở xong, và khi việc băm file đã xong (`src/croc/croc.go:3313-3352`, chờ ở `src/croc/croc.go:3316`). Băm mặc định là xxhash (`src/croc/progressive_hash.go:14`). Receiver xử lý trong `processSenderInfo` (`src/croc/croc.go:2631`), đánh dấu `file-metadata-ready` (`src/croc/croc.go:2831`), chỉ hỏi chấp nhận khi không có `--yes` (`src/croc/croc.go:2729`), rồi với từng file chạy `preflightReceiveFile` (`src/croc/croc.go:3667`), mở hoặc tạo file (`src/croc/croc.go:3367-3434`) và gửi `RecipientReady` chứa `CurrentFileChunkRanges` (`src/croc/croc.go:3468-3492`).

### 2.8 Data channel

`activateRelayDataChannels` mở song song `min(số cổng trong banner, 8)` kết nối (`src/croc/croc.go:3003`, `src/croc/croc.go:3031`); kết nối thứ `j` tới cổng `RelayPorts[j]`, tên phòng `<room>-<j>` (`src/croc/croc.go:3039-3047`), và hàm chờ đủ tất cả (`src/croc/croc.go:3074`). Mỗi kết nối thử fast admission trước: gửi token capability, chờ `ok` (`src/tcp/tcp.go:923-956`). Token hỏng, hết hạn hoặc relay không hỗ trợ thì client đóng kết nối và làm lại relay handshake đầy đủ trên một kết nối TCP mới (`src/tcp/tcp.go:961-963`). Token là HMAC-SHA256, sống 30 s kể từ lúc relay cấp ở handshake control, gắn với IP nguồn và phòng cha, chỉ hợp lệ cho hậu tố nhỏ hơn số stream tối đa, và không dùng lại được (`src/tcp/capability.go:20`, `src/tcp/capability.go:84-153`). Local relay của sender không bật fast admission (`src/croc/ctx.go:33`). Receiver khởi động worker nhận cho từng kênh (`src/croc/croc.go:3067-3068`); mốc `transport-ready` được đánh dấu sau khi mở xong (`src/croc/croc.go:3108-3122`).

### 2.9 Gửi và nhận chunk qua hàng đợi chung

Khi nhận `RecipientReady` (`src/croc/croc.go:3236-3260`), sender mở file và tạo `requestedChunkQueue` (`src/croc/croc.go:3751`, `src/croc/chunk_queue.go:81-118`). Mỗi data channel có một worker lấy vị trí kế tiếp bằng `claim` dưới mutex (`src/croc/chunk_queue.go:49-61`, `src/croc/croc.go:3997`), nên kênh nào gửi nhanh sẽ lấy nhiều chunk hơn. Chunk dài 32 KiB (`TCP_BUFFER_SIZE/2`, `src/croc/croc.go:3985`, `src/models/constants.go:16`). Payload gồm 8 byte vị trí little-endian và dữ liệu (`src/croc/croc.go:4002`, `src/croc/croc.go:4030`), được nén nếu file được chọn nén, mã hóa AES-GCM (`src/croc/croc.go:4034-4039`) và gửi thành một frame (`src/croc/croc.go:4045`). Receiver giải mã tại chỗ (`src/croc/croc.go:3819`), đánh dấu `first-decrypted-data-byte` (`src/croc/croc.go:3824`), đọc vị trí và `WriteAt` (`src/croc/croc.go:3854`, `src/croc/croc.go:3891`). Vì ghi theo vị trí, thứ tự chunk giữa các kênh không quan trọng.

### 2.10 Resume

Receiver tạo file mới rồi `Truncate` tới đủ kích thước (`src/croc/croc.go:3412-3431`). Nếu file đích đã có đúng kích thước, `MissingChunksFile` coi mỗi chunk 32 KiB toàn byte 0 là thiếu (`src/croc/croc.go:3399-3410`, `src/utils/utils.go:462-520`, `src/utils/utils.go:499`). Kết quả có dạng `[chunkSize, start1, count1, start2, count2, ...]`; danh sách rỗng nghĩa là cả file (`src/croc/chunk_queue.go:32-35`). Sender chỉ gửi các chunk được yêu cầu. Khi kết nối đứt, client thử lại tối đa 10 lần (`src/croc/croc.go:79`, `src/croc/croc.go:865-912`).

**Suy luận**: lần thử lại đi qua đúng nhánh trên nên chỉ các chunk còn toàn 0 được gửi lại. Một chunk thật sự toàn 0 cũng bị gửi lại; chunk hỏng nhưng khác 0 không bị phát hiện ở bước này mà ở bước kiểm tra hash.

### 2.11 Kiểm tra hash

`preflightReceiveFile` so hash của file đích với `FileInfo.Hash` khi file đã tồn tại với đúng kích thước; khớp thì đánh dấu xong và bỏ qua (`src/croc/receive_preflight.go:45-50`, `src/croc/receive_preflight.go:77-91`). Comment ở `src/croc/receive_preflight.go:17-18` nói nội dung đĩa được kiểm tra lại sau khi nhận. Code cho thấy sau `CloseSender`/`CloseRecipient` (`src/croc/croc.go:3284-3299`), `updateState` (`src/croc/croc.go:3305`) quay lại vòng lặp bắt đầu từ chính file vừa nhận (`src/croc/croc.go:3663-3667`), nên preflight chạy lại và băm file đó. **Chưa xác minh** đầy đủ nhánh hash không khớp: theo code, receiver sẽ hỏi ghi đè hoặc resume (`src/croc/receive_preflight.go:103-116`, `src/croc/croc.go:3596-3650`) trừ khi có `--overwrite`.

### 2.12 Đóng

Receiver gửi `CloseSender` khi đủ chunk (`src/croc/croc.go:3904-3906`, `src/croc/croc.go:3947-3949`), sender trả `CloseRecipient`. Hết file, receiver gửi `Finished` (`src/croc/croc.go:3437-3449`), sender trả `Finished` và kết thúc (`src/croc/croc.go:3183-3190`). Trên relay, pipe dừng khi một chiều `io.Copy` kết thúc (`src/tcp/tcp.go:821`), sau đó `deleteRoom` đóng cả hai socket (`src/tcp/tcp.go:686`, `src/tcp/tcp.go:690-705`).

## 3. Message framing

| Lớp | Định dạng | Nguồn |
|---|---|---|
| Frame `comm` | 4 byte `croc` + `uint32` little-endian độ dài + body; header và body ghi bằng một `net.Buffers` dưới `writeMu` | `src/comm/comm.go:26`, `src/comm/comm.go:204-225` |
| Giới hạn đọc | body tối đa 64 MiB; sai magic hoặc quá cỡ thì lỗi; deadline đọc 3 h, riêng body 10 phút | `src/comm/comm.go:28`, `src/comm/comm.go:37`, `src/comm/comm.go:234-235`, `src/comm/comm.go:264`, `src/comm/comm.go:270`, `src/comm/comm.go:279-286` |
| Relay handshake | frame thô: phần PAKE `siec`, salt, password và room mã hóa, banner, xác nhận phòng | `src/tcp/tcp.go:977-1095` |
| Fast admission | tiền tố `croc-fast-admission-v1:` + token và room; relay trả `ok` không mã hóa | `src/tcp/capability.go:19`, `src/tcp/capability.go:155-170`, `src/tcp/tcp.go:592-601` |
| Keepalive của relay | frame 1 byte `0x01` gửi cho peer đang chờ | `src/tcp/tcp.go:366` |
| Local probe | JSON `SimpleMessage` loại `pake1`/`pake2`, sau đó `ips?` và danh sách IP mã hóa | `src/croc/receiver_probe.go:29-36`, `src/croc/croc.go:1668-1693` |
| Message điều khiển | JSON `Message` (trường `t v m b b2 n f`) → nén flate → AES-GCM nếu đã có khóa | `src/message/message.go:72-79`, `src/message/message.go:102-120` |
| Chunk dữ liệu | 8 byte vị trí + tới 32 KiB dữ liệu → nén tùy file → AES-GCM; một chunk một frame | `src/croc/croc.go:3985-4045` |

Hệ quả: framing của croc là "message trên byte stream". Mỗi lần đọc phải lấy đủ 8 byte header rồi đủ body (`src/comm/comm.go:259`, `src/comm/comm.go:292`), nên một byte trễ ở giữa frame chặn mọi frame sau nó trên cùng kết nối.

## 4. Số kết nối TCP và số cổng

| Đối tượng | Kết nối và cổng trong kịch bản tham chiếu | Nguồn |
|---|---|---|
| Relay | 5 cổng TCP mặc định: 9009 control có banner, 9010–9013 data; mỗi cổng là một `server` riêng với map phòng và bộ giới hạn riêng | `src/cli/cli.go:213-215`, `src/cli/cli.go:1381-1399`, `src/cli/cli.go:1439-1481` |
| Sender tới relay | 1 control tới 9009 + 4 data tới 9010–9013 = 5 kết nối TCP | `src/croc/croc.go:1989`, `src/croc/croc.go:3003`, `src/croc/croc.go:3039-3047` |
| Receiver tới relay | tương tự, 5 kết nối TCP | `src/croc/relay_dial.go:155`, `src/croc/croc.go:3039-3047` |
| Tại relay, mỗi lần truyền | 10 socket đã accept, 5 phòng (control và `<room>-0` tới `<room>-3`), 5 pipe, mỗi pipe 2 goroutine `io.Copy` | `src/tcp/tcp.go:283`, `src/tcp/tcp.go:802-824` |
| Phụ trội phía sender | 5 listener local relay (dò tối đa 200 cổng), dial thử loopback 100 ms trước mỗi listen, 1 kết nối loopback control tới chính local relay, multicast IPv4 và IPv6 | `src/croc/local_relay.go:34-38`, `src/croc/local_relay.go:79-86`, `src/croc/croc.go:1583-1585`, `src/croc/croc.go:1976-1983` |
| Phụ trội phía receiver | 2 phiên multicast, dial song song IPv6/IPv4 tới relay (bên thua bị đóng), mỗi IP LAN của sender một lần thử TCP | `src/croc/croc.go:2123-2136`, `src/croc/relay_dial.go:87-144`, `src/croc/croc.go:2266-2267` |
| Trước khi truyền | sender probe TCP `ping` tới từng relay nếu chưa có cache; cả hai tra DNS TXT | `src/cli/cli.go:566-587`, `src/publicrelay/publicrelay.go:69-74`, `src/publicrelay/directory.go:83` |
| Khi token fast admission hỏng | mỗi data channel thêm một kết nối TCP bị bỏ | `src/tcp/tcp.go:930`, `src/tcp/tcp.go:961-963` |

Code cho thấy `--transfers` và `--port` của sender chỉ quyết định cổng của local relay; số data channel trên relay công cộng do banner của relay quyết định (`src/croc/croc.go:2012`, `src/croc/croc.go:3003`). Relay đòi ít nhất 2 cổng (`src/cli/cli.go:1397-1399`).

**Suy luận** cho đường LAN: receiver mở 5 kết nối TCP tới IP LAN của sender, sender mở 5 kết nối loopback tới local relay của chính nó; dữ liệu vẫn đi qua một relay, chỉ là relay nằm trong tiến trình sender.

## 5. Relay thấy được gì và không thấy được gì

| Relay thấy | Nguồn |
|---|---|
| IP:port nguồn của mọi kết nối; IP của client còn được gửi lại trong banner | `src/tcp/tcp.go:293`, `src/tcp/tcp.go:557` |
| Mật khẩu relay ở dạng rõ sau khi giải mã (mặc định `pass123`) | `src/tcp/tcp.go:509-513`, `src/models/constants.go:24` |
| Tên phòng: SHA-256 của phần chọn phòng, giống nhau ở hai peer | `src/tcp/tcp.go:574-584`, `src/codephrase/codephrase.go:263-265` |
| Thời điểm, kích thước, hướng của từng frame; số data channel; tổng số byte | `src/tcp/tcp.go:802-824` |
| Nội dung không mã hóa trên control: `pake1`/`pake2` (có tên curve), chuỗi `handshake`, offer PAKE kèm danh sách feature, `PAKESelect`, các bước PQ, `PAKEConfirm` | `src/croc/receiver_probe.go:29-36`, `src/croc/croc.go:2287`, `src/croc/pq.go:74-97`, `src/croc/croc.go:3158-3162` |
| Frame đầu tiên mỗi chiều trên phòng control: relay chủ động decode message không mã hóa này để nhận ra phòng SSH | `src/tcp/tcp.go:761-768`, `src/tcp/tcp.go:810-815`, `src/cli/cli.go:1480` |

| Relay không thấy | Nguồn |
|---|---|
| Passphrase PAKE (phần sau của code) | `src/codephrase/codephrase.go:247-266` |
| Danh sách IP LAN và cổng local relay (mã hóa bằng khóa local probe) | `src/croc/croc.go:1687`, `src/croc/receiver_probe.go:81` |
| `SenderInfo`: tên file, kích thước, hash (message mã hóa bằng khóa PAKE giữa peer) | `src/croc/croc.go:3338-3352`, `src/message/message.go:114-116` |
| Nội dung chunk và vị trí chunk (vị trí nằm trong phần mã hóa) | `src/croc/croc.go:4030-4039` |

**Suy luận**: weak key `{1,2,3}` là giá trị công khai, nên PAKE với relay chỉ che password và room khỏi kẻ nghe lén thụ động trên chặng client–relay; nó không xác thực relay, kẻ chủ động đứng giữa có thể giả làm relay. Bí mật của dữ liệu dựa vào PAKE giữa hai peer. Tổng dung lượng file tuy nằm trong phần mã hóa nhưng suy ra được gần đúng từ lưu lượng.

## 6. Local relay và multicast discovery

Code cho thấy:

- Sender bật local relay trừ khi có `--no-local` (`src/cli/cli.go:146`, `src/croc/croc.go:1973-1984`). `setupLocalRelay` giữ 5 listener TCP, bắt đầu từ `--port` và dò tới 200 cổng (`src/croc/local_relay.go:18-60`, `src/croc/local_relay.go:62-133`), chạy cùng code relay (`src/croc/ctx.go:32-34`), banner là các cổng data local (`src/croc/local_relay.go:110-112`).
- Sender quảng bá payload `croc<cổng-control-local>` với `Delay` 20 ms tới nhóm `239.255.255.250` (cờ `--multicast`, `src/cli/cli.go:260`) và qua chế độ IPv6 của thư viện, trong 30 s; khi có `--local`, theo comment ở `src/croc/croc.go:1541`, việc quảng bá kéo dài liên tục (`src/croc/croc.go:1539-1561`).
- Sau 500 ms, sender tự nối loopback vào local relay và chờ `handshake` như với relay công cộng (`src/croc/croc.go:1569-1629`).
- Receiver nghe tối đa 200 ms trên IPv4 và IPv6, dừng ở phản hồi đầu tiên (`src/croc/croc.go:2086-2090`, `src/croc/croc.go:2123-2136`), đổi kết quả thành `IP:cổng` (`src/croc/relay_dial.go:183-196`) và chạy đua với relay công cộng (`src/croc/relay_dial.go:201-301`).
- Khi đi local, host của data channel lấy từ route control (`src/croc/croc.go:3018-3026`): receiver dùng IP LAN của sender, sender dùng `127.0.0.1` (`src/croc/croc.go:1583`, `src/croc/croc.go:1622`).

**Chưa xác minh**: cổng UDP, nhóm multicast IPv6 và ý nghĩa `TimeLimit` âm nằm trong thư viện `github.com/schollz/peerdiscovery v1.7.6` (`go.mod:20`), ngoài checkout.

## 7. Đường DERP/tailcat

Code cho thấy:

- Tailcat là WireGuard chạy userspace trên thư viện tailscale: DERP dùng để bootstrap, magicsock nâng lên UDP trực tiếp khi có thể, DERP làm dự phòng (`internal/tailcat/tailcat.go:4-19`). Bản đồ DERP tải qua HTTPS từ `https://tailcat.dev/derpmap.json` (`internal/tailcat/tailcat.go:90`, `internal/tailcat/tailcat.go:860-868`); region chọn bằng netcheck (`internal/tailcat/pickregion.go:33-37`).
- Dữ liệu chạy trên 8 luồng TCP ảo trong netstack, cổng 40000 + i (`src/croc/tailcat_stream_config_default.go:9`, `src/tailcattransport/config.go:13-18`, `src/tailcattransport/endpoint_supported.go:86-90`, `src/tailcattransport/endpoint_supported.go:223`).
- Điều kiện dùng: `--transport derp`, hoặc `auto` khi tổng dung lượng từ 128 MiB và peer hỗ trợ (`src/cli/cli.go:143`, `src/croc/tailcat_negotiation.go:27`, `src/croc/tailcat_negotiation.go:226-259`). `--transport relay`, `--local` hoặc build tag `croc_no_tailcat` tắt nó (`src/croc/tailcat_negotiation.go:227`, `src/tailcattransport/transport_unsupported.go:1`, `src/tailcattransport/transport_unsupported.go:12`).
- Ở `auto`, sender dùng staged transport: hẹn giờ 350 ms, hết giờ mà chưa chốt đường tailcat thì gửi `RelayStandby` và mở 2 data channel relay; đường tailcat không phải DERP thắng thì dùng ngay, DERP chỉ giữ làm dự phòng; chọn trong 8 s, setup tối đa 30 s (`src/croc/tailcat_negotiation.go:23`, `src/croc/tailcat_negotiation.go:28-29`, `src/croc/staged_transport.go:13-20`, `src/croc/staged_transport.go:122-137`, `src/croc/staged_transport.go:230-233`).
- Tailcat chỉ thay data channel; quyết định được đưa ra sau PAKE trên control relay (`src/croc/tailcat_negotiation.go:187-211`).

**Chưa xác minh**: cổng UDP thực tế và giao thức tới máy chủ DERP nằm trong `tailscale.com v1.106.4` (`go.mod:36`).

## 8. Mốc thời gian khởi động

Code cho thấy `startupTiming` ghi log ở mức debug, mỗi tên chỉ một lần, thời gian tính từ lúc `newClient` chạy (`src/croc/startup_timing.go:16-52`, `src/croc/croc.go:445`).

| Mốc | Vị trí | Bên | Ý nghĩa thực tế |
|---|---|---|---|
| `process-start` | `src/croc/startup_timing.go:24` | cả hai | lúc tạo client; việc CLI làm trước đó (tra DNS, và ở sender là probe relay, quét file) không được tính |
| `relay-control-ready` | `src/croc/client_state.go:97` | cả hai | khi `setConnection(0, ...)`; với sender là sau khi đã nhận `handshake` của receiver (`src/croc/croc.go:2011`, `src/croc/croc.go:1623`); với receiver dùng relay công cộng là sau local probe (`src/croc/croc.go:2212`) |
| `peer-pake-complete` | `src/croc/croc.go:2998` | cả hai | sau `PAKEConfirm` |
| `transport-ready` | `src/croc/croc.go:3117`, `src/croc/croc.go:3142` | cả hai | data channel đã mở xong |
| `file-metadata-ready` | `src/croc/client_state.go:72`, `src/croc/croc.go:2831` | sender: băm xong; receiver: nhận `SenderInfo` | |
| `recipient-ready` | `src/croc/croc.go:3488` | receiver | ngay trước khi gửi `RecipientReady` |
| `first-decrypted-data-byte` | `src/croc/croc.go:3824` | receiver | chunk đầu tiên giải mã xong |

**Suy luận** khi dùng các mốc này để đo: phần việc của CLI trước `newClient` không được tính. Với `--debug`, CLI còn gửi một HTTP GET lấy IP công khai trước khi tạo client (`src/cli/cli.go:391`, gọi ở `src/cli/cli.go:717` và `src/cli/cli.go:1237`), làm tăng thời gian thực nhưng không làm lệch mốc. Kiểm tra phiên bản chạy nền và tắt được bằng `--no-update-check` (`src/cli/cli.go:258`, `src/cli/updatecheck.go:114-137`).

## 9. Trạng thái phòng trên relay

```mermaid
stateDiagram-v2
    state "Chưa có phòng" as NoRoom
    state "Chờ peer thứ hai" as Waiting
    state "Đủ hai peer, chờ xác nhận peer đầu" as Full
    state "Đang pipe, io.Copy hai chiều" as Piping
    state "Đã xóa, đóng cả hai socket" as Deleted
    [*] --> NoRoom
    NoRoom --> Waiting: peer đầu qua handshake, admitToRoom tạo phòng, gửi ok
    Waiting --> Waiting: mỗi 1 s gửi frame 0x01
    Waiting --> Deleted: gửi 0x01 lỗi, TTL 3 h, relay dừng
    Waiting --> Deleted: bị đuổi khi đã đủ 128 phòng chờ
    Waiting --> Full: peer thứ hai, gửi ok
    Full --> Full: peer khác nhận room full
    Full --> Piping: firstConfirmation không lỗi
    Piping --> Piping: peer khác nhận room full
    Piping --> Deleted: một chiều io.Copy kết thúc
    Piping --> Deleted: TTL 3 h trong deleteOldRooms
    Deleted --> [*]
```

Chuyển trạng thái ở `src/tcp/tcp.go:119-164` (tạo, ghép, đuổi), `src/tcp/tcp.go:614-688` (gửi `ok`, `room full`, chờ xác nhận, pipe), `src/tcp/tcp.go:347-385` (keepalive), `src/tcp/tcp.go:392-428` (TTL) và `src/tcp/tcp.go:690-705` (xóa). Kiểm tra `rate limited` diễn ra trước khi chạm vào phòng (`src/tcp/tcp.go:605-612`).

| Giới hạn mỗi cổng | Mặc định | Nguồn |
|---|---|---|
| Handshake đang chờ | 64, trong đó 32 mỗi IP nguồn | `src/tcp/defaults.go:7-8`, `src/tcp/tcp.go:293` |
| Thời hạn message đầu, cả handshake | 1 phút, 5 phút | `src/tcp/defaults.go:9-10` |
| Phòng chờ | 128, vượt thì đuổi phòng chờ cũ nhất | `src/tcp/defaults.go:11`, `src/tcp/tcp.go:134-156` |
| Dọn phòng | mỗi 10 phút, xóa phòng mở quá 3 h, kể cả phòng đang pipe | `src/tcp/defaults.go:12-13`, `src/tcp/tcp.go:401-405` |
| Tần suất join | 30 lần mỗi IP nguồn, 30 lần mỗi phòng, trong 1 phút | `src/tcp/defaults.go:14-16`, `src/tcp/admission.go:37-60` |

## 10. Chưa xác minh

- Số cổng và banner thật của các relay công cộng đang chạy. Code mặc định là 5 cổng, nhưng `webcli` cho phép tới 9017 (`src/webcli/webcli.go:51`), gợi ý có relay dùng nhiều cổng data hơn.
- Phiên bản relay công cộng có bật fast admission hay không; relay cũ không cấp capability thì mọi data channel đi handshake đầy đủ.
- Nội bộ `peerdiscovery` và `tailscale.com` (mục 6, 7).
- Nhánh hash không khớp sau khi nhận (mục 2.11) và chi tiết đường gộp file nhỏ (`src/croc/bundle.go`), chưa phân tích.
