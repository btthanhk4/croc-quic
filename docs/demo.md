# Kịch bản demo croc-quic: mọi chức năng của bản cuối

Kịch bản có 21 cảnh, chia thành 4 màn, phủ mọi chức năng của bản cuối (sau tối ưu). Chạy đủ mất khoảng 18 phút. Nếu thầy chỉ cho 8–9 phút thì dùng bản rút gọn ở mục 3.

Mỗi cảnh ghi bốn thứ: **làm** gì, **thầy thấy** gì, **nói** gì, và bản cuối **đo được** bao nhiêu. Số đo lấy từ lượt diễn tập rạng sáng 18/12 trên đúng bản nộp, chạy qua relay ở Sydney với RTT khoảng 190 ms (`benchmark/results/demo-rehearsal-20261218/`).

| Màn | Cảnh | Chức năng | Thời gian |
|---|---|---|---|
| 1. Truyền tệp | 1 | Relay chỉ mở một cổng UDP | 0:30 |
| | 2 | Gửi một tệp, kiểm SHA-256 | 1:30 |
| | 3 | Trên dây chỉ có QUIC | 1:00 |
| | 4 | Gửi cả thư mục, gửi nhiều tệp | 0:45 |
| | 5 | Gửi một đoạn văn bản | 0:20 |
| | 6 | Ngắt giữa chừng rồi chạy tiếp | 2:00 |
| 2. Khi có chuyện | 7 | Người nhận từ chối | 0:20 |
| | 8 | Gõ sai mã | 0:30 |
| | 9 | Hai bên so hai từ xác nhận | 0:30 |
| | 10 | Mạng chặn UDP | 0:20 |
| | 11 | Relay giả, sai mật khẩu relay | 0:40 |
| | 12 | Giới hạn tốc độ gửi | 0:25 |
| 3. Livestream | 13 | Bắt đầu phát, lấy mã mời | 0:45 |
| | 14 | Vào xem, bật tiếng | 0:45 |
| | 15 | Chat và cảm xúc hai chiều | 0:30 |
| | 16 | Chọn chất lượng, bật tắt simulcast | 0:45 |
| | 17 | Đổi nguồn phát, tắt mic | 1:15 |
| | 18 | Người phát mất mạng rồi có lại | 0:45 |
| | 19 | Đổi mã mời, người thứ hai vào xem | 1:00 |
| | 20 | Mời người xem ra, kết thúc buổi phát | 0:30 |
| 4. Không cần AWS | 21 | Relay trên laptop, trong một mạng LAN | 2:00 |

Địa chỉ IP, vân tay chứng chỉ và mật khẩu của relay không ghi trong repo. `demo-env.ps1` trên máy demo đặt hai giá trị đầu và đọc mật khẩu qua SSH vào biến môi trường, không ghi ra tệp.

## 1. Chuẩn bị

### Một ngày trước

- [ ] Máy EC2 đang chạy: qua SSH, `systemctl is-active croc-quic` in `active`. Security Group mở inbound UDP 9009.
- [ ] Thư mục `Demo` có đủ:
  - `croc-quic.exe`: bản cuối, commit `f714d89c`, SHA-256 bắt đầu bằng `aed03d2fd6a0734d`. Relay ở Sydney chạy cùng bản này;
  - `demo-env.ps1` (relay Sydney), `relay-lan.ps1` (relay trên laptop), `ngat-mang.ps1` (ngắt mạng của người phát ở cảnh 18);
  - `demo-20MiB.bin`, thư mục `tai-lieu-mau`, `video-mau.mp4`.
- [ ] Tạo hai tệp ngẫu nhiên (không nén được) cho cảnh 6 và cảnh 12:

  ```powershell
  $r = New-Object Random
  $b = New-Object byte[] 100MB; $r.NextBytes($b); [IO.File]::WriteAllBytes("$PWD\demo-100MiB.bin", $b)
  $b = New-Object byte[] 2MB;   $r.NextBytes($b); [IO.File]::WriteAllBytes("$PWD\demo-2MiB.bin", $b)
  ```

