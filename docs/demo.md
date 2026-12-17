# Kịch bản demo croc-quic

Demo khoảng 8 phút, đặt sau slide "6. Demo". Thầy sẽ thấy sáu điều:

1. relay trên máy AWS chỉ nghe một cổng UDP;
2. một tệp đi từ máy gửi qua relay tới máy nhận;
3. Wireshark chỉ thấy QUIC trên UDP, không có gói TCP nào tới relay;
4. ngắt giữa chừng rồi chạy lại, chỉ phần còn thiếu được gửi;
5. SHA-256 ở hai đầu khớp nhau;
6. livestream: một trang Studio phát hình và tiếng, trang Player xem qua mã mời, cũng qua relay ở Sydney trên đúng cổng UDP đó.

Địa chỉ IP của relay, vân tay chứng chỉ và mật khẩu relay không ghi trong repo. Trên máy demo, `demo-env.ps1` đặt hai giá trị đầu và đọc mật khẩu qua SSH vào biến môi trường, không ghi ra tệp. Trong tài liệu này, `<IP>` là IP public của máy EC2 (vùng ap-southeast-2).

## 1. Chuẩn bị

### Một ngày trước

- [ ] Máy EC2 đang chạy. Kiểm bằng SSH: `systemctl is-active croc-quic` phải in `active`.
- [ ] Security Group của máy EC2 mở inbound UDP 9009.
- [ ] Cài Wireshark (kèm Npcap) trên laptop. Máy hiện chưa có.
- [ ] Thư mục demo trên laptop có:
  - `croc-quic.exe` (bản Windows có lệnh `croc live`, bản cuối ngày 17/12, mã nguồn ở commit `524d0213`; SHA-256 bắt đầu bằng `f19e5b53d4d9af75`). Relay ở Sydney chạy cùng bản này;
  - `demo-env.ps1`;
  - `relay-lan.ps1` (chạy relay ngay trên laptop, mục 3b; bản gốc ở `docs/demo/`);
  - `demo-20MiB.bin` (tệp ngẫu nhiên).
- [ ] Tạo tệp lớn cho phần ngắt và chạy lại, dữ liệu ngẫu nhiên (không nén được), trong PowerShell:

  ```powershell
  $b = New-Object byte[] 300MB; (New-Object Random).NextBytes($b)
  [IO.File]::WriteAllBytes("$PWD\demo-300MiB.bin", $b)
  ```

- [ ] Laptop có Edge hoặc Chrome bản mới (cần WebCodecs). `croc live` tự mở trang trong trình duyệt mặc định; nếu trình duyệt mặc định là Firefox, chạy với `--no-browser` rồi dán địa chỉ in ra vào Edge.
- [ ] Chạy thử bước livestream với **webcam thật** một lần, kể cả chat và đổi nguồn. Các lượt đo đã chạy với camera ảo trong Edge không giao diện, chưa với camera thật.
- [ ] Chạy thử trọn kịch bản một lần, trên đúng mạng sẽ dùng khi demo nếu được.
- [ ] Nếu có máy thứ hai: chép `croc-quic.exe` và `demo-env.ps1` sang. Máy đó không có khóa SSH, nên script sẽ hỏi mật khẩu relay; gõ tay.

### 15 phút trước

- Mở sẵn bốn cửa sổ:
  - **A**: PowerShell của bên gửi;
  - **B**: PowerShell của bên nhận (máy thứ hai, hoặc cửa sổ thứ hai trên cùng laptop);
  - **C**: Wireshark;
  - **D**: SSH vào máy EC2.
- Ở A và B: `cd` vào thư mục demo, rồi chạy `. .\demo-env.ps1`. Script in ra `CROC_PASS set (24 chars)`.
- Ở B: tạo sẵn thư mục nhận, vì `--out` báo lỗi `chdir nhan: The system cannot find the file specified` nếu thư mục chưa có:

  ```powershell
  New-Item -ItemType Directory -Force nhan | Out-Null
  ```

- Thử UDP từ mạng của phòng: gửi `demo-20MiB.bin` một lần. Nếu lỗi `no QUIC response from relay … over UDP`, mạng chặn UDP: chuyển sang hotspot điện thoại (mục 4).
- Tắt ứng dụng chiếm mạng (OneDrive, cập nhật Windows) để tốc độ ổn định.

## 2. Kịch bản

Mỗi bước có lệnh, điều thầy nhìn thấy, và câu nên nói.

