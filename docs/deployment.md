# Triển khai relay croc-quic

Chỉ relay cần triển khai trên máy chủ. Sender và receiver chạy cùng binary `croc` trên máy người dùng, với `--relay` trỏ tới relay. Relay dùng **một cổng UDP**, mặc định 9009, cho mọi kết nối và stream. Nó không mở cổng TCP nào.

## 1. Chọn cách client tin relay

Client chỉ chấp nhận relay khi chứng chỉ của relay qua được một trong ba cách kiểm. Không cờ nào tắt được việc kiểm này (yêu cầu S-3; xem `docs/design/protocol.md` mục 1).

| Cách | Relay cần | Client dùng | Hợp khi |
|---|---|---|---|
| CA công khai | chứng chỉ cho một tên miền, ví dụ cấp qua ACME | `--relay ten.mien:9009` | relay công khai, nhiều người dùng |
| CA riêng | chứng chỉ do CA của tổ chức ký | `--ca-cert ca.pem` | mạng nội bộ đã có CA |
| Ghim vân tay | chứng chỉ tự ký | `--relay-cert-sha256 <vân tay>` | một nhóm nhỏ, không có tên miền |

Không có `--tls-cert`, relay tự sinh chứng chỉ tự ký mỗi lần khởi động, nên vân tay đổi theo từng lần. Chỉ nên làm vậy khi thử. Khi triển khai thật, tạo chứng chỉ một lần rồi truyền bằng `--tls-cert` / `--tls-key`, để vân tay giữ nguyên qua các lần khởi động lại:

```bash
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 825 \
  -subj "/CN=croc-quic relay" -addext "subjectAltName=DNS:relay.example.org,IP:203.0.113.10" \
  -keyout relay.key -out relay.pem
openssl x509 -in relay.pem -noout -fingerprint -sha256   # vân tay để phát cho client
```

`--relay-cert-sha256` nhận nguyên dòng openssl in ra (`sha256 Fingerprint=AB:CD:…`), nhận dòng `croc relay` in ra, hoặc 64 ký tự hex. Nó cũng nhận nhiều vân tay ngăn bằng dấu phẩy. Muốn đổi chứng chỉ mà không làm gián đoạn client:

1. phát cho client cả vân tay cũ và vân tay mới;
2. đổi chứng chỉ ở relay;
3. sau đó bỏ vân tay cũ.

Với CA công khai hoặc CA riêng, tên trong `--relay` phải khớp SAN của chứng chỉ. Ở chế độ ghim, chỉ vân tay được kiểm.

## 2. Mật khẩu relay

Đặt mật khẩu riêng bằng `--pass` hoặc `CROC_PASS`. Giá trị có thể là chính mật khẩu, hoặc đường dẫn tới một tệp chứa mật khẩu (Docker secret, credential của systemd). Client phải truyền cùng mật khẩu, và sender tự in nó vào lệnh nhận. Mật khẩu mặc định `pass123` chỉ dùng để thử.

## 3. Chạy

### Binary

```bash
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o croc .
./croc --pass /etc/croc-quic/pass relay --port 9009 --tls-cert relay.pem --tls-key relay.key
```

`--pass` là cờ chung, nên đứng trước `relay`. Khi khởi động, relay in ra cổng UDP và vân tay SHA-256 của chứng chỉ.

### systemd

`croc.service` chạy relay dưới một user động. Chứng chỉ, khóa và mật khẩu được trao qua `LoadCredential`, nên các tệp này vẫn chỉ root đọc được.

```bash
install -m 0755 croc /usr/bin/croc
install -d -m 0700 /etc/croc-quic
install -m 0600 relay.pem relay.key /etc/croc-quic/
printf '%s\n' 'mat-khau-relay' > /etc/croc-quic/pass && chmod 0600 /etc/croc-quic/pass
printf 'CROC_PORT=9009\n' > /etc/croc-quic/relay.env     # tùy chọn: CROC_RETRY=true, giới hạn
install -m 0644 croc.service /etc/systemd/system/croc-quic.service
systemctl daemon-reload && systemctl enable --now croc-quic
journalctl -u croc-quic -n 5      # cổng và vân tay
```

Tệp unit đã được kiểm bằng `systemd-analyze verify` với systemd 255 và 259. Với systemd 259, nó đã chạy thật trên một máy EC2 (`benchmark/results/deploy/20261214-ec2/`).

### Docker

Ảnh mặc định chỉ chứa relay. Nó chạy với user `nobody`, mở `9009/udp`, và có healthcheck kiểm socket UDP đã được bind.

