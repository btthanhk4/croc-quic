# Batch không dùng cho kết quả

Các batch dưới đây nằm ở đây, ngoài `results/raw/`. Vì vậy `analyze.py` không đọc chúng và không có con số nào trong báo cáo lấy từ chúng. Chúng được giữ nguyên để truy được lý do phải làm lại.

| Batch | Lượt | Binary (SHA-256, 12 ký tự đầu) | Lý do không dùng |
|---|---|---|---|
| `E2-20261214-073536-stopped` | 8, đều là warm-up (07:37:09–07:38:35Z) | baseline `3e61529d7ff1`, quic `327db35ea130` | dừng chủ động lúc 07:38Z để sửa harness và bộ mốc đo. Binary build lại sau đó khác SHA-256, nên `--resume` không chạy tiếp batch này |
| `E2-20261214-075152-fastclock` | 42 (24 warm-up, 18 đo), đều thành công | baseline `854989c5e186`, quic `b5c3b60b80c1` | đo khi đồng hồ kernel của WSL còn sai (xem `../clock/README.md`). Hủy lúc 08:02Z |
| `E2-20261214-082847-writeback` | 144 (24 warm-up, 120 đo), đều thành công (08:30:26–09:00:06Z) | baseline `407f93d587a6`, quic `4f9ecba0b288` | phía nhận bị chặn ghi đĩa (mục *Giới hạn ghi đĩa* bên dưới) |
| `E6-20261214-101300-writeback` | 72 (12 warm-up, 60 đo), đều thành công (10:14:26–10:27:13Z) | như trên | như trên |
| `E7-20261214-102753-writeback` | 8, đều là warm-up (10:28:56–10:34:13Z); 7 lượt hết giờ, 1 lượt thành công | như trên | như trên; chiến dịch dừng lúc 10:35Z |
| `E3-20261214-090050-fsync` | 216 (36 warm-up, 180 đo), đều thành công (09:02:55–09:45:55Z) | như trên | log của croc ghi vào tệp trên ext4, làm sender và receiver đứng hình khi chờ fsync (mục *Fsync của thanh tiến trình*); truyền 20 MiB nên còn sát ngưỡng ghi đĩa |
| `E5-20261214-094639-fsync` | 384 (64 warm-up, 320 đo), đều thành công (09:49:23–10:12:27Z) | như trên | như trên |
| `E6-20261214-110425-standby` | 72 (12 warm-up, 60 đo), đều thành công (11:05:49–12:07:13Z) | baseline `407f93d587a6`, quic `262386178f6b` | máy Windows vào Modern Standby rồi chạy pin giữa batch (mục *Modern Standby và chạy pin*). 11 lượt đo cuối (61–71) chạy ngay trước, trong hoặc sau sự cố; bỏ chúng thì nhiều ô còn dưới 10 lượt đo, nên E6 được chạy lại cả batch |
| `E2-20261214-120743-standby` | 15, đều là warm-up (12:09:24–12:12:26Z) | như trên | 7 lượt đầu chạy khi giới hạn ghi đĩa đã bị `condor_master` ghi đè (đặt lại lúc 12:10:51Z); chiến dịch dừng lúc 12:12:33Z để sửa harness |
| `AC-6-lab-20261214T133218Z-host-memory` | 1 lượt truyền 5 GiB của `AC-6-lab` (13:32:41–13:42:41Z), chưa xong | baseline `407f93d587a6`, quic `53e5fc6e301b` | máy ảo WSL dừng khi máy Windows hết bộ nhớ commit (mục *Bộ nhớ của máy Windows*) |
| `E3-20261214-162545-gso-loss` | 216 (36 warm-up, 180 đo), đều thành công | baseline `407f93d587a6`, quic `53e5fc6e301b` | netem bỏ gói theo khối, nên mỗi hệ thống gặp một tỉ lệ mất gói khác nhau (mục *Mất gói theo khối*) |
| `E5-20261214-160054-gso-loss` | 384 (64 warm-up, 320 đo), đều thành công | như trên | như trên |
| `OPT1-20261217-024207-gso-loss` | 252 (42 warm-up, 210 đo), đều thành công | baseline `407f93d587a6`, quic `2f547f108655` | như trên; thí nghiệm này được thay bằng OPT5 |

