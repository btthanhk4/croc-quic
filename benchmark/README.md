# Benchmark: croc v11.7.2 (TCP) và croc-quic (QUIC)

Thư mục này chứa đủ thứ để đo lại từ đầu: cấu hình thí nghiệm, script sinh dữ liệu, bản vá đo cho bản gốc, phòng lab mạng, harness, phân tích và biểu đồ. Dữ liệu thô của các lần đo đã chạy cũng nằm ở đây. Kết quả và cách đọc chúng ở `docs/report.md`.

## Bố cục

| Đường dẫn | Nội dung |
|---|---|
| `configs/E1.json` … `E8.json` | điểm làm việc, số lượt warm-up/đo, seed, giả thuyết; trường `estimate` do harness ghi lại trước mỗi batch. `PILOT*.json` là các lượt thử harness |
| `datasets/make_datasets.py` | sinh trước dữ liệu thử (tùy chọn). Kho không chứa tệp dữ liệu nào |
| `baseline-patch/` | bản vá chỉ-đo cho croc v11.7.2 và hướng dẫn áp |
| `harness/lab.py` | lab 3 nút bằng network namespace, netem, kiểm RTT, giữ đồng hồ |
| `harness/bench.py` | chạy một thí nghiệm: kế hoạch, kiểm môi trường, các lượt đo, ghi dữ liệu thô |
| `harness/campaign.sh` | chạy nhiều thí nghiệm liên tiếp, giữ đồng hồ suốt chiến dịch |
| `harness/server-driver.sh` | driver đã chạy trên máy lab AWS: AC-6-lab, AC-8-lab rồi cả chiến dịch, trong lúc tạm dừng relay công khai, Docker và các timer định kỳ của máy |
| `harness/server_queue.py`, `harness/server-queue.jobs`, `harness/cq-queue.service` | hàng đợi việc của máy lab AWS: chạy lần lượt các việc trong danh sách, bỏ qua việc đã có kết quả đầy đủ, tự chạy tiếp sau khi máy khởi động lại |
| `harness/build-binaries.sh` | build `croc-baseline` và `croc-quic` cho harness |
| `harness/devca.sh` | CA thử nghiệm cho relay trong lab (chế độ tin `--ca-cert`) |
| `harness/source_manifest.py` | ghi trạng thái mã nguồn của một bộ binary: SHA-256 từng tệp đầu vào của `go build` và của hai binary (`results/build/`) |
| `harness/diag.py`, `harness/stall_probe.py` | chẩn đoán: chạy croc-quic ở một điểm vận hành, có qlog; lấy mẫu PSI, thời gian chờ CPU, lỗi UDP và stack của luồng mỗi 10 ms (`results/diag/`) |
| `harness/host-power-events.ps1` | xuất nhật ký nguồn điện của Windows: chạy pin, Modern Standby (`results/host/`) |
| `analysis/analyze.py` | thống kê: median, CI bootstrap, so sánh A/B |
| `analysis/plots.py` | biểu đồ PNG từ kết quả thống kê |
| `analysis/qlog_summary.py`, `analysis/stall_report.py` | tóm tắt qlog theo khung 100 ms; tóm tắt mẫu của `stall_probe.py` theo lượt |
| `acceptance/acceptance.py` | nghiệm thu trong lab: AC-2 … AC-5, AC-6-lab, AC-8-lab |
| `acceptance/quic_pcap_check.py` | kiểm các pcap của AC-2 theo RFC: chỉ QUIC v1, Initial của client ≥ 1200 byte, giới hạn khuếch đại 3×, không 0-RTT |
| `ci/run-ci.sh` | AC-1: gofmt, vet, staticcheck, build, test, race |
| `results/raw/<EXP>/<batch>/` | dữ liệu thô của từng batch |
| `results/processed/<EXP>/` | `summary.json`, `summary.md` |
| `results/acceptance/`, `results/ci/` | bằng chứng nghiệm thu và log CI |
| `results/build/` | mã nguồn đã build ra từng bộ binary đo |
| `results/invalid/` | các batch bị loại, kèm lý do; `analyze.py` không đọc thư mục này |
| `results/diag/`, `results/clock/`, `results/host/` | các lần chẩn đoán, bằng chứng về đồng hồ WSL, nhật ký nguồn điện của máy |
| `results/deploy/` | các lần triển khai thử relay: script, log (đã che IP và mật khẩu), kết quả truyền qua relay |
| `plots/<EXP>/` | biểu đồ |