`Dockerfile` cần BuildKit: dòng `# syntax` ghim frontend, và `COPY --chmod` chỉ BuildKit hỗ trợ. Builder cũ của Docker không có các tính năng này. Docker Desktop đã có sẵn BuildKit. Trên Ubuntu, gói `docker.io` không kèm buildx, nên phải cài thêm `docker-buildx` (đã thử với Docker 29.1.3, buildx 0.30.1; `benchmark/results/acceptance/AC-1-docker/`).

```bash
docker build -t croc-quic .
docker run -d --name croc-quic-relay -p 9009:9009/udp \
  -e CROC_PASS=/run/secrets/pass -v "$PWD/secrets/pass:/run/secrets/pass:ro" \
  -e CROC_TLS_CERT=/certs/relay.pem -e CROC_TLS_KEY=/certs/relay.key -v "$PWD/certs:/certs:ro" \
  croc-quic
docker logs croc-quic-relay
```

Khóa phải đọc được với user `nobody` trong container (uid 65534).

`docker-compose.yml` dựng relay, sender và receiver trên hai mạng riêng (net-a, net-b), mỗi container 2 CPU và 2 GiB, để thử một lần truyền 20 MiB:

```bash
docker compose up --build --abort-on-container-exit sender
```

Lần thử ngày 14/12/2026 (Docker Compose 2.40.3): sender và receiver đều thoát mã 0, và SHA-256 khớp ở hai đầu (`benchmark/results/acceptance/AC-1-docker/`).

## 4. Tường lửa và mạng

- Mở **UDP** cổng của relay theo chiều vào: `ufw allow 9009/udp`, hoặc với nftables `nft add rule inet filter input udp dport 9009 accept`, hoặc mở trong security group của nhà cung cấp cloud. Không cần mở cổng TCP nào.
- Client cần gửi UDP ra cổng đó và nhận trả lời. Ở các mạng chỉ cho TCP 80/443 ra ngoài, croc-quic không chạy được. Đây là đánh đổi của việc bỏ TCP (QO-2).
- Relay sau NAT: chuyển tiếp UDP 9009 vào máy relay.
- Client sau NAT: client gửi PING QUIC 10 giây một lần (`KeepAlivePeriod`), để ánh xạ NAT không hết hạn trong lúc chờ peer. Nếu NAT vẫn đổi địa chỉ nguồn của client, quic-go v0.66.0 ở relay nhận ra gói từ địa chỉ mới qua connection ID, kiểm đường mới bằng PATH_CHALLENGE rồi chuyển sang đó (`path_manager.go` của quic-go). croc-quic chưa có test riêng cho trường hợp này.

## 5. Hiệu năng

quic-go đặt bộ đệm socket UDP 7 MiB (`desiredBufferSize = 7 << 20` trong quic-go v0.66.0). Nếu kernel giới hạn thấp hơn, nó in một lần cảnh báo `failed to sufficiently increase receive buffer size`, và thông lượng giảm ở đường có BDP lớn. Trên Linux, nâng giới hạn ở cả relay và máy client:

```bash
sysctl -w net.core.rmem_max=7500000 net.core.wmem_max=7500000
printf 'net.core.rmem_max=7500000\nnet.core.wmem_max=7500000\n' > /etc/sysctl.d/90-croc-quic.conf
```

quic-go dùng GSO khi kernel và card mạng hỗ trợ. Biến môi trường `QUIC_GO_DISABLE_GSO=true` tắt nó, nếu gặp card mạng xử lý GSO sai. Số đo có GSO và không GSO ở `docs/report.md` (E7).

## 6. Giới hạn và chống lạm dụng

| Cờ (biến môi trường) | Mặc định | Ý nghĩa |
|---|---|---|
| `--max-rooms-open` (`CROC_MAX_ROOMS_OPEN`) | 128 | số room đang chờ |
| `--max-pending-handshakes` | 256 | số stream đang bắt tay chưa xong |
| `--max-pending-handshakes-per-source` | 72 | như trên, cho mỗi IP nguồn |
| `--first-message-timeout` | 1 phút | từ lúc nhận stream tới thông điệp đầu tiên |
| `--handshake-timeout` | 5 phút | cho cả bắt tay relay |
| `--source-join-limit`, `--room-join-limit`, `--join-limit-window` | 30, 30, 1 phút | số lần vào room trong cửa sổ trượt, theo IP nguồn và theo room |
| `--max-conns-per-source` (`CROC_MAX_CONNS_PER_SOURCE`) | 72 | số kết nối QUIC mở cùng lúc từ một IP nguồn. Kết nối vượt mức bị từ chối bằng CONNECTION_REFUSED trước khi relay tạo trạng thái. Mỗi lượt truyền tốn một kết nối cho mỗi peer, nên nhiều người sau cùng một NAT dùng chung mức này. 0 là không giới hạn |
| `--retry-above` (`CROC_RETRY_ABOVE`) | 128 | khi có từ chừng này bắt tay QUIC đang dở, relay bắt client chứng minh địa chỉ bằng QUIC Retry. Khi relay vắng, client không tốn thêm RTT; khi có đợt bắt tay dồn dập, đặc biệt từ địa chỉ giả, relay không phải giữ trạng thái cho chúng. 0 là tắt |
| `--retry` (`CROC_RETRY`) | tắt | luôn bắt client chứng minh địa chỉ bằng QUIC Retry trước khi relay giữ trạng thái. Tốn thêm 1 RTT cho mọi kết nối |