- [ ] Laptop có Edge hoặc Chrome bản mới. Nếu trình duyệt mặc định là Firefox, chạy `croc live` với `--no-browser` rồi dán địa chỉ in ra vào Edge.
- [ ] Chạy thử livestream với **webcam thật** và **chia sẻ màn hình thật**. Các lượt diễn tập dùng webcam giả và màn hình giả của trình duyệt.
- [ ] Chạy `. .\relay-lan.ps1` một lần và bấm **Allow access** khi Windows hỏi, để cảnh 21 không bị tường lửa chặn.
- [ ] Cài Wireshark kèm Npcap nếu muốn bắt gói ở cảnh 3. Laptop hiện chưa có; không cài vẫn làm được cảnh đó.
- [ ] Chạy trọn kịch bản một lần trên đúng mạng sẽ dùng, và quay màn hình (Win + G) để dự phòng.
- [ ] Nếu có máy thứ hai: chép cả thư mục `Demo` sang. Máy đó không có khóa SSH nên `demo-env.ps1` sẽ hỏi mật khẩu relay; gõ tay.

### Mười lăm phút trước

- Mở bốn cửa sổ, xếp sao cho A và B nằm cạnh nhau:
  - **A**: PowerShell của người gửi và người phát;
  - **B**: PowerShell của người nhận và người xem;
  - **C**: PowerShell hoặc Wireshark, để soi kết nối;
  - **D**: SSH vào máy EC2.
- Ở A và B: `cd` vào thư mục `Demo`, chạy `. .\demo-env.ps1`. Script in `CROC_PASS set (24 chars)`.
- Ở B: tạo thư mục nhận. Thiếu nó, lệnh nhận báo `chdir nhan: The system cannot find the file specified`.

  ```powershell
  New-Item -ItemType Directory -Force nhan | Out-Null
  ```

- Gửi thử `demo-20MiB.bin` một lần, rồi xóa tệp nhận: `Remove-Item .\nhan\*`. Tệp giống hệt còn nằm đó thì croc bỏ qua, không gửi lại. Nếu báo `no QUIC response … over UDP` thì mạng chặn UDP: chuyển sang hotspot điện thoại, hoặc dùng relay trên laptop (cảnh 21) cho cả buổi.
- Tắt OneDrive và cập nhật Windows.

**Lưu ý khi chiếu màn hình:** lúc gửi, croc in dòng `On the other computer, run: croc --relay … --pass …`. Dòng này chứa mật khẩu relay ở dạng rõ, giống croc gốc. Nên đổi mật khẩu relay sau buổi demo.

**Quy tắc đặt mã:** 4 ký tự đầu của mã là tên phòng ở relay, nên mỗi lượt gửi dùng 4 số khác nhau. Các lệnh dưới đây đã đặt sẵn.

## 2. Kịch bản đầy đủ

### Màn 1. Truyền tệp (6 phút)

#### Cảnh 1. Relay chỉ mở một cổng UDP (0:30, cửa sổ D)

**Làm:**

```bash
systemctl is-active croc-quic
sudo ss -lunp | grep 9009      # có một dòng UDP
sudo ss -ltnp | grep 9009      # không có dòng nào
```

**Thầy thấy:** dịch vụ `active`, một socket UDP, không có cổng TCP.

**Nói:** "Đây là relay trên máy AWS ở Sydney. Nó chỉ mở một cổng UDP. Bản croc gốc cần năm cổng TCP."

#### Cảnh 2. Gửi một tệp, kiểm SHA-256 (1:30, A và B)

**Làm:** ở A:

```powershell
.\croc-quic.exe --disable-clipboard send --code 1001-mot-tep demo-20MiB.bin
```

Ở B, bấm `y` khi được hỏi:

```powershell
$env:CROC_SECRET = "1001-mot-tep"; .\croc-quic.exe --out .\nhan
Get-FileHash .\demo-20MiB.bin, .\nhan\demo-20MiB.bin | Format-Table Hash, Path
```

**Thầy thấy:** thanh tiến trình chạy ở hai bên, rồi hai dòng hash giống hệt nhau.

**Nói:** "Hai máy xác thực nhau bằng mã này qua PAKE, như croc gốc. Cả phiên chỉ dùng một kết nối QUIC ở mỗi bên. Bản tối ưu gửi luôn phần đầu của tệp ngay sau khi xác thực, không chờ thêm vòng nào."