Dấu hiệu ở batch thứ hai, trong `batch.json` (`verification`):

- Điểm RTT 200 ms: lúc hiệu chỉnh, ping đo được 200,379 ms. Lúc kiểm tra ngay sau đó, harness ghi **100,208 ms (−49,9%)**. Mẫu ping đầu tiên của chân 1 có min = 0,0 ms, vì CLOCK_REALTIME bị lùi giữa lúc gửi và lúc nhận, và ping kẹp RTT âm về 0. Harness lấy min của từng chân rồi cộng lại, nên ra 0 + 100,208.
- Điểm RTT 300 ms: lần đo hiệu chỉnh đầu tiên ra 150,159 ms. Harness vì thế đẩy trễ mỗi chặng lên 112,46 ms (đo được 450,122 ms) rồi mới về lại 74,93 ms (đo được 299,961 ms).
- Ngoài ping, CLOCK_MONOTONIC chạy nhanh 1,5–1,9% trong suốt batch. Đây là đồng hồ mà netem dùng để giữ gói và mà TCP/quic-go dùng cho mọi timer. Lỗi này không thấy được trong dữ liệu của chính batch, vì các mốc đo khi đó cũng dùng CLOCK_REALTIME.

`E2-20261214-075152-fastclock/processed/` là kết quả `analyze.py` chạy trên batch này trước khi nó bị loại. Bản đó còn có các mẫu ping min = 0, vì bộ lọc mẫu ping hỏng (`robust_rtt`) được thêm sau đó; chạy lại trên batch này, nó cho RTT 200 ms là 200,435 ms (+0,22%).

Các batch thử harness ở `results/raw/PILOT/` và ba batch đầu của `results/raw/PILOT2/` (`071308`, `072244`, `074653`) cũng được đo khi đồng hồ còn sai. Chúng chỉ dùng để thử harness. Batch PILOT2 cuối cùng (`082145`) được đo khi đồng hồ đang được giữ bằng bản thứ hai (giữ lúc 08:19:42Z). Bản này từng báo ổn định quá sớm, và trong phút ngay sau lúc giữ, MONOTONIC chạy nhanh 0,70%. Tuy vậy, các lượt của batch chạy muộn hơn, từ 08:23:43 tới 08:24:01Z, và kiểm đồng hồ của cả 16 lượt cho |MONO/RAW − 1| ≤ 4·10⁻⁶ (`clock` trong `runs.jsonl`). Batch này được giữ lại làm dữ liệu thử, không dùng cho giả thuyết nào.

## Giới hạn ghi đĩa (ba batch cuối)

**Nguyên nhân.** Trong WSL có dịch vụ HTCondor (`condor.service`, đang chạy). Mỗi lần `condor_master` khởi động, nó chạy `/usr/libexec/condor/linux_kernel_tuning`. Script này ghi `vm.dirty_bytes = 100000000` và ghi lại việc đó trong `/etc/sysctl.d/99-htcondor.conf`. Kernel không áp thẳng giới hạn theo byte cho từng memory cgroup, mà chia theo tỷ lệ bộ nhớ khả dụng của cgroup (`domain_dirty_limits` trong `mm/page-writeback.c`). Vì thế một nút lab có `MemoryMax=2G` trên máy 11,5 GiB chỉ được giữ khoảng 18 MB trang bẩn và trang đang ghi; ghi nền bắt đầu từ khoảng một nửa mức đó. Vượt mức này, `balance_dirty_pages()` bắt luồng ghi chờ đĩa ảo của WSL. Phía nhận ghi mọi tệp nhận được qua page cache, nên mọi lượt truyền lớn hơn khoảng 20 MB đều đo cả đĩa lẫn mạng.

