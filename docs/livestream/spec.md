# Đặc tả livestream qua relay SFU trên croc-quic (v5.1, bản đã tối ưu)

Bản này thay cho đặc tả v5.0 ("Đặc tả toàn phần để code từ đầu tới cuối"). Nó giữ nguyên mục tiêu, kiến trúc, định dạng gói và bộ kịch bản kiểm thử LS-AC0..LS-AC6 của v5.0. Phần thay đổi gồm ba loại: sửa chỗ mâu thuẫn hoặc thiếu (mục 1), chốt những quy ước v5.0 bỏ ngỏ, và đổi vài tham số không đạt được chính tiêu chí của v5.0. Mỗi thay đổi có lý do và nơi cài đặt trong mã. Mã nguồn: `src/livestream/`. Kết quả đo: `benchmark/results/livestream/`.

## 1. Những gì đã sửa so với v5.0

| # | Chỗ trong v5.0 | Vấn đề | Sửa trong v5.1 |
|---|---|---|---|
| 1 | §4, `UniStreamWriteDeadline = 500 ms` áp cho mọi khung | Ở 200 kbit/s (LS-AC2b), một keyframe 360p khoảng 12 kB mất gần 0,5 s chỉ riêng thời gian truyền, chưa kể audio và mất gói. Hạn 500 ms hủy gần như mọi keyframe, viewer yếu nhìn màn hình đen. Tiêu chí của chính LS-AC2b ("xem được theo nhịp keyframe") không đạt được | P-frame giữ hạn 500 ms, keyframe hạn 2 s (`KeyframeDeadline`). Keyframe quá `MaxQueueAge` chỉ bị bỏ khi đã có keyframe mới hơn cùng tầng đang chờ sau nó |
| 2 | §4, nâng lại 720p sau đúng 10 s ổn định | Đường truyền nằm giữa 300 kbit/s và 2 Mbit/s cứ 10 s thử lên 720p, nghẽn, rồi 3 s sau mới hạ. Người xem thấy hình đứng hoặc vỡ khoảng 3 s trên mỗi 13 s | Lần thử nâng thất bại trong 15 s đầu (`UpgradeProbation`) thì hạ sau 1 s thay vì 3 s, và khoảng chờ lần sau gấp đôi: 10 → 20 → 40 → 80 → 160 s. Ổn định 1 phút thì khoảng chờ về lại 10 s |
| 3 | §6.3 `stream_state` "Ký: Streamer", nhưng hộp Reconnect nói Server phát `stream_state="paused"` | Relay không có khóa của streamer, nên không ký được bản tin này | `paused` là bản tin duy nhất relay được gửi không ký. Viewer chấp nhận `stream_state` không ký chỉ khi `state = "paused"` và coi nó là thông báo, không phải lệnh |
| 4 | Hộp Reconnect: "Streamer nối lại đúng phòng đang tạm dừng, Server gửi NGAY challenge" | Relay không phân biệt được lần nối lại với một `create_room` mới trùng RoomID. Relay cũng có thể chưa biết kết nối cũ đã chết (idle timeout 30 s), nên phòng vẫn "đang live" chứ chưa "tạm dừng" | Thêm tên room `live-sfu-v2:resume:<RoomID>`. Relay luôn gửi challenge cho tên này. Chữ ký đúng và bí mật nối lại đúng thì kết nối mới thay kết nối cũ, kể cả khi relay chưa phát hiện kết nối cũ chết |
| 5 | Không quy định relay phát hiện streamer mất kết nối thế nào | Idle timeout của relay là 30 s (giữ cho truyền tệp), lớn hơn cả cửa sổ ân hạn 15 s | Client live xin idle timeout 10 s và keep-alive 3 s (`LiveClientConfig`). QUIC dùng giá trị nhỏ hơn của hai bên, nên relay không phải đổi cấu hình truyền tệp. Ngoài ra relay coi streamer là tạm dừng khi 6 s không nhận gói nào (`HostSilence`), và tự bỏ trạng thái tạm dừng nếu gói đến lại trên cùng kết nối |
| 6 | LS-AC5 "đứt mạng 5 s nối lại (resume_room)" | Đứt 5 s thì kết nối QUIC vẫn sống (idle timeout 10 s), nên không có `resume_room`. Kịch bản đo đúng việc "xem tiếp" nhưng không đo nhánh resume | LS-AC5 có hai ca: đứt 5 s (kết nối sống, hình chạy lại) và đứt 12 s (kết nối chết, bắt buộc qua `resume_room`) |
| 7 | §6.1 AAD bọc khóa = SessionID ‖ viewer_id ‖ epoch | Không gắn `viewer_pub`. Relay độc hại có thể thay `viewer_pub` trong `join_req` bằng khóa của nó, ký lại, và chuyển nguyên `pake_a` của viewer thật. Streamer cấp vé chat cho khóa của relay. Viewer thật vẫn giải bọc được nhưng không chat được, và không biết vì sao | AAD = SessionID ‖ viewer_id ‖ epoch ‖ viewer_pub. Thay khóa làm việc giải bọc thất bại ngay ở viewer, báo lỗi xác thực (mã 2) |
| 8 | §6.3 `pli_req` "Ký: Viewer" nhưng body không có `viewer_id` | Streamer không biết dùng khóa nào để kiểm chữ ký | Thêm `viewer_id` vào body của `pli_req` |
| 9 | §5 Studio cần tầng của từng viewer, nhưng `viewer_stats` chỉ có `layer_counts` | Thiếu dữ liệu cho danh sách viewer | Thêm `viewer_layers: {"<id>": layer}` (chỉ gửi khi phòng có ≤ 200 viewer, để bản tin nhỏ) |
| 10 | §3.2 Jitter window theo RTT viewer ↔ relay | Một khung mất trên chặng streamer → relay được phát lại sau 1 RTT của chặng đó. Viewer gần relay nhưng streamer xa thì cửa sổ quá ngắn | `pong` của relay mang thêm `host_rtt_ms`. Viewer lấy RTT lớn hơn của hai chặng |
| 11 | §3.2 coi JitterWindow là độ trễ phát cố định (bảng ngân sách §3.1, dòng 6) | Trong cài đặt, khung đến đúng thứ tự được giao ngay. JitterWindow chỉ là thời gian tối đa chờ một khung còn thiếu | Ghi rõ: JitterWindow là hạn chờ khung thiếu, không phải bộ đệm phát. Độ trễ đồng bộ hình–tiếng do Player (Hybrid Clock) quyết định |
| 12 | §6.1 "đưa viewer_pub vào revoked_viewer_pubs ... không dùng viewer_pub cũ vào lại được" | Mỗi lần vào phòng, viewer sinh cặp khóa mới. Danh sách thu hồi chỉ chặn đúng khóa cũ, không chặn được người | Ghi rõ giới hạn: thứ chặn người bị kick là `rotate_invite` (mã cũ hết hiệu lực) cùng rekey. Ai lấy được mã mới từ người khác thì vào lại được. v5.1 không có danh tính theo người (giống v5.0) |
| 13 | §6.3 "msg_seq tăng theo bên gửi" | Không nói relay là một bên gửi | Relay đánh số bản tin của chính nó theo từng phòng. Viewer giữ hai bộ đếm: bản tin streamer ký và bản tin relay |
| 14 | §4 GOP cache "chốt mốc lastCachedSeq" | Mỗi tầng có TrackSeq riêng, nên một mốc chung không đủ | Relay thêm khung vào cache, phát khung cho viewer và chép cache cho viewer mới, cả ba dưới cùng một khóa phòng. Vì vậy mỗi khung tới viewer đúng một lần, qua cache hoặc qua luồng live, không cần mốc |
| 15 | Không có giới hạn tốc độ vào phòng theo nguồn sau khi bỏ `admissionLimits` | — | Giữ giới hạn theo phòng `--live-max-join-rate` (30/s). Giới hạn kết nối QUIC theo IP nguồn (`--max-conns-per-source`, mặc định 72) vẫn áp dụng: một lớp học sau cùng một NAT tối đa 72 viewer, trừ khi nâng cờ này |
| 16 | Từ chối viewer (sai phòng, phòng đầy) chỉ bằng CONNECTION_CLOSE | CONNECTION_CLOSE có thể tới trước chữ "ok" của bắt tay relay, client chỉ thấy stream bị reset, không biết lý do | Relay gửi bản tin `error` không ký `{code, reason}` rồi mới đóng. Client đọc nó ở bước chờ `joined` |
| 17 | Relay "chuyển thẳng" chat | Relay kiểm được vé và chữ ký chat vì chỉ dùng khóa công khai | Relay bỏ khung chat sai vé, sai chữ ký hoặc giả người gửi trước khi phát, đồng thời giới hạn 5 tin/s cho mỗi viewer |
| 18 | §6.1 viewer vào phòng qua bốn lượt chờ relay nối tiếp nhau: yêu cầu vào relay → `joined` → `join_req`/`join_welcome` → `ready_media` | Trên đường client–relay có RTT 145 ms, riêng việc chờ đã gần 0,6 s, chưa kể vòng đi về giữa relay và streamer | Viewer gửi `join_early` ngay sau yêu cầu vào relay, và relay bắt đầu phát media cùng lúc chuyển `join_welcome`. Còn hai lượt chờ: bắt tay QUIC, rồi một vòng cho mọi thứ còn lại. Streamer cũng gửi `create_room` ngay sau yêu cầu vào relay. Chi tiết ở mục 3 |

