# Kịch bản demo croc-quic

Demo khoảng 6 phút, đặt sau slide "Demo trực tiếp". Thầy sẽ thấy năm điều:

1. relay trên máy AWS chỉ nghe một cổng UDP;
2. một tệp đi từ máy gửi qua relay tới máy nhận;
3. Wireshark chỉ thấy QUIC trên UDP, không có gói TCP nào tới relay;
4. ngắt giữa chừng rồi chạy lại, chỉ phần còn thiếu được gửi;
5. SHA-256 ở hai đầu khớp nhau.

Địa chỉ IP của relay, vân tay chứng chỉ và mật khẩu relay không ghi trong repo. Trên máy demo, `demo-env.ps1` đặt hai giá trị đầu và đọc mật khẩu qua SSH vào biến môi trường, không ghi ra tệp. Trong tài liệu này, `<IP>` là IP public của máy EC2 (vùng ap-southeast-2).

## 1. Chuẩn bị

### Một ngày trước

- [ ] Máy EC2 đang chạy. Kiểm bằng SSH: `systemctl is-active croc-quic` phải in `active`.
- [ ] Security Group của máy EC2 mở inbound UDP 9009.
- [ ] Cài Wireshark (kèm Npcap) trên laptop. Máy hiện chưa có.
- [ ] Thư mục demo trên laptop có:
  - `croc-quic.exe` (bản Windows, cùng build với relay);
  - `demo-env.ps1`;
  - `demo-20MiB.bin` (tệp ngẫu nhiên).
- [ ] Tạo tệp lớn cho phần ngắt và chạy lại, dữ liệu ngẫu nhiên (không nén được), trong PowerShell:

  ```powershell
  $b = New-Object byte[] 300MB; (New-Object Random).NextBytes($b)
  [IO.File]::WriteAllBytes("$PWD\demo-300MiB.bin", $b)
  ```

- [ ] Chạy thử trọn kịch bản một lần, trên đúng mạng sẽ dùng khi demo nếu được.
- [ ] Nếu có máy thứ hai: chép `croc-quic.exe` và `demo-env.ps1` sang. Máy đó không có khóa SSH, nên script sẽ hỏi mật khẩu relay; gõ tay.

### 15 phút trước

- Mở sẵn bốn cửa sổ:
  - **A**: PowerShell của bên gửi;
  - **B**: PowerShell của bên nhận (máy thứ hai, hoặc cửa sổ thứ hai trên cùng laptop);
  - **C**: Wireshark;
  - **D**: SSH vào máy EC2.
- Ở A và B: `cd` vào thư mục demo, rồi chạy `. .\demo-env.ps1`. Script in ra `CROC_PASS set (24 chars)`.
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

Bấm `y` để nhận. Lần chạy thử ngày 15/12, tệp 20 MiB đi hết khoảng 4–5 giây.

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

Dùng một mã tự đặt, để lần chạy lại dùng lại đúng mã đó. **Bốn ký tự đầu phải khác mọi mã đã dùng trong buổi**: croc lấy 4 ký tự đầu làm tên room ở relay (`src/codephrase/codephrase.go:246`). Một room cũ còn treo sẽ làm relay trả "room full", và client báo `relay admission rejected`.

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
3. Chạy lại **đúng hai lệnh trên**. Bên nhận báo các chunk đã có, bên gửi chỉ gửi phần còn thiếu, nên thanh tiến trình không bắt đầu từ 0.
4. Kiểm hash như bước 4.

Lần chạy thử ngày 15/12: tiến trình gửi bị diệt ở 34% (180/524 MB); chạy lại thì nhận đủ và SHA-256 khớp. Trong lab, AC-6 đo kỹ hơn: lần chạy lại chỉ chuyển phần thiếu (`benchmark/results/acceptance/AC-6-lab/`).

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

Lần chạy thử ngày 15/12 thoát sau 5,6 giây.

> "croc-quic không lén lùi về TCP. Khi UDP bị chặn, nó báo đúng nguyên nhân."

### Bước 7: quay lại slide

Mở slide kết quả, hoặc `docs/bao-cao/croc-quic-bao-cao.pdf`.

## 3. Bố trí khi chỉ có một laptop

Hai cửa sổ PowerShell A và B trên cùng laptop vẫn đi qua relay ở Sydney, nên vẫn là truyền qua Internet thật. Cách này đã chạy thử ngày 15/12, hash khớp. Khi nói, ghi rõ: "bên nhận chạy trên cùng máy, nhưng dữ liệu vẫn đi qua relay ở AWS".