**Dấu hiệu.**
- E7 (1 GiB, 1 Gbit/s, RTT 1 ms): 7/8 lượt warm-up hết giờ ở cả hai hệ thống. Lượt duy nhất thành công (baseline, gso-on) chỉ đạt 281,8 Mbit/s goodput, với 3,3 CPU-giây ở phía nhận.
- Probe đọc `memory.stat` của cgroup phía nhận trong lúc E7 chạy (`E7-20261214-102753-writeback/writeback-probe.txt`): trang bẩn chạm 18 MB, xen với những đợt 41–46 MB trang đang ghi.
- Ghi trực tiếp 1 GiB (`dd oflag=direct`) đạt 3,0 GB/s. Vậy đĩa không chậm: luồng ghi chờ vì giới hạn trang bẩn, không vì tốc độ đĩa.

**Sửa.** Lab giữ giới hạn mặc định của kernel (`vm.dirty_ratio = 20`, `vm.dirty_background_ratio = 10`) trong suốt mỗi batch rồi trả lại giá trị cũ (`lab.writeback_hold`, `lab.writeback_release`; `campaign.sh`, `bench.py`, `acceptance.py`, `diag.py`). Với giới hạn này, mỗi nút giữ được khoảng 400 MB trước khi bị chặn. `batch.json` ghi giá trị trước và sau (`writeback_hold`). Từ batch kế tiếp, mỗi lượt còn ghi `writeback`: giới hạn còn được giữ hay không lúc lượt kết thúc. `analyze.py` loại lượt nào không còn giữ, vì `condor_master` khởi động lại sẽ ghi đè giới hạn.

**Trước và sau.** Hai lần chạy `diag.py` liền nhau: `../diag/20261214T103859Z-hostwb` giữ giới hạn của máy (`--host-writeback`), `../diag/20261214T104215Z-heldwb` giữ mặc định của kernel. Cùng binary croc-quic `f90474c814a8`, 100 MiB, RTT 20 ms, 100 Mbit/s, 4 stream; mỗi chunk size 3 lượt, trong đó 1 lượt có qlog (khoảng 140 MB trace ghi thêm). Goodput (Mbit/s):

| Chunk | Giới hạn của máy | Mặc định của kernel |
|---|---|---|
| 32 KiB, không qlog | 76,1; 64,0 | 85,1; 95,1 |
| 32 KiB, có qlog | 47,6 | 87,3 |
| 1 MiB, không qlog | 93,4; 85,5 | 81,8; 92,0 |
| 1 MiB, có qlog | 57,9 | 77,0 |

Netem không bỏ gói nào ở cả 12 lượt. Sau khi đã giữ giới hạn, vẫn còn những lần phía nhận chờ chunk tới 0,9–1,3 s (`chunk_wait.max_ms` trong `runs.jsonl`). Đó là một nguyên nhân khác, chẩn đoán ở `docs/design/quic-params.md` mục 4.

E3 và E5 truyền 20 MiB (21,0 MB), sát ngưỡng chặn. Ở 0% mất gói, goodput của chúng vẫn đạt mức đường truyền (khoảng 94 Mbit/s), nhưng chúng mắc lỗi ở mục dưới nên cũng bị chạy lại.

## Fsync của thanh tiến trình (E3, E5 và mọi batch trước đó)