### Bước 0: relay chỉ nghe UDP (30 giây, cửa sổ D)

```bash
systemctl status croc-quic --no-pager | head -5
sudo ss -lunp | grep 9009      # có một dòng UDP
sudo ss -ltnp | grep 9009      # không có dòng nào: không cổng TCP
```

> "Relay đang chạy như một dịch vụ trên máy AWS ở Sydney. Nó chỉ nghe một cổng UDP, không có cổng TCP nào. Bản croc gốc cần 5 cổng TCP."

### Bước 1: bật Wireshark (30 giây, cửa sổ C)

1. Chọn giao diện Wi-Fi rồi bấm Start.
2. Bộ lọc hiển thị: `ip.addr == <IP>`.
3. Wireshark chỉ tự nhận QUIC ở cổng 443. Với cổng 9009: *Analyze → Decode As…*, trường `UDP port`, giá trị `9009`, Current = `QUIC`.

### Bước 2: gửi và nhận (1 phút, A và B)

Ở A:

```powershell
.\croc-quic.exe --disable-clipboard send demo-20MiB.bin
```

croc in ra một mã, ví dụ `8412-ngoc-lan-xanh`. Đọc mã đó cho cửa sổ B.

Ở B:

```powershell
$env:CROC_SECRET = "8412-ngoc-lan-xanh"
.\croc-quic.exe --out .\nhan
```

Bấm `y` để nhận. Lần chạy thử ngày 15/12, tệp 20 MiB đi hết khoảng 4–5 giây; ngày 17/12 hết 10–21 giây. Thời gian phụ thuộc mạng lúc đó.

> "Hai máy xác thực nhau bằng mã này qua PAKE, giống croc gốc. Toàn bộ đi qua một kết nối QUIC mỗi bên, tới relay ở Sydney."

**Lưu ý:** bên gửi in dòng `On the other computer, run: croc --relay … --pass … --relay-cert-sha256 …`. Dòng này có **mật khẩu relay ở dạng rõ**, giống hệt croc gốc. Nếu màn hình đang chiếu, nên đổi mật khẩu relay sau buổi demo.

### Bước 3: Wireshark (1 phút, cửa sổ C)

Dừng bắt gói và chỉ cho thầy:

- Các gói đầu có header dài: `Initial`, rồi `Handshake`; sau đó là `Protected Payload` (1-RTT). Đó là bắt tay QUIC v1.
- Mở một gói `Initial` của client: *QUIC → CRYPTO → TLS ClientHello → Extension: application_layer_protocol_negotiation*. Giá trị là `croc-quic/1`. Wireshark tự giải mã được gói Initial, vì khóa của nó suy ra từ Connection ID. ClientHello của Go có khóa hậu lượng tử nên dài, trải trên hai gói Initial; Wireshark ghép lại.
- Đổi bộ lọc thành `ip.addr == <IP> && tcp`: **không có gói nào**.
- Gói `Initial` đầu tiên của client dài ít nhất 1200 byte (RFC 9000 §14.1). AC-2 đã kiểm điều này tự động.

> "Mọi thứ tới relay là UDP. Sau bắt tay, Wireshark chỉ thấy dữ liệu đã mã hóa. Bên trong còn một lớp mã hóa đầu-cuối của croc, nên ngay cả relay cũng không đọc được tệp."

### Bước 4: kiểm hash (20 giây, cửa sổ B)

```powershell
Get-FileHash .\demo-20MiB.bin, .\nhan\demo-20MiB.bin | Format-Table Hash, Path
```

Hai dòng hash phải giống nhau. Nếu B là máy khác, chạy `Get-FileHash` ở mỗi máy rồi so.

### Bước 5: ngắt rồi chạy lại (2 phút, A và B)

Dùng một mã tự đặt, để lần chạy lại dùng lại đúng mã đó. **Bốn ký tự đầu phải khác mọi mã đã dùng trong buổi**: croc lấy 4 ký tự đầu làm tên room ở relay (`src/codephrase/codephrase.go:304`). Một room cũ còn treo sẽ làm relay trả "room full", và client báo `relay admission rejected`.

Ở A:

```powershell
.\croc-quic.exe --disable-clipboard send --code 5093-demo-tiep-tuc demo-300MiB.bin
```

Ở B:

```powershell
$env:CROC_SECRET = "5093-demo-tiep-tuc"; .\croc-quic.exe --out .\nhan
```