**Đo được:** 14–16 giây cho 20 MiB, hash khớp cả ba lượt. Tốc độ do đường truyền quyết định, và ở đây hai bên chung một laptop nên tệp đi lên Sydney rồi quay về trên cùng một đường mạng. Ngày 15/12, khi máy nhận đặt cạnh relay, 20 MiB hết khoảng 4,5 giây.

#### Cảnh 3. Trên dây chỉ có QUIC (1:00, cửa sổ C)

**Làm, cách không cần cài gì:** gửi lại tệp đó (phải xóa bản đã nhận trước, nếu không croc bỏ qua):

```powershell
.\croc-quic.exe --disable-clipboard send --code 1002-soi-goi demo-20MiB.bin
Remove-Item .\nhan\demo-20MiB.bin; $env:CROC_SECRET = "1002-soi-goi"; .\croc-quic.exe --yes --out .\nhan
```

Trong lúc tệp đang đi, ở C:

```powershell
$p = (Get-Process croc-quic).Id
Get-NetTCPConnection -OwningProcess $p -ErrorAction SilentlyContinue
Get-NetUDPEndpoint -OwningProcess $p | Format-Table LocalPort, OwningProcess
```

**Thầy thấy:** lệnh thứ hai không in gì, tức không có kết nối TCP nào. Lệnh thứ ba in hai dòng: mỗi tiến trình đúng một socket UDP.

**Làm, nếu có Wireshark:** chọn giao diện Wi-Fi, bấm Start, gửi lại tệp, rồi:

1. Bộ lọc `ip.addr == <IP relay>`; *Analyze → Decode As…*, `UDP port` = `9009`, Current = `QUIC`.
2. Mở một gói `Initial`: *TLS ClientHello → ALPN* là `croc-quic/1`. Sau bắt tay chỉ còn `Protected Payload`.
3. Đổi bộ lọc thành `ip.addr == <IP relay> && tcp`: không có gói nào.

**Nói:** "Mọi thứ tới relay là QUIC trên UDP. Bên trong còn một lớp mã hóa đầu-cuối, nên chính relay cũng không đọc được tệp."

**Đo được:** 2 tiến trình, 0 kết nối TCP, 2 socket UDP. AC-2 kiểm bằng bắt gói trong lab: 0 gói TCP.

#### Cảnh 4. Gửi cả thư mục, gửi nhiều tệp (0:45, A và B)

**Làm:** ở A rồi B, gửi thư mục:

```powershell
.\croc-quic.exe --disable-clipboard send --code 1003-thu-muc .\tai-lieu-mau
$env:CROC_SECRET = "1003-thu-muc"; .\croc-quic.exe --yes --out .\nhan
```

Gửi nhiều tệp trong một lệnh:

```powershell
.\croc-quic.exe --disable-clipboard send --code 1004-nhieu-tep .\video-mau.mp4 .\relay-lan.ps1 .\ngat-mang.ps1
$env:CROC_SECRET = "1004-nhieu-tep"; .\croc-quic.exe --yes --out .\nhan
```

**Thầy thấy:** `Get-ChildItem -Recurse .\nhan` có đủ tệp và thư mục con.

**Nói:** "Bản cuối xin trước các tệp kế tiếp nên không phải chờ giữa các tệp. Trong lab, 200 tệp nhỏ xong sau 0,15 giây, croc TCP cần 0,42 giây."

**Đo được:** thư mục 3 tệp 1,2 giây, ba tệp rời 1,1 giây. Thêm `--zip` để gửi thư mục thành một tệp nén (1,2 giây), `--exclude png` để bỏ tệp ảnh (1,2 giây).

#### Cảnh 5. Gửi một đoạn văn bản (0:20, A và B)

**Làm:**

```powershell
.\croc-quic.exe --disable-clipboard send --code 1005-van-ban --text "Xin chao thay tu croc-quic"
$env:CROC_SECRET = "1005-van-ban"; .\croc-quic.exe --yes
```

**Thầy thấy:** đoạn chữ hiện ngay trong cửa sổ B, không tạo tệp.

**Nói:** "Với dữ liệu nhỏ, thời gian gần như chỉ còn là số vòng chờ. Bản cuối bớt được phần lớn các vòng đó."

**Đo được:** 1,1 giây, khoảng sáu lần RTT.