**Nguyên nhân.** Cả hai bản croc vẽ thanh tiến trình bằng `github.com/schollz/progressbar/v3` v3.19.1. Sau mỗi lần vẽ, hàm `writeString` của thư viện gọi `Sync()` lên writer nếu writer là `*os.File`. Harness chuyển stdout/stderr của croc vào tệp trên ext4, nên cứ khoảng 100 ms (chu kỳ vẽ của croc) lại có một fsync, và fsync phải chờ journal của ext4 ghi xong. Thanh tiến trình được cập nhật từ chính các goroutine chuyển dữ liệu, trong lúc giữ khóa của nó. Vì vậy, khi journal chậm, cả sender lẫn receiver cùng đứng hình, và cùng chạy lại khi journal ghi xong. Trên terminal, `Sync()` thất bại ngay (cũng là trường hợp croc bật màu, khi writer không còn là `*os.File`), nên người dùng thật không gặp lỗi này, trừ khi họ chuyển stderr vào tệp.

**Dấu hiệu.**
- qlog của lượt `run03-100MiB-c32k-qlog` trong `../diag/20261214T104215Z-heldwb`: suốt 0,82 s, sender không gửi gì dù còn hạn mức flow control, receiver không đọc dữ liệu đã nằm trong bộ đệm, rồi cả hai chạy lại trong cùng một khung 20 ms.
- Probe đọc `/proc/<pid>/task/*/stat` và `stack` mỗi 10 ms trong 6 lượt `../diag/20261214T105042Z-stallprobe`: 993 mẫu sender/receiver ở trạng thái D tại `jbd2_log_wait_commit`, với ngăn xếp `ext4_sync_file < ext4_fc_commit < jbd2_complete_transaction`. Lượt `run03` có 5 lần chờ chunk từ 173 tới 307 ms, đều trùng các mẫu đó; goodput còn 89,3 Mbit/s so với 94,9–95,1 Mbit/s ở 5 lượt kia.
- Trong batch E5 cũ, ở 0% mất gói, có 6 trên 160 lượt đo có lần chờ chunk trên 150 ms, lâu nhất 1,53 s (baseline, N = 1).

**Sửa.** Log, mốc đo và profile của lượt đang chạy nằm trên tmpfs (`/dev/shm/croc-bench-run`), và đây cũng là thư mục làm việc của sender và receiver (`bench.py`, `RUN_TMP`; `diag.py`). Trên tmpfs, fsync không phải làm gì. Kiểm lại bằng 4 lượt `../diag/20261214T105806Z-tmpfslogs`: không còn mẫu D nào ở `jbd2_log_wait_commit`; goodput 95,20–95,22 Mbit/s; thời gian truyền dữ liệu 8 810–8 811 ms; lần chờ chunk lâu nhất 11–23 ms.

## Modern Standby và chạy pin (hai batch cuối)

**Chuyện gì xảy ra.** Nhật ký System của Windows (nguồn Kernel-Power; bản xuất ở `../host/power-events-20261214T070000Z-20261214T122000Z.json`, tạo bằng `benchmark/harness/host-power-events.ps1`):

| Giờ (UTC) | Sự kiện |
|---|---|
| 11:15:54 | 506: máy vào Modern Standby |
| 11:15:55 | 105: mất nguồn AC (`AcOnline = false`) |
| 11:15:55–11:16:31 | ra rồi vào lại standby ba lần (507, 506) |
| 12:05:15 | 507: máy ra khỏi standby |
| 12:06:19 | 105: có lại nguồn AC |

Thiết lập nguồn của máy không cho tự ngủ khi rảnh (`STANDBYIDLE` = 0 cả khi cắm điện lẫn khi chạy pin). Vì vậy lần vào standby này nhiều khả năng đến từ thao tác trên máy, như rút sạc hay gập máy, không đến từ hẹn giờ.