Cũng có thể đặt bên nhận ngay trên máy EC2, qua cửa sổ D. Trên Linux, croc chỉ nhận mã qua biến môi trường:

```bash
CROC_SECRET=<mã> CROC_RELAY=127.0.0.1:9009 CROC_RELAY_CERT_SHA256=<vân tay> \
  CROC_PASS="$(sudo cat /etc/croc-quic/pass)" ~/croc-build/croc-quic --yes --out /tmp/demo-rx
```

## 4. Khi có sự cố

| Sự cố | Dấu hiệu | Cách xử lý |
|---|---|---|
| Mạng trường chặn UDP | `no QUIC response … over UDP` ngay ở bước 2 | Phát hotspot từ điện thoại; nói luôn: "đây đúng là kịch bản AC-5" |
| `relay admission rejected` | bên nhận báo ngay sau `connecting...` | Room cũ còn treo. Dùng mã mới với 4 ký tự đầu khác |
| `bad password` | lỗi khi vào relay | `demo-env.ps1` chưa đọc được mật khẩu. Chạy lại script, hoặc gõ tay khi được hỏi |
| Máy EC2 tắt hoặc relay chết | không có phản hồi QUIC | `sudo systemctl restart croc-quic` ở D. Nếu không vào được máy: chạy relay ngay trên laptop bằng `.\croc-quic.exe relay` (mật khẩu mặc định `pass123`), rồi ở A và B đặt `CROC_RELAY=127.0.0.1:9009`, `CROC_PASS=pass123` và `CROC_RELAY_CERT_SHA256` bằng vân tay relay in ra |
| Truyền chậm vì mạng yếu | bước 5 quá lâu | Ngắt sớm hơn, khoảng 20%, hoặc dùng tệp nhỏ hơn |
| Không kịp demo trực tiếp | | Chiếu video quay buổi chạy thử (nên quay sẵn bằng Win + G) |

## 5. Câu hỏi thầy có thể hỏi

- **Vì sao thiết lập phiên nhanh hơn?** TCP: mỗi kết nối dữ liệu bắt tay TCP rồi bắt tay lại với relay. QUIC gộp xác thực relay vào TLS 1.3 của một lần bắt tay, và stream dữ liệu vào room ngay. Đo được: bớt đúng 2 RTT ở RTT 20–200 ms (report §5.1).
- **Vì sao mất gói thì chậm hơn?** Bốn stream chung một cửa sổ tắc nghẽn. Mỗi lần mất gói, cả bốn cùng giảm tốc. croc TCP có 4 kết nối với 4 cwnd riêng. Tách thành 4 kết nối QUIC thì croc-quic lại nhanh hơn croc TCP 43% (E5). TCP còn dùng CUBIC, quic-go chỉ có Reno.
- **Relay có đọc được tệp không?** Không. TLS của QUIC chỉ kéo tới relay; bên trong, croc mã hóa đầu-cuối bằng khóa từ PAKE giữa hai peer. Relay chỉ chép ciphertext.
- **Vì sao tắt 0-RTT?** Dữ liệu 0-RTT có thể bị phát lại (replay), mà lợi chỉ là 1 RTT cho client đã từng kết nối. Bản đo đã bớt 2 RTT mà không cần 0-RTT.
- **Vì sao relay tốn CPU?** Relay kết thúc hai kết nối QUIC, nên phải giải mã từng gói rồi mã hóa lại; relay TCP chỉ chép byte. Relay chiếm 43% CPU của croc-quic. quic-go còn nhận từng gói một (không có GRO), nên syscall chiếm 33% CPU của receiver.
- **Số liệu có đáng tin không?** Mỗi ô có ít nhất 10 lượt đo, thứ tự xáo ngẫu nhiên. Có CI95 bootstrap. Chỉ gọi là khác biệt khi CI không chứa 0 và chênh ít nhất 5%. Dữ liệu thô nằm trong repo; bảng và biểu đồ sinh lại bằng hai lệnh. Các batch đo trên laptop bị loại vì đồng hồ WSL2 chạy nhanh 1,5–1,9%.
- **Có dùng được với croc gốc không?** Không. Đây là lựa chọn có chủ đích (F-10): croc-quic không nói TCP.
- **Nếu UDP bị chặn thì sao?** Lệnh thoát sau khoảng 5 giây và nêu rõ UDP (AC-5, bước 6). Không lùi về TCP, để không che giấu vấn đề.