#### Cảnh 6. Ngắt giữa chừng rồi chạy tiếp (2:00, A và B)

**Làm:**

```powershell
.\croc-quic.exe --disable-clipboard send --code 1006-chay-tiep demo-100MiB.bin
$env:CROC_SECRET = "1006-chay-tiep"; .\croc-quic.exe --out .\nhan
```

1. Khi thanh tiến trình tới khoảng 30–40%, bấm **Ctrl-C ở A**. B dừng theo ngay.
2. Chạy lại **đúng hai lệnh trên**. B hỏi `Resume 'demo-100MiB.bin' (…%)? (y/N)`: **gõ `y` rồi Enter**. Enter không thôi thì croc bỏ qua tệp.
3. Kiểm hash như cảnh 2.

**Thầy thấy:** lần chạy lại bắt đầu từ phần trăm cũ, không từ 0; hash cuối cùng khớp.

**Nói:** "Ngắt không làm mất phần đã nhận. Hai bên so từng khối và chỉ gửi phần còn thiếu."

**Đo được:** tệp 60 MiB ngắt ở 35%, cả hai bên dừng sau 0,2 giây, chạy tiếp từ 36% và xong sau 24 giây. AC-6 trong lab: tệp 5 GiB khớp SHA-256, và lần chạy lại chỉ chuyển 1,07 lần phần còn thiếu.

### Màn 2. Khi có chuyện (3 phút)

Màn này cho thấy croc-quic dừng sạch và báo đúng nguyên nhân. Mỗi cảnh chỉ một hai lệnh.

#### Cảnh 7. Người nhận từ chối (0:20, A và B)

**Làm:** ở B gõ `n` khi được hỏi.

```powershell
.\croc-quic.exe --disable-clipboard send --code 1007-tu-choi demo-20MiB.bin
Remove-Item .\nhan\demo-20MiB.bin; $env:CROC_SECRET = "1007-tu-choi"; .\croc-quic.exe --out .\nhan
```

**Thầy thấy:** A in `peer error: refusing files`, B in `refused files`, và `nhan` không có tệp `demo-20MiB.bin`.

**Nói:** "Phần đầu của tệp có thể đã tới máy nhận, nhưng chỉ nằm trong bộ nhớ. Chưa đồng ý thì không có byte nào xuống đĩa."

**Đo được:** hai bên thoát mã 1, 0 tệp được ghi.

#### Cảnh 8. Gõ sai mã (0:30, A và B)

**Làm:** giữ đúng 4 số đầu để cùng vào một phòng, sai phần còn lại:

```powershell
.\croc-quic.exe --disable-clipboard send --code 1008-ma-dung demo-20MiB.bin
$env:CROC_SECRET = "1008-ma-sai"; .\croc-quic.exe --yes --out .\nhan
```

**Thầy thấy:** A in `password mismatch`, B in `the peer ended the transfer (authentication failed)`.

**Nói:** "Biết tên phòng vẫn chưa đủ. PAKE chỉ cho đoán một lần mỗi lượt, đoán sai thì cả hai bên dừng."

**Đo được:** dừng sau 1,0 giây, không tệp nào được ghi.

#### Cảnh 9. Hai bên so hai từ xác nhận (0:30, A và B)

**Làm:** thêm `--confirm` ở cả hai bên:

```powershell
.\croc-quic.exe --confirm --disable-clipboard send --code 1009-so-tu .\tai-lieu-mau\ghi-chu.txt
$env:CROC_SECRET = "1009-so-tu"; .\croc-quic.exe --confirm --yes --out .\nhan
```

**Thầy thấy:** hai cửa sổ hiện cùng hai từ, ví dụ `Verification words: crusade unify`. Gõ `y` ở cả hai bên thì tệp mới đi.

**Nói:** "Nếu ai đó đứng giữa, hai từ này sẽ khác nhau. Đọc cho nhau qua điện thoại là phát hiện được."

**Đo được:** trước khi xác nhận, bên nhận chưa có tệp nào; sau khi cả hai gõ `y`, cả hai thoát mã 0.

#### Cảnh 10. Mạng chặn UDP (0:20, cửa sổ A)

**Làm:** cổng 9011 không mở trên AWS, nên giống một mạng chặn UDP:

```powershell
$v = $env:CROC_RELAY; $env:CROC_RELAY = $v -replace ':9009$', ':9011'
.\croc-quic.exe --disable-clipboard send demo-20MiB.bin
$env:CROC_RELAY = $v
```

**Thầy thấy:** sau khoảng 5 giây: `no QUIC response from relay … over UDP … croc-quic does not fall back to TCP`.

**Nói:** "Đề bài yêu cầu chỉ dùng QUIC. Khi UDP bị chặn, chương trình nói đúng nguyên nhân chứ không lén quay về TCP."

**Đo được:** thoát mã 1 sau 5,0 giây.

#### Cảnh 11. Relay giả, sai mật khẩu relay (0:40, cửa sổ A)

**Làm:** giả làm trường hợp chứng chỉ của relay không khớp vân tay đã ghim:

```powershell
$v = $env:CROC_RELAY_CERT_SHA256; $env:CROC_RELAY_CERT_SHA256 = "AB" * 32
.\croc-quic.exe --disable-clipboard send demo-20MiB.bin
$env:CROC_RELAY_CERT_SHA256 = $v
```

Rồi thử sai mật khẩu relay:

```powershell
$v = $env:CROC_PASS; $env:CROC_PASS = "sai-mat-khau"
.\croc-quic.exe --disable-clipboard send demo-20MiB.bin
$env:CROC_PASS = $v
```

**Thầy thấy:** lần đầu `QUIC handshake with relay … failed (TLS certificate …)`; lần sau `bad password`.

**Nói:** "Chứng chỉ được kiểm trước khi gửi mật khẩu. Relay giả không lấy được mật khẩu, cũng không biết tên phòng."

**Đo được:** 0,2 giây và 0,4 giây, đều thoát mã 1.

#### Cảnh 12. Giới hạn tốc độ gửi (0:25, A và B)

**Làm:**

```powershell
.\croc-quic.exe --throttleUpload 500k --disable-clipboard send --code 1012-gioi-han demo-2MiB.bin
$env:CROC_SECRET = "1012-gioi-han"; .\croc-quic.exe --yes --out .\nhan
```

**Thầy thấy:** tệp 2 MiB đi chậm lại theo giới hạn.

**Nói:** "Bản cuối giành nhiều băng thông khi đi chung đường với luồng khác. Trên mạng dùng chung thì đặt giới hạn như thế này."

**Đo được:** 2 MiB hết 4,3 giây, khoảng 481 KB/s.

### Màn 3. Livestream (6 phút)

Trên một laptop, đặt trang Studio và trang Player ở hai cửa sổ trình duyệt riêng, cạnh nhau. Đeo tai nghe hoặc tắt tiếng Player để mic không thu lại tiếng loa.

#### Cảnh 13. Bắt đầu phát, lấy mã mời (0:45, cửa sổ A)

**Làm:** dòng đầu mở một cửa sổ nhỏ để cảnh 18 ngắt mạng được; không làm cảnh 18 thì bỏ dòng này.

```powershell
. .\ngat-mang.ps1
.\croc-quic.exe live --simulcast
```

Trình duyệt mở trang **Studio**. Bấm **📷 Webcam + Mic** và cho phép dùng camera. Không có camera thì bấm **🧪 Cam ảo**: trang tự vẽ đồng hồ và phát tiếng bíp mỗi giây. Bấm **📋 Copy** để lấy mã mời.

**Thầy thấy:** hình xem trước, trạng thái *Đang phát từ: …*, mã mời gồm 6 từ và 16 ký tự hex.

**Nói:** "Vẫn relay đó, vẫn cổng UDP 9009, giờ làm SFU: người phát gửi lên một lần, relay chép tới từng người xem. Phần hex cuối mã ghim khóa của người phát, nên relay không giả được."

#### Cảnh 14. Vào xem, bật tiếng (0:45, cửa sổ B)

**Làm:**

```powershell
.\croc-quic.exe live --code <mã mời>
```

Khi trang **Player** mở ra, đếm tới lúc có hình. Bấm **🔊 Bật âm thanh**, rồi **⛶ Toàn màn hình** nếu muốn.

**Thầy thấy:** *Đã vào phòng: người xem #1 · khóa streamer khớp mã mời*, và hình hiện sau khoảng 1 giây.