**Tác động lên lab.**
- Máy ảo WSL bị dừng suốt lúc standby, khoảng 49 phút. Khi chạy lại, đồng hồ của nó chậm hơn Windows 49 phút cho tới khi hv_utils chỉnh lại: lượt 63 của E6 ghi `realtime_step_ms` = 2 944 199.
- Lượt 62 của E6 bắt đầu lúc 11:15:50Z, 4 s trước lúc vào standby. Kiểm đồng hồ cũ coi lượt này là ổn, nhưng lúc nó kết thúc, đồng hồ WSL đã lệch Windows 4 163 ms (`host_offset_ms`), và goodput chỉ còn 72,2 Mbit/s.
- Khi máy thức dậy, `condor_master` khởi động lại (banner trong `/var/log/condor/MasterLog` lúc 12:05:25Z) và chạy lại `linux_kernel_tuning`, ghi `vm.dirty_bytes = 100000000` ("Changing FS_CACHE_DIRTY_BYTES from 0 to 100000000"). Giới hạn ghi đĩa mà harness giữ (mục *Giới hạn ghi đĩa*) mất từ lúc đó: 9 lượt cuối của E6 (63–71) và 7 lượt warm-up đầu của E2 có `writeback.ok = false`. Giới hạn được đặt lại bằng tay lúc 12:10:51Z, và chiến dịch dừng lúc 12:12:33Z.
- Lượt 64–66 của E6 chạy hoàn toàn bằng pin; lượt 67 bắt đầu 0,2 s sau khi có lại nguồn AC.

Theo cùng nhật ký, máy còn chạy pin hai lần sáng 14/12: 07:13:10–07:14:55Z và 07:31:12–08:03:34Z. Trong hai khoảng này chỉ có hai batch thử (`raw/PILOT2/20261214-071308`, `raw/PILOT2/20261214-074653`) và hai batch đã bỏ ở bảng trên (`E2-20261214-073536-stopped`, `E2-20261214-075152-fastclock`).

**Sửa.**
- Trước mỗi lượt, `bench.py` kiểm hai thứ mà nó giữ (`restore_holds`). Nếu giới hạn ghi đĩa đã bị ghi đè, nó đặt lại (`lab.writeback_reapply`). Nếu đồng hồ WSL lệch Windows quá 2 ms, nó chờ đồng hồ ổn định lại (`lab.clock_settle`). Việc đã làm được ghi vào trường `holds_restored` của lượt kế tiếp và của `batch.json`.
- Kiểm đồng hồ của mỗi lượt (`clock.ok`) giờ còn đòi đồng hồ WSL lệch Windows không quá 20 ms, cả lúc lượt bắt đầu lẫn lúc kết thúc (`host_offset_ms`). Theo điều kiện này, lượt 62 ở trên bị loại.
- Lượt đo nào kết thúc với đồng hồ hoặc giới hạn ghi đĩa bị xáo trộn thì được chạy lại ngay trong batch. Lượt chạy lại có số thứ tự từ 100 000 trở lên và trường `replaces` trỏ về lượt gốc; mỗi batch chạy lại tối đa 25% số lượt đo trong kế hoạch. Lượt gốc vẫn nằm trong `runs.jsonl`.
- `analyze.py` đọc `results/host/power-events-*.json` và loại mọi lượt nằm trong, hoặc cách chưa tới 5 s, một khoảng chạy pin hay standby. Lượt bị loại vì đồng hồ, giới hạn ghi đĩa hay nguồn điện không được tính vào cột đo lẫn cột thành công; chúng được liệt kê dưới bảng trong `summary.md`.
- Sau mỗi phiên đo, xuất sự kiện nguồn của Windows bằng `powershell -ExecutionPolicy Bypass -File benchmark\harness\host-power-events.ps1 -Since <giờ bắt đầu, UTC>`.

**Chưa làm.** Lab không cần HTCondor. Tắt `condor.service`, hoặc đặt `ENABLE_KERNEL_TUNING = FALSE` trong cấu hình HTCondor, sẽ bỏ hẳn nguồn ghi đè này. Harness không làm việc đó vì đây là dịch vụ của máy, không thuộc lab.

## Bộ nhớ của máy Windows (AC-6-lab)

