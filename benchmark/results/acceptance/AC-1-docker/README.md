# AC-1, phần Docker: build từ Dockerfile đã ghim phiên bản

Chạy ngày 14/12/2026, 15:05:37–15:06:29Z, trên máy lab AWS (EC2 m7i-flex.large, Ubuntu 26.04.1), ở commit `5b57f015`. Docker 29.1.3, buildx 0.30.1, Docker Compose 2.40.3. Script và output ở `run.log`.

| Kiểm tra | Kết quả | Log |
|---|---|---|
| Ghim phiên bản | `golang:1.27.5-alpine`, `alpine:3.25.0` và frontend `docker/dockerfile:1.29.0` đều ghim bằng digest; module Go được kiểm bằng `go.sum` | `Dockerfile` |
| Build target mặc định (relay), không dùng cache | rc = 0, image 8,7 MB; `go mod verify`: "all modules verified" | `build-relay.log` |
| Build target `lab` | rc = 0, image 10,3 MB | `build-lab.log` |
| Container relay | chuyển sang `healthy` sau khoảng 8 s; chạy với user `nobody` (uid 65534); nghe UDP 9009 và in vân tay chứng chỉ | `run.log` |
| `docker compose`: 20 MiB từ sender qua relay tới receiver, trên hai mạng net-a và net-b | sender và receiver đều thoát mã 0; SHA-256 hai đầu cùng là `6676df50…903a` | `compose-up.log`, `compose.log` |

- Binary trong image (`/croc`, SHA-256 `4e868e5c…2536`) khác binary dùng để đo (`53e5fc6e301b`), vì Dockerfile build với `-tags netgo,osusergo -ldflags "-s -w -buildid="`. Mã nguồn thì là một.
- Gói `apk` của target `lab` (iproute2, openssl) không được ghim phiên bản.

**Lần chạy đầu thất bại** (15:01:55–15:04:48Z, log đã bị lần chạy sau ghi đè):

1. Gói `docker.io` của Ubuntu không có buildx, nên `docker build` dùng builder cũ và dừng với `unknown flag: --progress`. Builder cũ cũng không hỗ trợ `COPY --chmod` của Dockerfile. Đã cài gói `docker-buildx`.
2. Compose dựng được relay, nhưng receiver thoát mã 1 với lỗi `chdir /tmp/recv: no such file or directory`: croc không tự tạo thư mục `--out`. Client chạy với user `nobody` (home là `/`) cũng báo `mkdir /.config: permission denied`. Commit `5b57f015` sửa `docker-compose.yml`: tạo `/tmp/recv` trước, và đặt `HOME=/tmp` cho client.

Lần chạy đầu cũng cho thấy Dockerfile trước đó chỉ ghim image bằng tag (`golang:1.27.4-alpine`, `alpine:3`), dù chú thích nói là có digest. Commit `ba5b34d4` sửa điều này.