**Nói:** "Trước tối ưu phải chờ hơn 3 giây mới có hình. Giờ người xem xin khóa và xin hình trong cùng một lượt, còn trang có sẵn một khung để khởi động bộ giải mã."

**Đo được:** 30–31 khung/s. Từ lúc mở trang tới khi có hình 0,8–1,0 giây qua Sydney, bản đầu 3,3–3,5 giây.

#### Cảnh 15. Chat và cảm xúc hai chiều (0:30)

**Làm:** gõ một tin ở Player, rồi một tin ở Studio. Bấm một biểu tượng cảm xúc ở mỗi bên.

**Thầy thấy:** tin hiện ở cả hai trang, kèm số của người xem; biểu tượng bay lên trên hình.

**Nói:** "Tin nhắn được ký và mã hóa. Relay không đọc được, cũng không giả được người gửi."

**Đo được:** tới Studio sau 0,3 giây, tới Player sau 0,3 giây.

#### Cảnh 16. Chọn chất lượng, bật tắt simulcast (0:45)

**Làm:** ở Player chọn **360p**, rồi **720p**, rồi **Auto**. Ở Studio bỏ dấu ô **Simulcast**, đợi vài giây rồi bật lại.

**Thầy thấy:** hình mờ đi rồi nét lại; bảng **Người xem** ở Studio ghi tầng của từng người. Lúc tắt simulcast, người xem vẫn xem bình thường.

**Nói:** "Người phát gửi hai tầng. Relay chọn tầng cho từng người, nên một người mạng yếu không kéo cả phòng xuống."

**Đo được:** sang 360p sau 2,1 giây, về 720p sau 0,9 giây. Lab với mạng 600 kbit/s: người xem yếu tự xuống 360p và xem 24 khung/s, ba người còn lại vẫn 30.

#### Cảnh 17. Đổi nguồn phát, tắt mic (1:15, trang Studio)

**Làm:** lần lượt bấm **🎞️ File video** (chọn `video-mau.mp4`), **🖥️ Màn hình** (chọn một cửa sổ), rồi quay lại **📷 Webcam** hoặc **🧪 Cam ảo**. Bấm **🎙️ Tắt mic** rồi bật lại.

**Thầy thấy:** Player chuyển sang nguồn mới mà không phải vào lại. Bấm Màn hình rồi Cancel thì Studio giữ nguồn cũ và báo *Không mở được nguồn*.

**Nói:** "Nguồn đổi nhưng phiên không đổi: cùng khóa, cùng kết nối, chỉ thêm một keyframe."

**Đo được:** file video 31 khung/s, màn hình 20 và webcam 19–21 (cả hai là nguồn giả của trình duyệt, phát khoảng 20 khung/s), Cam ảo 28–30.

#### Cảnh 18. Người phát mất mạng rồi có lại (0:45)

**Làm:** ở cửa sổ nhỏ do `ngat-mang.ps1` mở, bấm **Enter**. Cửa sổ ghi `CUT`, 5 giây sau ghi `back`.

Có hai laptop thì làm thật hơn: tắt Wi-Fi của máy phát khoảng 5 giây rồi bật lại. Cách này chưa tập.

**Thầy thấy:** Player đứng hình, rồi tự chạy tiếp. Không ai phải vào lại.

**Nói:** "Người phát không nghe gì từ relay trong 3 giây thì bỏ kết nối và quay số lại vào phòng cũ. Người xem vẫn giữ kết nối của mình."

**Đo được:** ngắt 5 giây thì hình trở lại sau 1,7–2,3 giây, ngắt 12 giây thì sau 2,9–7,2 giây, qua Sydney, bốn lượt mỗi ca (ngắt 12 giây: ba lượt khoảng 3 giây, một lượt 7,2). Trong lab, RTT 20 ms: không quá 1,3 giây; bản đầu tới 5,3 giây.

#### Cảnh 19. Đổi mã mời, người thứ hai vào xem (1:00)

**Làm:** ở Studio bấm **🔁 Đổi mã mời**. Mở thêm một cửa sổ PowerShell, chạy `. .\demo-env.ps1`, rồi thử mã cũ, sau đó mã mới:

```powershell
.\croc-quic.exe live --code <mã cũ>      # Ctrl-C sau khi trang báo no such live room
.\croc-quic.exe live --code <mã mới>
```