**Chuyện gì xảy ra.** `AC-6-lab` (`benchmark/acceptance/acceptance.py`, hàm `ac6_lab`) bắt đầu lúc 13:32:18Z trên lab RTT 20 ms, 100 Mbit/s, không mất gói. Bước đầu là truyền trọn một tệp 5 GiB qua relay rồi so SHA-256 ở hai đầu. Tệp trong thư mục `AC-6-lab-20261214T133218Z-host-memory/`:

- `large-sender.log`: sender gửi xong 100% sau 9 phút 3 giây.
- `large-receiver.log`: dòng cuối là receiver đang băm tệp đã nhận, ở 97%.
- `host-events.json`: nhật ký System và Application của Windows quanh lúc máy ảo WSL dừng (xuất bằng `Get-WinEvent`), và trạng thái bộ nhớ, đĩa của máy Windows ghi lúc 13:55:07Z.

| Giờ (UTC) | Sự kiện của Windows |
|---|---|
| 13:42:37.288 | System 26: hộp thoại "Virtual Memory Minimum Too Low", máy sắp hết bộ nhớ ảo |
| 13:42:40.985–13:42:41.036 | Application 1000: hai tiến trình của Windows bị lỗi (`svchost.exe_camsvc`, `NisSrv.exe`) |
| 13:42:41.317 | System 7031: dịch vụ Capability Access Manager dừng bất thường |
| 13:42:41.893–13:42:41.897 | System 234, 233 (Hyper-V VmSwitch): card mạng của máy ảo WSL bị gỡ, tức máy ảo đã dừng |
| 13:43:10.427 | System 233: card mạng của một máy ảo mới được tạo |

**Nguyên nhân.** Bộ nhớ của máy ảo WSL, kể cả page cache, là bộ nhớ Windows đã commit cho máy ảo. Linux chỉ trả về Windows những trang đã trống (free page reporting, có trong `dmesg`). Page cache không phải trang trống, và Linux chỉ bỏ nó khi chính máy ảo (11 825 MiB) thiếu bộ nhớ. Lượt 5 GiB đọc tệp nguồn ở sender, ghi tệp ở receiver rồi đọc lại để băm, nên page cache trong máy ảo tăng dần. Theo `host_state_after` trong `host-events.json`:

- giới hạn commit của Windows là 41,8 GB: RAM 23,7 GB cộng pagefile 18 454 MB;
- ổ C: chỉ còn 1,46 GB trống, nên pagefile (Windows tự quản lý) không lớn thêm được.

Khi máy ảo gần như trống, Windows và các ứng dụng đang mở đã giữ 31,9 GB commit (mẫu đầu tiên trong `host-memory-reclaim-test.txt`). Phần còn lại, khoảng 9,9 GB, ít hơn bộ nhớ của máy ảo.

**Kiểm chứng cơ chế** (`host-memory-reclaim-test.txt`, chạy sau khi máy ảo khởi động lại):

| Bước | buff/cache trong máy ảo | `vmmemWSL` (private) | Commit của Windows |
|---|---|---|---|
| trước (13:45:57Z) | 1 308 MiB | 60 MB | 31,9 GB |
| đọc 2 GiB của tệp 5 GiB | 3 372 MiB | 4 161 MB | 35,7 GB |
| xả page cache lúc 13:46:23Z, đo lại lúc 13:47:03Z | 155 MiB | 942 MB | 32,5 GB |

Page cache chiếm commit của Windows chừng nào máy ảo còn giữ nó, và xả page cache thì Windows lấy lại phần đó trong khoảng 40 s. Mức tăng của `vmmemWSL` (khoảng 4,1 GB) lớn hơn lượng page cache tăng thêm (khoảng 2 GiB); bài kiểm này không tìm nguyên nhân của chênh lệch đó.

**Sau sự cố.** Khoảng 13:50–13:52Z, ổ gốc của WSL bị gắn lại ở chế độ chỉ đọc (`emergency_ro` trong `/proc/mounts`), `fdatasync` trả EIO, và vài lệnh thường (`wc`, `uptime`, `tail`) báo lỗi I/O. Điều này quan sát được trong phiên làm việc, không lưu thành tệp. Ổ gốc là tệp VHDX 23,33 GB nằm trên ổ C: lúc ấy gần đầy, nên nhiều khả năng tệp VHDX không lớn thêm được.

