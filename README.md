# croc-quic

croc-quic là [croc](https://github.com/schollz/croc) v11.7.2 với lớp vận chuyển viết lại: mọi giao tiếp giữa client và relay đi trên một kết nối **QUIC v1 qua UDP** (quic-go v0.66.0), không còn TCP. Đây là sản phẩm của đồ án môn Lập trình mạng. Đặc tả nằm trong tệp PDF đi kèm, kết quả đo ở [docs/report.md](docs/report.md).

> [!WARNING]
> **croc-quic không tương thích với croc thông thường.** Client croc-quic không nói chuyện được với relay croc (TCP), kể cả các relay công cộng `croc.schollz.com`. Client croc v11 cũng không dùng được relay croc-quic. Sender, receiver và relay phải cùng là croc-quic.
>
> Mạng giữa client và relay phải cho UDP đi qua, mặc định cổng 9009. croc-quic không lùi về TCP: khi UDP bị chặn, lệnh thoát sau khoảng 5 giây với thông báo nêu rõ UDP.
>
> Không có relay công cộng nào. Bạn phải tự chạy relay (`croc relay`) và chỉ cho client bằng `--relay`.

## Khác gì croc v11

| | croc v11.7.2 | croc-quic |
|---|---|---|
| Relay | 5 cổng TCP (9009–9013) | 1 cổng UDP (9009) |
| Một client mở | 1 kết nối control + 4 kết nối data | 1 kết nối QUIC: 1 stream control + N stream data (mặc định 4) |
| Mã hóa client–relay | không có lớp mã hóa vận chuyển. PAKE với relay chỉ bảo vệ mật khẩu relay và tên room trong lúc bắt tay | TLS 1.3 của QUIC, client xác thực chứng chỉ relay. Bắt tay PAKE với relay vẫn giữ, chạy bên trong |
| Mã hóa đầu-cuối giữa hai peer | PAKE + AES-GCM | giữ nguyên |
| Truyền trong LAN, relay cục bộ, multicast | có | bỏ |
| Proxy SOCKS5 / HTTP CONNECT | có | bỏ (chỉ đi được với TCP) |
| Truyền trực tiếp Tailcat/DERP | có | bỏ |
| Web client, kho tệp, chia sẻ qua SSH, tự cập nhật | có | bỏ (ngoài phạm vi) |

Thiết kế giao thức ở [docs/design/protocol.md](docs/design/protocol.md). Lý do chọn từng tham số QUIC ở [docs/design/quic-params.md](docs/design/quic-params.md).

## Build

Cần Go 1.27.4, phiên bản ghi trong `go.mod`.

```bash
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o croc .
# hoặc
make build
```

`croc --version` vẫn in `11.7.2`, vì đường dẫn module không đổi.

## Dùng thử

**1. Chạy relay.** Không có `--tls-cert`, relay tự sinh một chứng chỉ tự ký cho lần chạy đó và in vân tay SHA-256 của nó:

```console
$ croc relay --port 9009
croc-quic relay listening on udp port 9009
certificate SHA-256: 3F:A1:…:7C
```

**2. Gửi.** Client chỉ tin relay theo một trong ba cách: chứng chỉ được CA hệ thống tin, CA riêng (`--ca-cert ca.pem`), hoặc ghim vân tay (`--relay-cert-sha256`). Không có cờ nào tắt việc kiểm chứng chỉ.

```bash
croc --relay relay.example.org:9009 --relay-cert-sha256 3F:A1:…:7C send tep.bin
```

Sender in ra lệnh để chạy ở máy nhận, gồm cả `--relay` và vân tay.

**3. Nhận.** Trên Linux và macOS, đưa mã qua biến môi trường để mã không lộ trong danh sách tiến trình:

```bash
CROC_SECRET='1234-ma-bi-mat' croc --relay relay.example.org:9009 --relay-cert-sha256 3F:A1:…:7C
```

Trên Windows, hoặc khi đã bật `croc --classic`, mã đặt ở cuối lệnh như croc v11.

Relay nên có mật khẩu riêng: chạy relay với `--pass` (hoặc `CROC_PASS`) và client cũng truyền cùng giá trị đó.

## Cờ mới và cờ đã đổi

| Cờ | Ý nghĩa |
|---|---|
| `--relay host:port` | relay croc-quic, bắt buộc (biến `CROC_RELAY`) |
| `--relay-cert-sha256` | ghim vân tay SHA-256 của chứng chỉ relay |
| `--ca-cert tệp.pem` | dùng CA này thay cho kho CA hệ thống |
| `--streams N` | số stream data, 1–32, mặc định 4. Receiver theo sender |
| `--chunk-size B` | byte dữ liệu mỗi chunk mã hóa, 4 KiB–16 MiB, mặc định 32 KiB như croc v11. Receiver theo sender |
| `--qlog thư-mục` | gỡ lỗi: ghi qlog của các kết nối QUIC |
| `--tls-keylog tệp` | gỡ lỗi: ghi khóa TLS để giải mã bản bắt gói. Chỉ lộ lớp QUIC, không lộ lớp mã hóa đầu-cuối |
| `croc relay --port` | cổng UDP duy nhất của relay, mặc định 9009 (`CROC_PORT`) |
| `croc relay --tls-cert`, `--tls-key` | chứng chỉ PEM của relay (`CROC_TLS_CERT`, `CROC_TLS_KEY`) |
| `croc relay --retry-above N` | đòi client xác minh địa chỉ bằng QUIC Retry khi có từ N bắt tay QUIC đang dở, mặc định 128, 0 thì tắt (`CROC_RETRY_ABOVE`). Retry tốn thêm 1 RTT |
| `croc relay --retry` | luôn đòi Retry, không phụ thuộc tải (`CROC_RETRY`) |
| `croc relay --max-conns-per-source N` | số kết nối QUIC mở cùng lúc tối đa từ một IP nguồn, mặc định 72, 0 thì không giới hạn (`CROC_MAX_CONNS_PER_SOURCE`). Kết nối vượt bị từ chối bằng CONNECTION_REFUSED |
| `croc relay --max-rooms-open`, `--max-pending-handshakes`, … | giới hạn của relay, như croc v11 |

Cờ không còn tác dụng:

- `--local`, `--ip`, `--socks5`, `--connect`: bị từ chối kèm thông báo.
- `--no-local`, `--multicast`, `--no-update-check`: bị bỏ qua.
- `--transport derp`: được chấp nhận để giữ tương thích dòng lệnh, nhưng hạ về relay QUIC.

## Docker

Ảnh Docker chỉ chạy relay:

```bash
docker build -t croc-quic .
docker run -d -p 9009:9009/udp -e CROC_PASS=mat-khau-relay croc-quic
docker logs <container>        # vân tay chứng chỉ
```

`docker-compose.yml` dựng relay, sender và receiver trên hai mạng tách nhau, giống bố trí của lab đo. Hướng dẫn triển khai relay (chứng chỉ, tường lửa UDP, systemd) ở [docs/deployment.md](docs/deployment.md).

## Kiểm thử và đo

```bash
make test             # go test ./...
make ci               # gofmt, vet, staticcheck, build, test, test -race; log vào benchmark/results/ci/
```

Phép đo so với croc v11.7.2 chạy trên lab 3 nút trong Linux network namespace, dùng netem để tạo trễ, mất gói và giới hạn băng thông. Cách chạy ở [benchmark/README.md](benchmark/README.md).

## Tài liệu

| Tệp | Nội dung |
|---|---|
| [docs/research/literature-review.md](docs/research/literature-review.md) | tổng quan tài liệu về QUIC và truyền tệp |
| [docs/research/quic-rfc-analysis.md](docs/research/quic-rfc-analysis.md) | các phần RFC 9000/9001/9002 liên quan |
| [docs/research/paper-to-implementation.md](docs/research/paper-to-implementation.md) | từ giả thuyết và yêu cầu tới mã, test và thí nghiệm |
| [docs/architecture/original-architecture.md](docs/architecture/original-architecture.md) | kiến trúc croc v11.7.2 |
| [docs/architecture/transport-analysis.md](docs/architecture/transport-analysis.md) | kiểm kê mọi điểm mạng của croc v11 |
| [docs/architecture/migration-plan.md](docs/architecture/migration-plan.md) | kế hoạch chuyển sang QUIC |
| [docs/design/protocol.md](docs/design/protocol.md) | giao thức croc-quic |
| [docs/design/quic-params.md](docs/design/quic-params.md) | tham số QUIC và căn cứ |
| [docs/rfc-compliance.md](docs/rfc-compliance.md) | bảng tuân thủ RFC |
| [docs/report.md](docs/report.md) | báo cáo kết quả đo |
| [docs/progress.md](docs/progress.md) | nhật ký từng giai đoạn: việc đã làm, lệnh, kết quả, việc còn mở |
| [docs/deployment.md](docs/deployment.md) | triển khai relay |

## Giấy phép

croc-quic giữ giấy phép MIT của croc, © Zack Scholl (tệp [LICENSE](LICENSE)). Giấy phép của các thư viện bên thứ ba ở [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