1. Khi thanh tiến trình chạy khoảng 30–50%, bấm **Ctrl-C ở A**. B dừng theo; nếu B chưa dừng, Ctrl-C ở B.
2. Cho thầy xem tệp dở ở B: `(Get-Item .\nhan\demo-300MiB.bin).Length`.
3. Chạy lại **đúng hai lệnh trên**. B hỏi `Resume 'demo-300MiB.bin' (…%)? (y/N)`: **bấm `y` rồi Enter**. Bấm Enter không thôi thì croc bỏ qua tệp. Bên nhận báo các chunk đã có, bên gửi chỉ gửi phần còn thiếu, nên thanh tiến trình không bắt đầu từ 0.
4. Kiểm hash như bước 4.

Lần chạy thử ngày 15/12: tiến trình gửi bị diệt ở 34% (180/524 MB); chạy lại thì nhận đủ và SHA-256 khớp. Ngày 17/12, bản tối ưu: ngắt tệp 60 MiB ở 31%, chạy lại nội dung khớp. Trong lab, AC-6 đo kỹ hơn: lần chạy lại chỉ chuyển phần thiếu (`benchmark/results/acceptance/AC-6-lab/`).

> "Ngắt giữa chừng không làm mất phần đã nhận. Chạy lại cùng mã thì croc-quic so từng chunk và chỉ gửi phần thiếu."

### Bước 6 (nếu còn thời gian): UDP bị chặn thì báo rõ (30 giây, cửa sổ A)

Cổng 9011 không mở ở Security Group, nên giả lập được một mạng chặn UDP:

```powershell
$env:CROC_RELAY = "<IP>:9011"
.\croc-quic.exe --disable-clipboard send demo-20MiB.bin
$env:CROC_RELAY = "<IP>:9009"     # trả lại
```

Sau khoảng 5 giây, lệnh thoát với mã 1:

```text
no QUIC response from relay <IP>:9011 over UDP before the deadline (croc-quic does not fall back to TCP)
```

Lần chạy thử ngày 17/12 với bản cuối thoát sau 5,1 giây.

> "croc-quic không lén lùi về TCP. Khi UDP bị chặn, nó báo đúng nguyên nhân."

### Bước 7: livestream (2 phút, A và B)

Ở A (streamer):

```powershell
.\croc-quic.exe live --simulcast
```

1. Trình duyệt mở trang **Studio** tại `127.0.0.1`. Bấm **📷 Webcam + Mic** và cho phép dùng camera. Không có camera thì bấm **🧪 Cam ảo**: trang tự vẽ đồng hồ và phát tiếng bíp mỗi giây.
2. Ô **Mã mời** hiện mã dạng `từ1-từ2-từ3-từ4-từ5-từ6-<16 hex>`; cửa sổ A cũng in `Live. Invite code: …`. Bấm **📋 Copy**.

Ở B (viewer):

```powershell
.\croc-quic.exe live --code <mã mời>
```

3. Trình duyệt mở trang **Player** và hiện hình sau khoảng 1 giây. Bấm **🔊 Bật âm thanh**. Nếu A và B cùng một laptop, đeo tai nghe hoặc giữ Player tắt tiếng, kẻo mic thu lại tiếng loa.
4. Gõ một tin chat ở Player, tin hiện ở Studio.
5. Nếu còn thời gian, đổi nguồn ở Studio (Webcam ↔ Cam ảo): Player không bị ngắt.
6. Bấm **⏹ Kết thúc live** ở Studio: Player báo phiên đã kết thúc trong khoảng 1 giây.

Lượt chạy ngày 17/12 qua relay ở Sydney, dùng Edge không giao diện và cam ảo: 30 khung/s, hình hiện sau 171 ms kể từ lúc Studio đọc khung, không khung nào bị bỏ (`benchmark/results/livestream/ui-inet-20261217T011542Z/`). Với bản cuối, từ lúc trang Player mở tới khi thấy hình mất 0,8–1,0 giây (`ui-join-20261217/`); bản đầu mất 3,3–3,5 giây (`ui-inet-opt-20261217/`).

> "Cùng relay đó, cùng cổng UDP 9009, giờ làm SFU: streamer gửi lên một lần, relay chép bản mã tới từng người xem. Relay không có khóa, nên không xem được hình. Mã mời gồm 6 từ: hai từ để relay tìm phòng, bốn từ là mật khẩu PAKE để người xem nhận khóa từ streamer. Phần hex cuối ghim khóa công khai của streamer, nên relay không giả được streamer."

### Bước 8: quay lại slide