Các điểm v5.0 đúng và giữ nguyên: số overhead (video 124 B, audio 116 B), khóa theo track bằng HKDF, nonce = Epoch ‖ TrackSeq, ghim khóa streamer bằng 16 hex đầu SHA-256, PAKE SPAKE2 p384 với `pakekey.PurposeLive`, 16 bản tin điều khiển (v5.1 thêm hai, xem điểm 18), giữ nguyên `ClientConfig()`/`RelayConfig()` của truyền tệp.

## 2. Kiến trúc

Một streamer đẩy media lên relay một lần. Relay chép bản mã tới N viewer (SFU, không chuyển mã). Relay không có khóa media: nó chỉ đọc header rõ để định tuyến, và kiểm được những gì chỉ cần khóa công khai (chữ ký chat, chữ ký `join_req` và `join_early`).

- Một cổng UDP, mặc định 9009, dùng chung với truyền tệp. Relay nhận ra client live qua tên room `live-sfu-v2:{host|resume|view}:<RoomID>` sau bắt tay relay sẵn có (mật khẩu relay vẫn bắt buộc). Client live bỏ qua giới hạn 30 lần vào phòng mỗi phút của truyền tệp và không ghép cặp 1–1.
- Mỗi client live mở **một kết nối QUIC riêng** (không dùng chung với truyền tệp):
  - stream 0 (hai chiều): bản tin điều khiển JSON có ký và khung chat nhị phân, mỗi khung có 4 byte độ dài big-endian, tối đa 64 KiB. Byte đầu `{` là JSON, `0x02` là khung nhị phân;
  - mỗi khung video là **một unidirectional stream**: mở, ghi, đóng;
  - mỗi gói Opus là **một DATAGRAM** (RFC 9221).