**Thầy thấy:** mã cũ báo `no such live room (code 4)`; mã mới vào được; người đang xem không bị gián đoạn.

**Nói:** "Lộ mã thì đổi mã. Người đang xem giữ nguyên, người lạ cầm mã cũ không vào được."

**Đo được:** người đang xem giữ 29–31 khung/s, 0 gói bị từ chối sau khi đổi khóa.

#### Cảnh 20. Mời người xem ra, kết thúc buổi phát (0:30, trang Studio)

**Làm:** trong bảng **Người xem**, bấm **Kick** ở dòng người xem thứ nhất. Sau đó bấm **⏹ Kết thúc live**.

**Thầy thấy:** Player thứ nhất báo *Buổi live đã kết thúc: kicked by the streamer*, Player thứ hai vẫn chạy. Khi kết thúc, mọi Player báo *Buổi live đã kết thúc* và tiến trình ở A thoát.

**Nói:** "Mời ai ra thì phòng đổi khóa luôn, người đó không giải mã được phần sau."

**Đo được:** kick có tác dụng sau 0,3 giây, kết thúc sau 0,5 giây.

### Màn 4. Không cần AWS (2 phút)

#### Cảnh 21. Relay trên laptop, trong một mạng LAN

**Làm:** ở A:

```powershell
. .\relay-lan.ps1
```

Một cửa sổ mới chạy relay. Script in ra một dòng màu xanh: dán dòng đó vào B (hoặc PowerShell của máy khác cùng Wi-Fi). Rồi gửi lại tệp và phát lại một buổi ngắn:

```powershell
.\croc-quic.exe --disable-clipboard send --code 1021-trong-lan demo-20MiB.bin
Remove-Item .\nhan\demo-20MiB.bin; $env:CROC_SECRET = "1021-trong-lan"; .\croc-quic.exe --yes --out .\nhan
```

Đóng cửa sổ relay để tắt. Quay lại Sydney bằng `. .\demo-env.ps1`.

**Thầy thấy:** cùng tệp 20 MiB, giờ xong gần như tức thì.

**Nói:** "Relay chỉ là một tệp chạy, đặt đâu cũng được. Không có Internet vẫn gửi tệp và livestream được, vẫn chỉ QUIC. croc gốc dò máy trong LAN rồi nối TCP; nhóm bỏ đường đó vì đề bài chỉ cho phép QUIC."

**Đo được, mọi tiến trình trên một laptop:** 20 MiB hết 0,4 giây, thư mục 0,05 giây, livestream 30 khung/s với hai người xem. **Chưa thử với máy thứ hai thật.**

## 3. Bản rút gọn (8–9 phút)

Giữ các cảnh 1, 2, 3, 6, 10, 13, 14, 15, 18 và 20. Bỏ dòng hash ở cảnh 6 nếu thiếu giờ. Nếu mạng ở lớp chặn UDP, bắt đầu bằng cảnh 21 và chạy các cảnh còn lại qua relay trên laptop; cảnh 1 và 10 khi đó chỉ kể, không làm.

Sau demo, mở slide "Kết luận".

## 4. Demo trên một laptop

A và B là hai cửa sổ trên cùng laptop. Dữ liệu vẫn đi từ laptop tới relay ở Sydney rồi quay về, nên vẫn là truyền qua Internet thật. Nên nói rõ: "bên nhận chạy trên cùng máy, nhưng dữ liệu đi qua relay ở AWS". Với livestream, Studio và Player là hai cửa sổ trình duyệt, mỗi cửa sổ nối với một tiến trình `croc-quic.exe` riêng.

Đừng thu nhỏ cửa sổ Studio. Trình duyệt hãm trang bị ẩn: với webcam hoặc màn hình thì ít ảnh hưởng, với Cam ảo có thể chỉ còn 1 khung/s.

## 5. Khi có sự cố