Mỗi kết nối được mở tối đa 66 stream đồng thời (1 control + 32 data, nhân đôi cho lần kết nối lại). Relay không mở stream về phía client. Danh sách đầy đủ ở `docs/design/protocol.md` mục 3.

## 7. Kiểm tra sau khi triển khai

1. `journalctl` hoặc `docker logs` có dòng `croc-quic relay listening on udp port 9009`.
2. Từ một máy ngoài mạng của relay, gửi thử một tệp giữa hai máy, với đúng `--relay`, cách tin và mật khẩu như người dùng sẽ dùng.
3. Nếu lỗi, đối chiếu bảng sau.

Lần triển khai thử ngày 14/12/2026 làm đúng các bước ở mục 3 và mục 7 trên một máy EC2 Ubuntu 26.04. Script, log và kết quả hai lần truyền từ một laptop Windows nằm ở `benchmark/results/deploy/20261214-ec2/README.md`.

| Thông báo ở client | Nguyên nhân thường gặp |
|---|---|
| `no QUIC response from relay … over UDP` | UDP bị chặn ở đâu đó trên đường đi, relay không chạy, hoặc sai cổng |
| `relay certificate fingerprint … does not match the configured --relay-cert-sha256` | relay đã đổi chứng chỉ (kể cả khi chạy không có `--tls-cert` rồi khởi động lại), hoặc client có vân tay cũ |
| `relay certificate does not chain to the configured CA` | `--ca-cert` không phải CA đã ký chứng chỉ relay |
| `relay certificate is outside its validity period` | chứng chỉ hết hạn, hoặc đồng hồ máy client sai |
| `QUIC handshake with relay … failed (TLS certificate, ALPN "croc-quic/1" or QUIC version rejected)` | chứng chỉ không khớp tên trong `--relay`, hoặc phía bên kia không phải croc-quic |
| `relay … refused the QUIC connection` | địa chỉ IP của client (thường là IP chung của một NAT) đã giữ đủ `--max-conns-per-source` kết nối; relay quá tải; hoặc relay đang tắt |
| `--local and --ip are not available in croc-quic`, `--socks5 is not supported` | cờ của croc v11 không còn hỗ trợ |

## 8. Cấu hình client bằng biến môi trường

| Biến | Cờ |
|---|---|
| `CROC_RELAY` | `--relay` |
| `CROC_RELAY_CERT_SHA256` | `--relay-cert-sha256` |
| `CROC_CA_CERT` | `--ca-cert` |
| `CROC_PASS` | `--pass` |
| `CROC_STREAMS`, `CROC_CHUNK_SIZE` | `--streams`, `--chunk-size` (chỉ sender; receiver theo sender) |
| `CROC_SECRET` | mã truyền (cách nhận khuyến nghị trên Linux/macOS) |

## 9. Livestream (SFU)

Relay phục vụ phòng live trên cùng cổng UDP với truyền tệp, mặc định là bật (`--no-live` để tắt). Đặc tả: `docs/livestream/spec.md`.

| Cờ (biến môi trường) | Mặc định | Ý nghĩa |
|---|---|---|
| `--max-viewers-per-room` (`CROC_MAX_VIEWERS_PER_ROOM`) | 1000 | số viewer tối đa của một phòng |
| `--live-max-join-rate` (`CROC_LIVE_MAX_JOIN_RATE`) | 30 | số lần vào phòng mỗi giây, cho mỗi phòng |
| `--max-conns-per-source` | 72 | vẫn áp dụng cho live: nhiều viewer sau cùng một NAT dùng chung mức này |

- Mỗi viewer nhận khoảng 2,1 Mbit/s ở tầng 720p (2 Mbit/s video, 24 kbit/s audio, cộng overhead). Băng thông ra của relay xấp xỉ số viewer × 2,1 Mbit/s.
- Cấu hình QUIC của truyền tệp (`ClientConfig`, `RelayConfig`) không đổi. Relay bật live thì nhận thêm DATAGRAM và tối đa 128 unidirectional stream mỗi kết nối.
- Số đo tải trên máy 2 vCPU: `docs/livestream/results.md`.