- Cấu hình QUIC (`src/quictransport/params.go`): `LiveClientConfig()` bật datagram, nhận tối đa 256 uni stream, idle timeout 10 s, keep-alive 3 s; `LiveRelayConfig()` bật datagram, nhận tối đa 128 uni stream mỗi client. Relay dùng `LiveRelayConfig()` cho mọi kết nối khi bật live, vì trước stream đầu tiên nó chưa biết client là loại nào. Client truyền tệp không bao giờ mở uni stream hay gửi datagram, nên không bị ảnh hưởng.

## 3. Mã mời và khóa

**Mã mời:** `w1-w2-w3-w4-w5-w6-<pin>`, 6 từ trong danh sách Google English của croc (7.223 từ, ≈ 12,8 bit/từ), rồi 16 hex của pin.

- `RoomID = hex(SHA-256("croc-live-room-v2:" + w1-w2)[:16])`: chỉ để relay tìm phòng.
- Mật khẩu PAKE = `w3-w4-w5-w6`, ≈ 51 bit.
- `pin = hex(SHA-256(S_Pub)[:8])`.

**Danh tính phiên:** streamer sinh cặp khóa Ed25519 (S_Pub, S_Priv) và SessionID 16 byte ngẫu nhiên, giữ nguyên suốt buổi live. SessionID là `room_id` trong mọi bản tin và là salt của mọi dẫn xuất khóa.