Đặc tả gọi chung các script là `benchmark/scripts/`. Ở đây chúng được tách theo vai trò thành bốn thư mục `harness/`, `analysis/`, `acceptance/` và `ci/`.

## Yêu cầu

- Linux, chạy với quyền root. Thông số đầy đủ của máy được ghi vào `batch.json` của mỗi batch (`environment`). Lab đã chạy trên hai máy:
  - Ubuntu 24.04 trên WSL2 (laptop, kernel 6.18, 8 vCPU, 11,8 GB RAM): mọi batch đo ở đây đã bị loại (`results/invalid/README.md`);
  - Ubuntu 26.04.1 trên EC2 m7i-flex.large (kernel 7.0, 2 vCPU là hai luồng của cùng một nhân, 7,6 GiB RAM): nơi chạy chiến dịch.
- `iproute2` (ip, tc với netem), `systemd-run`, `setpriv`, `iperf3`, `ping`, `openssl`, `nft`, `tcpdump`, `ss`, Python 3 (thư viện chuẩn).
- Go 1.27.5 để build. `analysis/plots.py` cần thêm matplotlib.
- Trên máy có systemd-logind, user chạy croc (`BENCH_USER`) phải được linger: `sudo loginctl enable-linger <user>`.
  - Nếu không, mỗi khi phiên đăng nhập cuối cùng của user đó kết thúc (ví dụ một lần SSH vào xem tiến độ), logind xóa các tệp của user trong /dev/shm, gồm cả mốc thời gian của lượt đang chạy (`RemoveIPC=yes`, mặc định).
  - `bench.py` cảnh báo khi user không được linger. Hàng đợi `cq-queue` tự bật linger.
  - Bằng chứng ở `results/host/logind-removeipc-20261214/README.md`.
- Bản gốc croc v11.7.2 đặt cạnh repo này (`../croc-v11.7.2`) và đã áp `baseline-patch/`.

## Chạy

```bash
# 1. Build hai binary (user thường, không phải root)
benchmark/harness/build-binaries.sh            # -> ~/bench/bin/croc-baseline, croc-quic

# 2. Xem kế hoạch và ước tính thời gian của một thí nghiệm
sudo python3 benchmark/harness/bench.py --exp E2 --plan

# 3. Chạy một thí nghiệm, hoặc cả chiến dịch
sudo python3 benchmark/harness/bench.py --exp E2
sudo benchmark/harness/campaign.sh E2 E3 E5 E6 E7 E4 E8 E1

# 4. Thống kê và biểu đồ
python3 benchmark/analysis/analyze.py E2 E3    # mặc định batch mới nhất; --batch all|<stamp>
python3 benchmark/analysis/plots.py E2 E3

# 5. Nghiệm thu mạng và CI
sudo python3 benchmark/acceptance/acceptance.py AC-2 AC-3 AC-4 AC-5
python3 benchmark/acceptance/quic_pcap_check.py
sudo python3 benchmark/acceptance/acceptance.py AC-6-lab AC-8-lab   # 5 GiB, khoảng 30 phút
benchmark/ci/run-ci.sh
```

Biến môi trường của harness:

| Biến | Mặc định | Ý nghĩa |
|---|---|---|
| `BENCH_USER` | `thanhbt` | user không đặc quyền chạy croc trong lab |
| `BENCH_WORK` | `/home/$BENCH_USER/cqbench` | dữ liệu thử, chứng chỉ lab, thư mục nhận |
| `BENCH_BASELINE_BIN`, `BENCH_QUIC_BIN` | `/home/$BENCH_USER/bench/bin/…` | hai binary |
| `CAMPAIGN_LOG` | `/root/logs/campaign.log` | log của `campaign.sh` |
| `EXP_TIMEOUT` | `6h` | giới hạn mỗi thí nghiệm trong chiến dịch |