Mở slide kết quả, hoặc tệp `Bao-cao-cuoi-ky-LTM-nhom-BT1.pdf`.

## 3. Bố trí khi chỉ có một laptop

Hai cửa sổ PowerShell A và B trên cùng laptop vẫn đi qua relay ở Sydney, nên vẫn là truyền qua Internet thật. Cách này đã chạy thử ngày 15/12, hash khớp. Khi nói, ghi rõ: "bên nhận chạy trên cùng máy, nhưng dữ liệu vẫn đi qua relay ở AWS".

Livestream cũng chạy được trên một laptop: Studio và Player là hai tab, mỗi tab nối với một tiến trình `croc-quic.exe live` riêng, và cả hai đều đi qua Sydney (đã chạy ngày 17/12).

Cũng có thể đặt bên nhận ngay trên máy EC2, qua cửa sổ D. Trên Linux, croc chỉ nhận mã qua biến môi trường:

```bash
CROC_SECRET=<mã> CROC_RELAY=127.0.0.1:9009 CROC_RELAY_CERT_SHA256=<vân tay> \
  CROC_PASS="$(sudo cat /etc/croc-quic/pass)" ~/croc-build/croc-quic --yes --out /tmp/demo-rx
```

## 3b. Demo trong một mạng LAN, không cần AWS

Một laptop chạy luôn relay; các máy cùng Wi-Fi trỏ vào địa chỉ LAN của nó. Gửi tệp và livestream dùng y như mục 2, vẫn chỉ QUIC trên UDP 9009.

1. Ở máy A: `. .\relay-lan.ps1`. Script mở relay trong một cửa sổ riêng, trỏ cửa sổ hiện tại sang relay đó và in ra một dòng cho máy khác.
2. Dán dòng đó vào PowerShell ở máy B, rồi làm các bước 2–7.
3. Đóng cửa sổ relay để tắt. Quay lại Sydney bằng `. .\demo-env.ps1`.

Cần để ý:

- **Tường lửa Windows:** lần đầu phải bấm **Allow access**. Chưa bấm thì Windows chặn, máy khác báo `no QUIC response`. Script tự kiểm và in lệnh sửa.
- **Wi-Fi trường** thường cách ly các máy: dùng hotspot điện thoại.
- **Laptop có VPN:** nếu script chọn nhầm địa chỉ, thêm `-Ip <địa chỉ Wi-Fi>`.
- Chứng chỉ của relay này là tự ký và đổi mỗi lần bật, nên vân tay cũng đổi: dán lại dòng mới.
- Mật khẩu relay là `pass123`, mặc định của croc. Người cùng mạng có thể dùng nhờ relay, nhưng không đọc được tệp hay buổi phát: khóa của chúng sinh từ mã mời.

Chạy thử ngày 17/12 với mọi tiến trình trên một laptop, qua địa chỉ LAN của nó: 20 MiB hết 0,2–0,5 giây, hash khớp; livestream 30 khung/s với hai người xem (`ui-join-20261217/lan-1-new/`). Máy thứ hai thật chưa thử: cần thử một lần trước buổi demo.

> "Relay không gắn với AWS. Nó là một tệp chạy, đặt ở đâu cũng được, kể cả trên laptop này. croc gốc dò máy trong LAN bằng UDP quảng bá rồi nối TCP; nhóm bỏ đường đó vì đặc tả chỉ cho phép QUIC."

## 4. Khi có sự cố

| Sự cố | Dấu hiệu | Cách xử lý |
|---|---|---|
| Mạng trường chặn UDP | `no QUIC response … over UDP` ngay ở bước 2 | Phát hotspot từ điện thoại; nói luôn: "đây đúng là kịch bản AC-5" |
| `relay admission rejected` | bên nhận báo ngay sau `connecting...` | Room cũ còn treo. Dùng mã mới với 4 ký tự đầu khác |
| `bad password` | lỗi khi vào relay | `demo-env.ps1` chưa đọc được mật khẩu. Chạy lại script, hoặc gõ tay khi được hỏi |
| Máy EC2 tắt hoặc relay chết | không có phản hồi QUIC | `sudo systemctl restart croc-quic` ở D. Nếu không vào được máy: chuyển sang relay trên laptop bằng `. .\relay-lan.ps1` (mục 3b) |
| Truyền chậm vì mạng yếu | bước 5 quá lâu | Ngắt sớm hơn, khoảng 20%, hoặc dùng tệp nhỏ hơn |
| Studio báo không mã hóa được H.264 hoặc Opus | dòng trạng thái đỏ ở Studio | Mở trang bằng Edge hoặc Chrome bản mới (chạy `croc-quic.exe live --no-browser` rồi dán địa chỉ) |
| Bấm Webcam mà không có hình | Studio báo lỗi thiết bị | Ứng dụng khác đang giữ camera (Zoom, Teams). Đóng nó, hoặc bấm **🧪 Cam ảo** |
| Player báo `no such live room (code 4)` | ngay khi chạy lệnh ở B | Mã gõ sai, hoặc mã đã bị đổi (đã bấm 🔁 Đổi mã mời). Copy lại mã đang hiện ở Studio |
| Không kịp demo trực tiếp | | Chiếu video quay buổi chạy thử (nên quay sẵn bằng Win + G) |