**Khóa media theo epoch.** Mỗi epoch có `K_media` và `K_chat_room`, 32 byte ngẫu nhiên. Từ đó:

- `K_track = HKDF-SHA256(ikm=K_media, salt=SessionID ‖ epoch_BE32, info="croc-live-track:" ‖ track_byte)` cho track 0 (Opus), 1 (720p), 2 (360p);
- `K_chat_k = HKDF-SHA256(ikm=K_chat_room, salt=SessionID ‖ epoch_BE32, info=ViewerPub_k)`.

Vector kiểm (`src/livestream/testvectors_test.go`), đã đối chiếu với một cài đặt HKDF/Ed25519 độc lập bằng Python: K_media = 32 × 0x01, SessionID = 16 × 0xab, epoch 1 cho K_track[0] = `87bff2aa…12dbf30f`; seed streamer 32 × 0x07 cho pin `fe812c12f3ab4ce6`.

**Vào phòng (viewer k):**

1. Relay cấp `viewer_id` bằng `joined` (không ký).
2. Viewer sinh cặp khóa Ed25519 tạm (V_Pub_k, V_Priv_k), chạy `pakekey.Init(w3..w6, role 0, "p384", PurposeLive, RoomID)`, gửi `join_req{viewer_id, viewer_pub, pake_a}` ký bằng V_Priv_k. Relay kiểm chữ ký và danh sách thu hồi, rồi chuyển tiếp cho streamer.
3. Streamer (role 1) tính khóa PAKE chung, `K_wrap_k = HKDF-SHA256(K_pake, nil, "croc-live-wrap")`. Nó gửi `join_welcome{s_pub, pake_b, nonce, enc_secrets}` ký bằng S_Priv, trong đó `enc_secrets = AES-256-GCM(K_wrap_k, {media_key, chat_room_key, chat_ticket, stream_origin_ms, layers}, AAD = SessionID ‖ viewer_id ‖ epoch ‖ viewer_pub)`.
4. Viewer kiểm theo đúng thứ tự: (1) `pin(s_pub)` khớp mã mời, (2) chữ ký, (3) mới chạy PAKE và giải bọc. Sai bước nào cũng ngắt với mã 2 (`CodeAuthFailed`). Streamer trả `join_welcome` cả cho mật khẩu sai, nhưng viewer sai mật khẩu không tính được `K_wrap`. Mỗi lần thử sai chỉ cho biết đúng một mật khẩu là sai.
5. Viewer gửi `ready_media{preferred_layer, supports_datagram}`. Relay đẩy GOP cache rồi luồng live.

**Vào phòng sớm (từ 17/12, mặc định).** Viewer gộp bước 2 và bước 5 vào một bản tin `join_early{viewer_pub, pake_a, supports_datagram, preferred_layer}` ký bằng V_Priv_k, và ghi nó vào stream ngay sau yêu cầu vào relay, không chờ câu trả lời (`dialRoom`, `tcp.ConnectToTCPServerEarlyData`). Đây là dữ liệu 1-RTT, gửi sau khi đã kiểm chứng chỉ relay; 0-RTT vẫn tắt.

- Lúc đó viewer chưa biết `viewer_id` và SessionID, nên `room_id` của `join_early` là RoomID trong mã mời. Relay kiểm chữ ký, kiểm RoomID đúng là phòng viewer đã vào và kiểm danh sách thu hồi. Sau đó nó gửi cho streamer `join_for{viewer_id, request}`, trong đó `request` là nguyên phong bì `join_early` đã ký.
- Streamer kiểm lại chữ ký rồi trả `join_welcome` như bước 3. Relay chuyển `join_welcome` và phát media ngay sau nó, coi như đã nhận `ready_media`.
- Không mất tính chất an toàn nào. SessionID và `viewer_id` vẫn nằm trong AAD của `enc_secrets`, nên relay gán sai `viewer_id` hay tráo phòng chỉ làm viewer giải bọc thất bại. PAKE có RoomID trong ngữ cảnh. Media gửi sớm là bản mã; viewer sai mật khẩu không có khóa để đọc, và trước đây cũng xin được bản mã đó bằng `ready_media`.
- Tương thích: streamer báo `join_for: true` trong `create_room`/`resume_room`, relay báo lại cho viewer bằng `early: true` trong `joined`. Không có cờ này thì relay bỏ qua `join_early`, còn viewer đi tiếp theo bước 2–5 với cùng `pake_a`. Gặp relay cũ chỉ biết bắt tay PAKE thì viewer không gửi `join_early`.
- Trang Player có thể chưa giải mã được khi media tới. Bridge giữ các khung từ keyframe gần nhất và chỉ chuyển cho trang sau `player_ready` (chờ tối đa 5 s).

