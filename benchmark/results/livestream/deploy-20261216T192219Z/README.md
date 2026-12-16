# Triển khai relay có livestream (16/12/2026, 19:22Z)

Trên máy EC2 ap-southeast-2:

1. Build `CGO_ENABLED=0 go build -trimpath` từ commit `ec773ab0`.
2. Giữ binary cũ ở `/usr/bin/croc.pre-live`.
3. Cài bản mới vào `/usr/bin/croc`, rồi `systemctl restart croc-quic`. Tệp unit, `relay.env`, chứng chỉ và mật khẩu giữ nguyên.

Bằng chứng:

- `sha256.txt`: binary cũ và mới;
- `active.txt`: kết quả `systemctl is-active`;
- `journal.txt`: dòng khởi động; địa chỉ IP đã che.

Relay vẫn chỉ nghe UDP 9009, không mở cổng TCP nào.

**Quay lại bản cũ:** `sudo install -m 0755 /usr/bin/croc.pre-live /usr/bin/croc && sudo systemctl restart croc-quic`.
