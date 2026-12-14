# Triển khai thử relay trên EC2 (14/12/2026)

Relay croc-quic được dựng trên một máy chủ cloud theo `docs/deployment.md`. Sau đó một tệp được gửi qua relay đó từ một máy bên ngoài AWS. Địa chỉ IP, khóa SSH và mật khẩu relay không có trong repo. Trong log, mọi địa chỉ IPv4 được thay bằng `<ipv4>` và mật khẩu bằng `<relay-pass>`.

| Mục | Giá trị |
|---|---|
| Máy | EC2 vùng ap-southeast-2, m7i-flex.large (2 vCPU, 7,6 GiB RAM) |
| Hệ điều hành | Ubuntu 26.04.1 LTS, kernel 7.0.0-1021-aws, systemd 259 |
| Mạng | security group mở inbound UDP 9009; không mở cổng TCP nào cho relay |
| Client | laptop Windows 11 nằm ngoài AWS, dùng bản Windows build cùng lúc với bản Linux |

## Dựng relay (`deploy_relay.sh`, log ở `deploy_relay.log`)

1. Clone `github.com/btthanhk4/croc-quic`, checkout commit `3bd29409`, rồi build bằng go1.27.5 với `CGO_ENABLED=0 -trimpath -buildvcs=false`. Bản Linux và bản Windows (`GOOS=windows`) được build cùng lúc.
2. SHA-256 của bản Linux là `53e5fc6e301be3283ff2…fce9001e`, trùng binary croc-quic đã đo (`../../build/source-20261214T132031Z.json`). Như vậy mã trên GitHub build lại được đúng binary đó trên một máy khác.
   - Lần chạy đầu (14:39:59Z) tải module từ đầu và cũng cho cùng SHA-256. Lần đó script dừng ở lệnh in phiên bản systemd (lỗi của script, đã sửa), nên `deploy_relay.log` là log của lần chạy thứ hai (14:41:19Z, đã có cache module).
3. Cài theo `docs/deployment.md` mục 3 (systemd), tin relay bằng cách ghim vân tay:
   - chứng chỉ tự ký P-256, hạn 825 ngày, SAN là IP công khai của máy;
   - mật khẩu relay ngẫu nhiên, 24 ký tự, nằm ở `/etc/croc-quic/pass` (0600, chỉ root đọc được);
   - `CROC_PORT=9009`;
   - `net.core.rmem_max` và `net.core.wmem_max` = 7 500 000 (mục 5).
4. Kết quả:
   - `systemd-analyze verify` qua (hai cảnh báo trong log thuộc unit khác của máy, `xfs_scrub`);
   - service `active`, nghe `*:9009` UDP, không có socket TCP nào của croc;
   - vân tay chứng chỉ: `0C:42:6D:D4:97:95:D8:56:18:D7:1C:0E:19:EC:42:48:49:3B:43:92:1A:40:4B:80:46:89:64:AE:6C:4D:61:7F`.

## Thử đầu-cuối (`relay_e2e_test.sh`)

Output của script nằm ở `e2e-output.txt`, log của từng bên ở `A-*.log` và `B-*.log`. Mỗi phép thử gửi 20 MiB byte ngẫu nhiên rồi so SHA-256 ở hai đầu. Receiver chạy sau sender 3 s, và 3 s này được tính trong cột thời gian.

| Thử | Đường đi | Mã thoát (sender / receiver) | SHA-256 | Thời gian từ lúc sender chạy | Tốc độ croc báo (sender / receiver) |
|---|---|---|---|---|---|
| A | laptop → relay → cùng laptop | 0 / 0 | khớp | 19,44 s | 2,1 / 1,6 MB/s |
| B | laptop (Windows) → relay → máy relay (Linux), nối qua IP công khai như một client khác | 0 / 0 | khớp | 8,89 s | 8,0 / 7,5 MB/s |

- A đi qua internet hai lần: từ laptop lên relay, rồi từ relay về lại laptop.
- Cột tốc độ là con số trung bình trên thanh tiến trình của croc. Phép thử này chỉ kiểm triển khai, không thay cho các phép đo trong lab, và không dùng cho giả thuyết nào.
- Một lần chạy trước đó (14:42:49Z), trước khi script được sửa để che IP và mật khẩu, cũng qua cả hai phép thử: A 14,79 s, B 9,57 s. Log của lần đó không được giữ, vì có IP và mật khẩu.
- Ở mức log mặc định, relay không ghi dòng nào cho từng lần truyền: không có IP, room hay mã (đoạn journal cuối `e2e-output.txt`).

## Sau khi thử

Relay vẫn chạy (`systemctl status croc-quic`). Khi chiến dịch đo chạy trên cùng máy, dừng relay bằng `systemctl stop croc-quic`, rồi bật lại sau khi đo xong. Client dùng relay này với:

```bash
CROC_RELAY=<ip>:9009 CROC_RELAY_CERT_SHA256=0C:42:6D:D4:97:95:D8:56:18:D7:1C:0E:19:EC:42:48:49:3B:43:92:1A:40:4B:80:46:89:64:AE:6C:4D:61:7F \
CROC_PASS=<mật khẩu relay> croc send <tệp>
```

Trên Windows, sender tự chép mã truyền vào clipboard, giống croc gốc.