Vé chat: `ChatTicket_k = Ed25519_S_Priv("croc-live-chat-ticket-v1" ‖ SessionID ‖ epoch ‖ viewer_id ‖ ViewerPub_k)`. Streamer chat với `viewer_id = 0` và vé tự ký.

## 4. Định dạng gói (big-endian)

| Gói | Bố cục | Overhead |
|---|---|---|
| Video (uni stream) | Ver=0x02, Type=0x01, Track(1\|2), Flags(bit0 key, bit1 drop, bit2 SAuth=0), Epoch(4), Group(4), Seq(8), TsMs(4), Sender=0(4), PayloadLen(4) = 32 B header; Nonce(12) = Epoch ‖ Seq; AES-GCM(K_track, frame, AAD=header); Ed25519 S_Priv trên header ‖ nonce ‖ CT+tag | 124 B |
| Audio (datagram) | Ver, Type=0x02, Track=0, Flags=0, Epoch(4), Seq(8), TsMs(4), Sender=0(4) = 24 B; Nonce(12); AES-GCM(K_track0, opus, AAD=header); chữ ký | 116 B, Opus ≤ 1084 B |
| Chat (stream 0) | header 32 B (Type=0x03, Track=3, Group=0, TsMs=0, Sender=viewer_id, Seq=ChatSeq); ViewerPub(32); ChatTicket(64); Nonce = viewer_id ‖ ChatSeq; AES-GCM(K_chat_k, ChatJSON, AAD = header ‖ pub ‖ ticket); Ed25519 V_Priv trên toàn bộ phía trước | 236 B |

Bên nhận kiểm theo thứ tự: header hợp lệ, nonce trên dây khớp Epoch ‖ Seq, chữ ký, rồi mới giải AEAD. Khung video lớn nhất 2 MiB. Một uni stream chứa đúng một gói. Group: keyframe của hai tầng chụp từ cùng một ảnh có cùng TsMs, nên dùng chung số group; relay đổi tầng tại keyframe mà hình không nhảy.

ChatJSON: `{"kind":"chat","text":"…","ts_ms":…}` (1–500 byte UTF-8) hoặc `{"kind":"reaction","emoji":"❤️|🔥|👏|🎉","ts_ms":…}`. Mỗi bên gửi tối đa 5 tin/s; relay cũng giới hạn mức này.

## 5. Bản tin điều khiển

Phong bì: `{"op", "body_b64", "sig_b64"}` (base64 chuẩn có padding). Chữ ký Ed25519 trên `"croc-live-ctl-v1" ‖ op ‖ 0x00 ‖ body`. Mọi body có `room_id` (hex SessionID), `epoch`, `msg_seq` (tăng ngặt theo bên gửi suốt phiên). Relay đánh số riêng theo phòng.