| Dấu hiệu | Cách xử lý |
|---|---|
| `no QUIC response … over UDP` ngay ở cảnh 2 | Mạng chặn UDP. Dùng hotspot điện thoại, hoặc relay trên laptop (cảnh 21). Nói luôn: "đây đúng là tình huống của cảnh 10" |
| `relay admission rejected` | Phòng cũ còn treo. Đổi 4 số đầu của mã |
| `bad password` | `demo-env.ps1` chưa đọc được mật khẩu. Chạy lại, hoặc gõ tay khi được hỏi |
| Bên nhận chờ mãi ở `waiting for sender...` | Bên gửi chưa chạy hoặc mã khác nhau 4 số đầu. Ctrl-C rồi gõ lại |
| Máy EC2 tắt, relay không phản hồi | Ở D: `sudo systemctl restart croc-quic`. Không vào được máy: chuyển sang `. .\relay-lan.ps1` |
| PowerShell báo `running scripts is disabled` | `Set-ExecutionPolicy -Scope Process Bypass`, rồi chạy lại script |
| Bên nhận xong ngay mà không thấy thanh tiến trình | Tệp giống hệt đã có trong `nhan`. Xóa nó rồi gửi lại |
| Thanh tiến trình đứng im giữa chừng | Lỡ bấm chuột vào cửa sổ PowerShell: Windows tạm dừng output, lượt gửi đứng theo. Bấm `Esc` ở cửa sổ đó |
| Truyền chậm | Ngắt sớm hơn ở cảnh 6, khoảng 20% |
| Studio báo không mã hóa được H.264 hoặc Opus | Mở trang bằng Edge hoặc Chrome: `croc-quic.exe live --no-browser` rồi dán địa chỉ in ra |
| Bấm Webcam mà không có hình | Zoom hoặc Teams đang giữ camera. Đóng chúng, hoặc bấm **🧪 Cam ảo** |
| *Nguồn phát đã dừng: chọn một nguồn để phát tiếp* | Vừa bấm Stop sharing trên thanh của trình duyệt. Bấm lại một nút nguồn |
| Player báo `no such live room (code 4)` | Mã sai hoặc đã đổi. Copy lại mã đang hiện ở Studio |
| Hình giật, khoảng 1 khung/s | Cửa sổ Studio bị thu nhỏ. Mở nó lên |
| Cảnh 21: máy B báo `no QUIC response` | Tường lửa máy A còn chặn (script in sẵn lệnh sửa), hoặc Wi-Fi cách ly các máy: dùng hotspot. Laptop có VPN thì thêm `-Ip <IP trong Wi-Fi>` |
| Không kịp demo trực tiếp | Chiếu video đã quay |

## 6. Câu hỏi thầy có thể hỏi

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
- **Nếu UDP bị chặn thì sao?** Lệnh thoát sau khoảng 5 giây và nêu rõ UDP (AC-5, cảnh 10). Không lùi về TCP, để không che giấu vấn đề.
- **Relay có xem được livestream không?** Không. Mỗi khung được ký Ed25519 và mã hóa AES-GCM bằng khóa chỉ streamer và người xem có, nhận qua PAKE. Relay chỉ đọc phần header rõ (track, keyframe, số thứ tự) để định tuyến. Test cho relay độc hại tìm nội dung rõ trong mọi gói: không thấy; relay sửa gói: viewer từ chối hết.
- **Vì sao mỗi khung video là một stream?** Một khung mất gói không chặn các khung sau (tránh nghẽn đầu hàng giữa các khung). Tiếng đi bằng DATAGRAM: gói tiếng trễ thì bỏ, không gửi lại.
- **Một relay chịu bao nhiêu người xem?** Trên máy 2 vCPU đã đo 200 viewer 720p (432 Mbit/s) với 65–71% một luồng CPU. 1.000 viewer mới là ngoại suy, khi đó băng thông ra thường hết trước CPU.
- **Streamer mất mạng thì sao?** Streamer bỏ kết nối sau 3 giây không nghe gì từ relay và nối lại phòng cũ; người xem không bị ngắt. Đo ở lab: đứt 5 giây hoặc 12 giây, hình trở lại không quá 1,3 giây sau khi có mạng (LS-AC5). Trước tối ưu, đứt 5 giây phải chờ tới 5,3 giây.
- **Người mạng yếu thì sao?** Streamer phát hai tầng 720p và 360p; relay tự hạ người đang rớt khung xuống 360p và thử nâng lại với thời gian chờ tăng gấp đôi. Đo với 600 kbit/s: xem 24 khung/s ở 360p, ba người mạng khỏe vẫn 30 khung/s.