| `CLEAN_DATASETS` | `0` | `1`: `campaign.sh` xóa dữ liệu thử của mỗi thí nghiệm khi nó xong, cho máy ít đĩa; dữ liệu sinh lại được đúng từng byte |
| `BENCH_SHARED_CPU_MBIT` | `100` | khi các nút dùng chung CPU, tốc độ trần dùng để tính thời gian chờ tối đa của một lượt |

Dưới WSL, phải giữ phiên `wsl.exe` đã khởi động chiến dịch mở cho tới khi xong. Distro tắt vài giây sau khi phiên cuối cùng đóng, và mọi tiến trình trong đó dừng theo. Nếu bị ngắt, chạy lại đúng lệnh cũ. `bench.py --resume` sẽ chạy tiếp batch dở dang khi binary (SHA-256) và cấu hình giống lúc batch bắt đầu.

Trên máy lab AWS, mọi việc chạy dưới systemd, không phụ thuộc phiên SSH. Chiến dịch được khởi động bằng một service tạm thời:

```bash
sudo systemd-run --unit cq-driver -p RuntimeMaxSec=36h /bin/bash /home/ubuntu/driver.sh   # driver.sh = harness/server-driver.sh
```

Sau đó, mọi việc được xếp vào hàng đợi `cq-queue.service`. Đây là service được enable, nên nó chạy lại sau mỗi lần máy khởi động. Cách cài nằm ở đầu `harness/cq-queue.service`.

```bash
sudo cq-queue status                  # việc nào xong, đang chạy, còn lại; ước tính thời gian
sudo tail -f /root/logs/queue.log     # nhật ký hàng đợi; log từng việc ở /root/logs/queue-<việc>.log
sudoedit /etc/cq-queue/jobs           # thêm việc vào cuối; hàng đợi đang chạy sẽ đọc lại danh sách
sudo systemctl stop cq-queue          # dừng; batch dở dang chạy tiếp khi hàng đợi chạy lại
```

Hàng đợi chạy từng việc một, theo thứ tự trong danh sách, và bỏ qua việc đã có kết quả đầy đủ trên máy này. Định nghĩa "đầy đủ" ở docstring của `server_queue.py`. Hàng đợi chờ khi `cq-driver` hay một lần chạy lab khác đang chạy. Trong lúc chạy việc, nó dừng relay công khai (`croc-quic.service`), Docker, các timer định kỳ (apt, sysstat, logrotate, man-db, fstrim…) và hoãn auto-refresh của snap, để không cái nào chạy chen vào lượt đo. Khi xong, nó bật lại những gì đã dừng, kể cả khi bị dừng giữa chừng (trừ SIGKILL; khi đó lần chạy sau sẽ bật lại). Driver cũng tự dừng và bật lại các dịch vụ như vậy. Log ở `/root/logs/driver.log`, `/root/logs/campaign.log`, `/root/logs/queue.log`.

## Lab

```text
cq-snd [va-snd 10.10.1.1] ==net-a== [va-rly 10.10.1.2] cq-rly [vb-rly 10.10.2.2] ==net-b== [vb-rcv 10.10.2.1] cq-rcv
```