| op | Chiều | Ký | Thay đổi so với v5.0 |
|---|---|---|---|
| create_room | streamer → relay | S_Priv | thêm `join_for` (streamer hiểu `join_for`) |
| challenge | relay → streamer | không | chỉ gửi trên room `resume:` |
| resume_room | streamer → relay | S_Priv | epoch phải lớn hơn epoch relay đang giữ |
| joined | relay → viewer; relay → streamer (viewer_id 0) | không | còn dùng để xác nhận create_room, resume_room, rotate_invite; thêm `early` (relay nhận `join_early`) |
| join_req | viewer → relay → streamer | V_Priv | chỉ còn dùng với relay hoặc streamer cũ |
| join_early | viewer → relay | V_Priv | mới; gộp `join_req` và `ready_media`, `room_id` là RoomID |
| join_for | relay → streamer | không; `request` bên trong do V_Priv ký | mới; chuyển `join_early` kèm `viewer_id` |
| join_welcome | streamer → relay → viewer | S_Priv | AAD có viewer_pub |
| ready_media | viewer → relay | V_Priv | gửi lại để đổi tầng ưu tiên |
| viewer_stats | relay → streamer, mỗi 1 s | không | thêm `viewer_layers` |
| viewer_left | relay → streamer | không | — |
| pli_req | viewer → relay → streamer, relay gộp 1,5 s | V_Priv | thêm `viewer_id` |
| kick_viewer | streamer → relay | S_Priv | — |
| rekey | streamer → relay → từng viewer | S_Priv | — |
| rotate_invite | streamer → relay | S_Priv | relay xác nhận bằng `joined`; RoomID mới đã có người dùng thì relay trả `error` và streamer rút mã khác |
| ping / pong | client ↔ relay, 2 s | không | pong thêm `host_rtt_ms` |
| stream_state | streamer → relay → viewer | S_Priv; riêng `paused` relay gửi không ký | xem mục 1, điểm 3 |
| error | relay → client, streamer → viewer | không / S_Priv | thêm `target_viewer_id` khi streamer từ chối một viewer |

Mã lỗi: 7 mã sẵn có (0 completed, 1 user cancel, 2 auth failed, 3 protocol error, 4 peer left, 5 timeout, 6 internal), cả trong `error.code` lẫn trong CONNECTION_CLOSE.

## 6. Relay SFU

- **Hàng đợi mỗi viewer:** 32 khung / 1 MiB. Hàng đầy thì P-frame mới bị bỏ và cả phần còn lại của group đó bị bỏ luôn (P-frame sau một khung thiếu không giải mã được). Keyframe luôn được nhận: nó thay mọi khung cũ cùng tầng.
- **Hạn:**
  - P-frame chờ quá 350 ms thì bỏ cả group;
  - mở và ghi một uni stream phải xong trong 500 ms với P-frame, 2 s với keyframe; quá hạn thì `CancelWrite`;
  - sau hạn đó, gói mất không được phát lại nữa.
- **Không bị chặn bởi viewer chậm:** relay chỉ giao khung cho bộ điều khiển tắc nghẽn của QUIC khi nó nhận. Hàng chờ nằm trong hàng đợi của viewer đó, nơi đo được tuổi và bỏ được, không nằm trong bộ đệm QUIC.
- **GOP cache:** mỗi tầng giữ group hiện tại, từ keyframe trở đi, tổng ≤ 1 MiB cho cả hai tầng. Không cache audio. Đổi epoch thì xóa cache.
- **Audio:** hàng đợi 10 gói (200 ms) mỗi viewer, đầy thì bỏ gói cũ nhất.
- **Simulcast (chỉ khi `preferred_layer = 0`):** đầu vào là tỉ lệ khung bị bỏ trong 1 s gần nhất và tuổi khung trong hàng đợi, không dùng RTT. Hạ khi bỏ > 15 % hoặc trễ hàng đợi > 200 ms liên tục 3 s. Nâng theo mục 1, điểm 2. Mọi lần đổi tầng xảy ra tại keyframe của tầng đích. Streamer tắt một tầng thì viewer được chuyển sang tầng còn lại.
- **PLI:** relay chuyển tối đa một `pli_req` mỗi 1,5 s cho cả phòng.
- **Giới hạn:** `--max-viewers-per-room` (1000), `--live-max-join-rate` (30 lần/s mỗi phòng), tối đa 128 phòng live, viewer phải vào xong (có `join_welcome` sau `join_early`, hoặc gửi `ready_media`) trong 15 s.
- **Vòng đời:**
  - streamer mất kết nối thì phòng chuyển `paused` và giữ 15 s;
  - `end_live` thì relay báo mọi viewer, đóng mọi kết nối với mã 0 rồi xóa phòng.

## 7. Streamer và viewer

- **Streamer** (`Host`):
  - mỗi khung video được niêm phong rồi xếp vào hàng đợi upload (cùng cấu trúc hàng đợi của relay);
  - hàng đợi upload trễ > 400 ms thì hạ bitrate 720p 2 → 1 → 0,5 Mbit/s (sự kiện `Bitrate` / `abr_bitrate`), mỗi bước cách nhau ít nhất 1 s; êm 15 s thì nâng lại một bước;
  - kick = thu hồi khóa, `kick_viewer`, epoch mới, `rekey` cho từng viewer còn lại bằng `K_wrap` của họ, ép keyframe, rồi `rotate_invite`;
  - mất kết nối thì thử `resume_room` trong 21 s với epoch mới.
