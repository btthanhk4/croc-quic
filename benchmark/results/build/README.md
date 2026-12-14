# Binary đã đo và mã nguồn đã build ra nó

Mỗi tệp `source-<UTC>.json` ghi trạng thái mã nguồn của một bộ binary: git HEAD, `git status --porcelain`, SHA-256 của từng tệp đầu vào của `go build` (`src/`, `main.go`, `profile.go`, `go.mod`, `go.sum`) và SHA-256 của hai binary. Binary build bằng `benchmark/harness/build-binaries.sh` (`CGO_ENABLED=0`, `-trimpath`, `-buildvcs=false`). Các tệp từ `source-20261214T132031Z.json` trở đi được ghi bằng `benchmark/harness/source_manifest.py`; các tệp trước đó dùng cùng mã nhưng chạy từ ngoài repo. Batch nào cũng ghi SHA-256 của binary nó chạy, trong `batch.json` (`binaries`) hoặc `environment.json`.

| Tệp | croc-quic | croc-baseline | Dùng cho |
|---|---|---|---|
| `source-20261214T132031Z.json` | `53e5fc6e301b` | `407f93d587a6` | chiến dịch E1–E8 chạy lại từ 14/12, sau khi thêm giới hạn S-8/S-9 ở tầng QUIC, cùng nghiệm thu chạy lại trên binary này. AC-1 chạy trên đúng mã nguồn này (`../ci/20261214-131544/`): không tệp đầu vào nào đổi sau lúc CI bắt đầu. Đây là mã nguồn được bàn giao. |
| `source-20261214T110155Z.json` | `262386178f6b` | `407f93d587a6` | hai batch bị bỏ vì máy vào standby (`../invalid/E6-20261214-110425-standby`, `../invalid/E2-20261214-120743-standby`), và hai lần chẩn đoán lúc 12:25–12:40Z (`../diag/20261214T122555Z-stallprobe2`, `../diag/20261214T123334Z-stalltest-longrelay`) |
| `source-20261214T091015Z.json` | `4f9ecba0b288` | `407f93d587a6` | các batch đầu (E2, E3, E5, E6, E7 ngày 14/12, 08:28–10:35Z), nay nằm ở `../invalid/` |
| `final-20261214T094915Z.json` | `eea96b7f8a45` | `407f93d587a6` | bản so sánh trung gian: các tệp mã đã đổi sau khi build `4f9ecba0b288`. Binary `eea96b7f8a45` không dùng cho kết quả nào |

Các lần chạy `../diag/` lúc 10:38–11:00Z ngày 14/12 dùng croc-quic `f90474c814a8`. Binary này build từ đúng mã nguồn của `source-20261214T110155Z.json`, trừ ba chuỗi trợ giúp của cờ CLI trong `src/cli/cli.go` (`--transport`, `--qrcode`, `--web-url`) sửa sau đó.

Binary baseline (croc v11.7.2 cộng bản vá mốc đo ở `../../baseline-patch/`) giữ nguyên SHA-256 qua mọi lần build.