- **Cách ly:** ba namespace. Relay không chuyển tiếp IP, nên sender và receiver chỉ gặp nhau qua relay. Mỗi nút chạy trong một systemd scope có `MemoryMax=2G`.
- **CPU:** trên máy có từ 8 CPU, mỗi nút có 2 CPU riêng (snd 2–3, rly 4–5, rcv 6–7). Trên máy ít CPU hơn, như máy lab AWS, ba nút dùng chung mọi CPU (`lab.NODE_CPUS`, ghi vào `environment.node_cpus`). Khi đó CPU có thể là giới hạn của lượt đo, nhất là với QUIC, vốn mã hóa trong tiến trình và có relay giải mã rồi mã hóa lại. Mỗi lượt ghi phần CPU của cả máy (`host_cpu`: bận, iowait, steal), và `analyze.py` đánh dấu những ô có trung vị bận ≥ 90%.
- **Trễ:** netem `delay RTT/4` trên cả bốn chiều đi ra. Timer netem và softirq của veth thêm khoảng 50 µs mỗi chặng, nên `lab.calibrate()` chỉnh trễ từng chặng: mỗi bước trừ đi một phần tư sai số, tối đa 4 bước, tới khi RTT đo bằng ping nằm trong ±5% giá trị danh định.
- **Mất gói và băng thông:** chỉ đặt trên chân relay → receiver. Hàng đợi netem `limit 25000` gói.
- **Kiểm tra trước mỗi điểm làm việc:** ping, iperf3 TCP và UDP trên chân bị định hình, bộ đếm tc. Kết quả ghi vào `batch.json` (`verification`).

### Đồng hồ

Dưới WSL2 có hai tác tử đồng bộ giờ tranh nhau chỉnh đồng hồ kernel:

- chronyd của distro hệ thống WSL, theo đồng hồ PTP của Hyper-V;
- systemd-timesyncd của Ubuntu, theo NTP.

Kết quả là CLOCK_REALTIME bị lùi khoảng 0,5 s mỗi ~32 s, còn CLOCK_MONOTONIC (đồng hồ của netem, TCP và quic-go) chạy nhanh 1,5–1,8%. Vì vậy harness:

- **trong suốt chiến dịch:** che (mask) timesyncd và chờ tới khi MONOTONIC chạy đúng tốc độ RAW (`lab.py clock-hold`; trả lại bằng `clock-release`);
- **khi đo:** lấy mốc thời gian bằng CLOCK_MONOTONIC_RAW;
- **sau mỗi lượt:** ghi lại một lần kiểm đồng hồ (`clock` trong `runs.jsonl`). Lượt nào có `clock.ok = false` bị `analyze.py` loại khỏi thống kê và liệt kê riêng.

Trên máy EC2, chronyd giữ đồng hồ theo Amazon Time Sync (169.254.169.123). systemd-timesyncd có cài nhưng không chạy, nên việc che nó không đổi gì. Harness vẫn chờ MONOTONIC chạy đúng tốc độ RAW và vẫn kiểm đồng hồ sau mỗi lượt. Phép so với đồng hồ PTP của Hyper-V (`host_offset_ms`, ngưỡng 2 ms ở mục dưới) chỉ có dưới WSL2; trên EC2 nó là null.

Chi tiết và số đo ở `docs/progress.md`.

### Những thứ khác harness giữ trong lúc đo

Mỗi mục dưới đây sửa một lỗi đo đã gặp. Bằng chứng ở `results/invalid/README.md`.

- **Giới hạn ghi đĩa:** `lab.py writeback-hold` giữ `vm.dirty_ratio`/`vm.dirty_background_ratio` ở mặc định của kernel trong suốt batch. Với `vm.dirty_bytes` mà HTCondor đặt trên máy đo, mỗi nút 2 GiB chỉ giữ được khoảng 18 MB trang bẩn. Mỗi lượt ghi giới hạn còn được giữ hay không (`writeback`).
- **Log trên tmpfs:** stdout/stderr, mốc đo và profile của mỗi lượt nằm ở `/dev/shm/croc-bench-run` (`BENCH_RUN_TMP`), cũng là thư mục làm việc của croc. Thanh tiến trình của cả hai bản croc gọi fsync sau mỗi lần vẽ khi stderr là tệp; trên ext4, việc này làm cả hai bên đứng hình.
- **Trước mỗi lượt:** đặt lại giới hạn ghi đĩa nếu nó đã bị ghi đè, và chờ đồng hồ ổn định lại nếu nó lệch đồng hồ Windows quá 2 ms (`holds_restored`).
- **Lượt bị xáo trộn:** lượt đo được chạy lại ở cuối kế hoạch khi nó kết thúc lúc đồng hồ hoặc giới hạn ghi đĩa không còn được giữ, hoặc khi nó truyền xong dữ liệu nhưng mất tệp mốc thời gian của một bên. Lượt chạy lại có số thứ tự mới, và trường `replaces` trỏ về lượt gốc. Mỗi batch chạy lại tối đa 25% số lượt đo.
- **Sự kiện nguồn điện:** sau mỗi phiên đo, xuất nhật ký nguồn của Windows bằng `host-power-events.ps1`. `analyze.py` loại các lượt nằm trong, hoặc cách chưa tới 5 s, một khoảng chạy pin hay standby.
- **Page cache (chỉ trong WSL2):** trước mỗi lượt, harness xả page cache (`lab.drop_page_cache`; trường `page_cache_drop` của lượt). Page cache của máy ảo WSL là bộ nhớ Windows đã commit cho máy ảo, và lượt 5 GiB của `AC-6-lab` đã làm máy Windows hết bộ nhớ. Trên máy Linux thật thì không xả, và `page_cache_drop` là null. Ở cả hai nơi, tệp dữ liệu được bỏ khỏi page cache khi tạo và khi băm (`bench.evict`).