- **Viewer** (`Viewer`):
  - jitter buffer cho tầng đang nhận: khung đúng thứ tự được giao ngay; một khoảng trống mở quá `JitterWindow = clamp(1,25 × RTT + 20 ms, 40, 300 ms)` thì nhảy tới keyframe đang chờ, hoặc bỏ group và gửi `pli_req`;
  - giữ khóa epoch trước cho khung còn trên đường; khung của epoch chưa có khóa được giữ lại tới khi `rekey` đến;
  - audio có cửa sổ chống phát lại 64 gói.
- **Web UI** (`src/livestream/webui`, lệnh `croc live`): Studio và Player trên `127.0.0.1`. WebSocket kiểm Origin và token 128 bit. Kênh JSON theo §5 của v5.0, kênh nhị phân `[track][flags][ts_ms BE32][bytes]`. Hybrid Clock và quy tắc vẽ theo §3.2 của v5.0.

## 8. Kiểm thử và nghiệm thu

| Mã | Cách kiểm trong v5.1 | Nơi |
|---|---|---|
| Giai đoạn 1 | test vector HKDF và pin đối chiếu độc lập; sửa từng byte của gói video, audio, chat đều bị từ chối; nonce lệch bị từ chối dù chữ ký đúng; `msg_seq` lùi hoặc lặp bị từ chối | `media_test.go` |
| Giai đoạn 2 | 10 viewer, `go test -race`; viewer ngừng đọc không làm viewer khác mất khung (≥ 95 % khung) | `live_test.go` |
| LS-AC0 | relay trên CPU 0, streamer và mọi viewer trên CPU 1 của cùng máy, qua loopback; 50/100/200 viewer × GSO bật/tắt × 3 lượt, mỗi lượt đo 60 s sau 10 s khởi động; CPU, RSS của relay; gói/s và Mbit/s viewer nhận; tỉ lệ khung nhận; độ trễ từ lúc phát tới lúc ra khỏi jitter buffer | `benchmark/livebench/ac0.sh` |
| LS-AC1 | Player trong Edge headless ghi phân bố \|delta\| mỗi giây | `webui`, `benchmark/results/livestream/ui-*` |
| LS-AC2 | lab 3 namespace: viewer yếu sau 600 kbit/s + 2 % mất (a) và 200 kbit/s + 5 % mất (b); 3 viewer khỏe; simulcast bật | `benchmark/livebench/ac2.sh` |
| LS-AC3 | relay độc hại đọc và sửa gói (không thấy nội dung rõ, mọi gói bị sửa đều bị từ chối); đoán RoomID; mật khẩu sai; pin streamer giả; vé chat giả hoặc mượn; nonce không lặp trên 3 track | `live_test.go`, `media_test.go` |
| LS-AC4 | viewer vào giữa GOP thấy hình đầu tiên < 500 ms (Go và trình duyệt); đổi nguồn không ngắt viewer | `live_test.go`, `webui` |
| LS-AC5 | đứt mạng streamer 5 s và 12 s; kick, mã cũ từ địa chỉ khác bị từ chối, mã mới vào được; `end_live` đóng phòng < 2 s | `benchmark/livebench/ac5.sh`, `live_test.go` |
| LS-AC6 | `go test -count=1 ./...` của toàn repo | |

Quy tắc báo cáo số liệu giữ như croc-quic: mọi số phải trỏ tới tệp dữ liệu thô; cái gì chưa đo thì ghi là chưa đo.

## 9. Định cỡ server

Bảng định cỡ của v5.0 (50 viewer / 2–4 vCPU, 200 viewer / 4–8 vCPU, 1000 viewer / 16+ vCPU) là ước lượng. Kết quả đo thật trên máy 2 vCPU nằm ở `docs/livestream/results.md`. Máy thử chỉ có 2 vCPU (hai luồng của một nhân), và relay phải chia nhân đó với chính các viewer giả lập. Vì vậy số đo là chặn dưới của năng lực relay, không phải con số cho máy riêng.