## 5. Câu hỏi thầy có thể hỏi

- **Vì sao thiết lập phiên nhanh hơn?** TCP: mỗi kết nối dữ liệu bắt tay TCP rồi bắt tay lại với relay. QUIC gộp xác thực relay vào TLS 1.3 của một lần bắt tay, và stream dữ liệu vào room ngay. Bản đầu bớt đúng 2 RTT ở RTT 20–200 ms (report §5.1). Bản cuối gửi mật khẩu relay và tên room ngay trong khung đầu tiên, và làm song song những bước không phải chờ nhau: ở RTT 100 ms còn 215 ms, croc TCP là 576 ms (OPT4).
- **Tệp nhỏ nhanh hơn nhờ đâu?** croc xin từng tệp lớn hoặc từng gói tệp nhỏ, chờ báo, rồi mới gửi. Bản cuối gửi luôn tối đa 8 MiB đầu tiên ngay sau PAKE, và xin trước các phần kế tiếp. Tệp 64 KiB ở RTT 300 ms: croc TCP 2,9 s, bản đầu 2,5 s, bản cuối 0,8 s (OPT4). 200 tệp 4 KiB ở RTT 20 ms: 415 ms còn 152 ms (OPT6); croc gốc đã gom tệp nhỏ thành gói, nên phần nhanh thêm là nhờ không phải chờ giữa các gói.
- **Gửi trước khi người nhận đồng ý có an toàn không?** Dữ liệu chỉ đi sau khi PAKE xong, vẫn mã hóa đầu-cuối, và nằm trong bộ nhớ của bên nhận. Không byte nào xuống đĩa trước khi người nhận bấm `y`. Từ chối thì chỉ phí tối đa 8 MiB băng thông.
- **Mất gói thì sao?** Bản đầu chậm hơn croc TCP 62–133% khi mất gói từ 1%, vì bốn stream chung một cửa sổ tắc nghẽn, còn croc TCP có 4 kết nối với 4 cwnd riêng (E3, E5). Bản cuối sửa hai chỗ: một kết nối giả lập 4 luồng Reno, và không giảm tốc khi gói mất mà RTT không tăng, vì đó là gói hỏng trên đường chứ không phải tắc nghẽn. Đo lại (OPT5): từ 0,5% tới 5% bản cuối giữ 94 Mbit/s, nhanh hơn croc TCP 46–86%. Ở RTT 290 ms, mất gói 1%: croc TCP 56,5 s, bản cuối 3,0 s (OPT8).
- **Như vậy có phải là bỏ qua tắc nghẽn không?** Không bỏ qua hoàn toàn, nhưng nhường ít. Nó giảm tốc như Reno khi RTT cho thấy hàng đợi đang đầy, hoặc khi tỉ lệ mất quá 10%. Khi đi chung với luồng TCP khác thì cách nhận biết này bỏ sót nhiều lần nghẽn; số đo ở câu dưới. Lab bỏ gói ngẫu nhiên; mạng thật thường mất theo cụm, và nhóm chưa đo trường hợp đó.
- **Có lấn át người khác không?** Có, và đây là hạn chế lớn nhất của bản cuối. Khi tranh một đường 100 Mbit/s với 4 luồng TCP khác, nó chiếm 76–85%; croc TCP chiếm 38–39%, chia đều là 50% (OPT3). Phần lớn do giả lập 4 luồng; việc không giảm tốc khi mất gói ngẫu nhiên đẩy thêm. Nên dùng trên đường truyền của riêng mình. Hướng sửa: giảm số luồng giả lập khi thấy có luồng khác.
- **Sao không dùng BBR?** Nhóm đã cài và đo thử: BBR không nhanh hơn ở điểm nào mà cần nhiều mã hơn (`benchmark/results/explore/README.md`).
- **Vì sao phải vá quic-go?** quic-go v0.66.0 chỉ có Reno và không cho chỉnh tham số tắc nghẽn. Nhóm chép thư viện vào `third_party/quic-go` rồi thêm các cấu hình cần thiết; mọi chỗ sửa ghi ở `third_party/quic-go/CROC-QUIC-PATCH.md`.
- **Bỏ PAKE với relay có yếu đi không?** Không. PAKE đó của croc v11 dùng khóa cố định ghi sẵn trong mã. Ở croc-quic, TLS 1.3 đã kiểm chứng chỉ của relay trước khi gửi mật khẩu. PAKE giữa hai người dùng, là phần bảo vệ tệp, giữ nguyên.
- **Relay có đọc được tệp không?** Không. TLS của QUIC chỉ kéo tới relay; bên trong, croc mã hóa đầu-cuối bằng khóa từ PAKE giữa hai peer. Relay chỉ chép ciphertext.
- **Vì sao tắt 0-RTT?** Dữ liệu 0-RTT có thể bị phát lại (replay), mà lợi chỉ là 1 RTT cho client đã từng kết nối. Bản đầu đã bớt 2 RTT mà không cần 0-RTT.
- **Vì sao relay tốn CPU?** Relay kết thúc hai kết nối QUIC, nên phải giải mã từng gói rồi mã hóa lại; relay TCP chỉ chép byte. Relay chiếm 43% CPU của croc-quic ở bản đầu. Bản cuối nhận và gửi nhiều gói mỗi lần gọi kernel (GRO, GSO), nhưng vẫn phải mã hóa lại, nên CPU vẫn cao hơn croc TCP khoảng 3 lần ở 100 Mbit/s.
- **Số liệu có đáng tin không?** Phần lớn các ô có ít nhất 10 lượt đo, thứ tự xáo ngẫu nhiên; ô nào ít hơn (OPT3, OPT6, OPT8, bộ 200 tệp của E8) thì báo cáo ghi rõ số lượt. Có CI95 bootstrap. Chỉ gọi là khác biệt khi CI không chứa 0 và chênh ít nhất 5%. Dữ liệu thô nằm trong repo; bảng và biểu đồ sinh lại bằng hai lệnh. Các batch đo trên laptop bị loại vì đồng hồ WSL2 chạy nhanh 1,5–1,9%.
- **Có dùng được với croc gốc không?** Không. Đây là lựa chọn có chủ đích (F-10): croc-quic không nói TCP.
- **Nếu UDP bị chặn thì sao?** Lệnh thoát sau khoảng 5 giây và nêu rõ UDP (AC-5, bước 6). Không lùi về TCP, để không che giấu vấn đề.
- **Relay có xem được livestream không?** Không. Mỗi khung được ký Ed25519 và mã hóa AES-GCM bằng khóa chỉ streamer và người xem có, nhận qua PAKE. Relay chỉ đọc phần header rõ (track, keyframe, số thứ tự) để định tuyến. Test cho relay độc hại tìm nội dung rõ trong mọi gói: không thấy; relay sửa gói: viewer từ chối hết.
- **Vì sao mỗi khung video là một stream?** Một khung mất gói không chặn các khung sau (tránh nghẽn đầu hàng giữa các khung). Tiếng đi bằng DATAGRAM: gói tiếng trễ thì bỏ, không gửi lại.
- **Một relay chịu bao nhiêu người xem?** Trên máy 2 vCPU đã đo 200 viewer 720p (432 Mbit/s) với 65–71% một luồng CPU. 1.000 viewer mới là ngoại suy, khi đó băng thông ra thường hết trước CPU.
- **Streamer mất mạng thì sao?** Streamer bỏ kết nối sau 3 giây không nghe gì từ relay và nối lại phòng cũ; người xem không bị ngắt. Đo ở lab: đứt 5 giây hoặc 12 giây, hình trở lại không quá 1,3 giây sau khi có mạng (LS-AC5). Trước tối ưu, đứt 5 giây phải chờ tới 5,3 giây.
- **Người mạng yếu thì sao?** Streamer phát hai tầng 720p và 360p; relay tự hạ người đang rớt khung xuống 360p và thử nâng lại với thời gian chờ tăng gấp đôi. Đo với 600 kbit/s: xem 24 khung/s ở 360p, ba người mạng khỏe vẫn 30 khung/s.
