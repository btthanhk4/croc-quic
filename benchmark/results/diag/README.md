# Các lần chẩn đoán

Mỗi thư mục ở đây ghi một lần chạy croc-quic ở một điểm vận hành, nhằm tìm nguyên nhân của một hiện tượng trong lab. Các lần này không thuộc chiến dịch E1–E8 và không dùng để so sánh hai hệ thống. Chúng là bằng chứng cho `docs/design/quic-params.md` §4.1.

Mọi lần chạy đều dùng 100 MiB, RTT 20 ms, 100 Mbit/s, không mất gói, 4 stream. Binary ghi trong `environment.json` hoặc `batch.json` (`binaries`); mã nguồn của từng binary ở `../build/README.md`.

| Thư mục | Công cụ | croc-quic | Lượt | Cho thấy | Dùng ở |
|---|---|---|---|---|---|
| `20261214T103859Z-hostwb` | `diag.py` | `f90474c814a8` | 6: chunk 32 KiB và 1 MiB, 2 lượt có qlog | goodput khi giữ `vm.dirty_bytes` của máy | §4.1 (a), cột trước |
| `20261214T104215Z-heldwb` | `diag.py` | `f90474c814a8` | 6, cùng kế hoạch | goodput khi giữ mặc định của kernel | §4.1 (a), cột sau; qlog của lượt `run03-100MiB-c32k-qlog` ở §4.1 (b) |
| `20261214T105042Z-stallprobe` | `diag.py` + probe bản đầu | `f90474c814a8` | 6, chunk 32 KiB | log trên ext4: luồng chờ journal khi thanh tiến trình gọi fsync | §4.1 (b), cột trước |
| `20261214T105806Z-tmpfslogs` | `diag.py` + probe bản đầu | `f90474c814a8` | 4, chunk 32 KiB | log trên tmpfs: hết chờ journal | §4.1 (b), cột sau |
| `20261214T122555Z-stallprobe2` | `diag.py` + `stall_probe.py` | `262386178f6b` | 24, chunk 64 KiB và 1 MiB, relay mới mỗi lượt | không lượt nào đứng hình | §4.1 (d), cột trái |
| `20261214T123334Z-stalltest-longrelay` | `bench.py` (`config.json`) + `stall_probe.py` | `262386178f6b` | 2 warm-up + 24 đo, cùng hai chunk, một relay cho cả batch | 4 lượt đứng hình khi receiver ghi tệp | §4.1 (d), cột phải |

## Các tệp

- `environment.json` (`diag.py`): binary, việc giữ đồng hồ và giới hạn ghi đĩa, kế hoạch các lượt, điểm vận hành.
- `batch.json`, `config.json` (`bench.py`): như một batch của chiến dịch.
- `runs.jsonl`: một dòng cho mỗi lượt, gồm mốc đo, goodput, CPU-giây, `chunk_wait` và kết quả kiểm SHA-256.
- `qlog/`: qlog của các lượt có qlog, ở cả ba nút.
- `probe.jsonl.gz`: mẫu của probe lấy mỗi 10 ms, theo `CLOCK_MONOTONIC_RAW`.
  - Hai lần lúc 10:50Z và 10:58Z dùng bản đầu của probe. Bản này chỉ ghi PSI, stack của luồng ở trạng thái D và thời gian chờ IO của cgroup (`cg_io_us`).
  - Hai lần sau dùng `benchmark/harness/stall_probe.py`, ghi thêm thời gian chờ CPU của từng luồng và lỗi UDP.
- `marks.jsonl` (`stallprobe2`): hai mốc của receiver ở mỗi lượt, `first-data-frame-received` và `last-byte-written`. Tệp này được xuất từ thư mục làm việc của `diag.py`, vốn không nằm trong repo.
- `probe-per-run.txt`, `probe-stacks.txt`: bản tóm tắt theo lượt do `benchmark/analysis/stall_report.py` viết.

Chạy từ thư mục gốc của repo để dựng lại các bản tóm tắt:

```bash
python3 benchmark/analysis/stall_report.py diag \
    benchmark/results/diag/20261214T122555Z-stallprobe2/probe.jsonl.gz \
    benchmark/results/diag/20261214T122555Z-stallprobe2/marks.jsonl
python3 benchmark/analysis/stall_report.py batch benchmark/results/diag/20261214T123334Z-stalltest-longrelay
python3 benchmark/analysis/stall_report.py stacks benchmark/results/diag/20261214T123334Z-stalltest-longrelay 5 8 24 25
```

Ba lệnh này cho ra đúng nội dung các tệp `probe-per-run.txt` và `probe-stacks.txt` đã lưu.

Số mẫu ở trạng thái D trong bảng (b) của §4.1 đọc từ `probe.jsonl.gz` của hai lần 10:50Z và 10:58Z: 993 và 0 mẫu dừng ở `jbd2_log_wait_commit`.