## Dữ liệu

Mỗi batch `results/raw/<EXP>/<YYYYMMDD-HHMMSS>/` có:

- `batch.json`: cấu hình và hash của nó, binary (đường dẫn, SHA-256, `git describe`), môi trường (kernel, CPU, điều khiển tắc nghẽn, bộ đệm socket, offload), lần giữ đồng hồ, kết quả kiểm tra từng điểm làm việc, qdisc sau batch. Nếu batch được chạy tiếp, mỗi đoạn được ghi trong `resumed`.
- `runs.jsonl`: một dòng cho một lượt, kể cả warm-up và lượt thất bại. Gồm các mốc T0–T6 thô của cả hai phía (`marks_sender`, `marks_receiver`, nano giây CLOCK_MONOTONIC_RAW), các chỉ số suy ra (`metrics`), thời gian chờ chunk (`chunk_wait`, cho H4), CPU-giây, byte qua relay, số gói netem bỏ, kiểm đồng hồ, kết quả kiểm hash.
- `runs.csv`: cùng dữ liệu, dạng bảng theo các cột đặc tả yêu cầu, cộng các cột đồng hồ. Tạo lại bằng `bench.py --csv <batch>`.
- `relay-*.log`: log của các relay.

Định nghĩa: setup = T3 − T0 (bên gửi); goodput = 8·S / ((T5 − T4)·10⁶) Mbit/s, với S là số byte tệp.

Hai giới hạn đã biết của cách đo:

- **RSS đỉnh của sender và receiver** (`peak_rss_kib`, lấy từ `wait4`) là cận trên, không phải số đo chính xác. Tiến trình được fork từ harness Python, nên `ru_maxrss` không bao giờ nhỏ hơn mức của bản fork đó (khoảng 30 MiB). RSS của relay thì đúng: đọc `VmHWM`, đặt lại trước mỗi lượt. AC-8 được đo riêng (xem `docs/progress.md`).
- **CPU-giây của sender và receiver** gồm cả phần nhỏ của `systemd-run`, `ip netns exec`, `setpriv` và `env` chạy trước khi `exec` croc. Phần này như nhau ở hai hệ thống.

## Dữ liệu thử

Mỗi tệp là keystream AES-256-CTR khóa theo `"<seed>:<workload>:<tệp>"`, nên cùng một lệnh luôn sinh ra cùng các byte, và các byte này không nén được. Cú pháp workload:

| Cú pháp | Nghĩa |
|---|---|
| `100MiB` | một tệp |
| `100x1MiB` | N tệp cùng cỡ |
| `mixed:N:MIN:MAX` | N tệp, cỡ phân bố log-đều |
| `tree:DEPTH:FANOUT:FILES:SIZE` | cây thư mục |

`make_datasets.py --dry-run` liệt kê toàn bộ: khoảng 10 GiB cho E1–E8. Nếu sinh vào `$BENCH_WORK/data`, harness sẽ dùng lại thay vì sinh mới, vì cùng bố cục và cùng manifest (đã kiểm: manifest SHA-256 trùng khớp với bản harness tự sinh).