**Sửa.**

- Trong WSL2, trước mỗi lượt `bench.py` và trước mỗi lần truyền của `acceptance.py`, harness xả page cache (`lab.drop_page_cache`: `sync`, rồi `vm.drop_caches = 1`). Lượng page cache trước và sau được ghi vào trường `page_cache_drop` của lượt. Trên máy Linux thật thì không xả, vì ở đó page cache là bộ nhớ của chính máy, và xả thì mỗi lượt phải đọc dữ liệu từ đĩa, khiến đĩa thành một phần của phép đo. Khi đó `page_cache_drop` là null.
- Khi tạo và khi băm tệp dữ liệu, cứ mỗi 256 MiB `bench.py` lại bỏ các trang của tệp khỏi page cache (`bench.evict`, `posix_fadvise(POSIX_FADV_DONTNEED)`). `acceptance.py` băm bằng cùng hàm này.
- Lab và chiến dịch chuyển sang một máy Linux trên AWS (`docs/progress.md`, mục P7). Hai thay đổi trên chưa chạy được trên laptop, vì ổ gốc của WSL đã ở chế độ chỉ đọc. Chúng được chạy thử trên máy mới trước khi `AC-6-lab` chạy lại.

## Mất gói theo khối (E3, E5 ngày 14/12 và OPT1)

**Nguyên nhân.** Kernel chuyển nhiều gói UDP hoặc nhiều segment TCP trong một khối (GSO) và chỉ tách khối sau qdisc, tức sau netem. netem bốc thăm một lần cho cả khối và đếm một lần rơi. Lab đã tắt GSO, TSO và GRO trên giao diện, nhưng còn hai nguồn khối:

- relay của croc-quic tự giao khối GSO cho kernel, vì harness chỉ tắt GSO của quic-go ở hai client;
- TCP của kernel ghép hai segment một khối, cả khi TSO và GSO của giao diện đã tắt.

**Dấu hiệu.** Bộ đếm netem của từng lượt (`netem_leg2` trong `runs.jsonl`): số lần rơi chia cho tổng số gói, RTT 20 ms, N = 4, trung vị của 10 lượt.

| Batch | Mất gói đặt | croc TCP | croc-quic đầu | croc-quic sau đợt hai |
|---|---|---|---|---|
| E3 | 1 % | 0,50 % | 0,26 % | — |
| E3 | 5 % | 3,26 % | 1,46 % | — |
| OPT1 | 1 % | 0,49 % | 0,26 % | 0,16 % |
| OPT1 | 5 % | 3,33 % | 1,46 % | 1,35 % |

croc-quic gặp ít lần mất gói hơn croc TCP, nên các batch này có lợi cho croc-quic. Mất gói không phải nguyên nhân giảm tốc duy nhất: một lần rơi cả khối vẫn là một lần giảm cửa sổ tắc nghẽn, nên số lần rơi là đại lượng cần bằng nhau giữa hai hệ thống.

**Sửa.** Relay theo thiết lập GSO của điểm đo như hai client, và `gso_max_segs` của các giao diện lab bằng 1 khi offload tắt (`benchmark/harness/lab.py`, `set_offload`). `analyze.py` in tỉ lệ đo được cạnh tỉ lệ đặt. Sau khi sửa, trung vị ở mọi ô của E3 và E5 lệch dưới 12 % so với tỉ lệ đặt.

**Các thí nghiệm khác.** E1, E2, E4, E6, E7, E8 và OPT2 không đặt mất gói, nên không gặp lỗi này và được giữ lại. Ở chúng, "tắt GSO" nghĩa là tắt ở hai client; relay của croc-quic vẫn gửi theo khối GSO.
