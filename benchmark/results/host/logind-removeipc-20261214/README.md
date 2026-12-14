# systemd-logind xóa tệp mốc thời gian trong /dev/shm (máy chủ AWS, 14/12/2026)

## Hiện tượng

Trong batch E2 `raw/E2/20261214-153129`, 7 lượt truyền xong dữ liệu và kiểm SHA-256 đúng nhưng không có mốc thời gian nào: `marks_sender` và `marks_receiver` đều rỗng. Lượt không có mốc thì không tính được thời gian thiết lập, tổng thời gian hay goodput.

- 6 lượt là warm-up: #0, #2, #5, #17, #18, #21.
- 1 lượt là lượt đo: #27, baseline, RTT 50 ms, rep 0.

## Nguyên nhân

- **Mốc nằm ở đâu.** Mốc của mỗi lượt là hai tệp `t-snd.jsonl` và `t-rcv.jsonl` trong `RUN_TMP` (`/dev/shm/croc-bench-run`).
  - croc chạy dưới user `ubuntu` (`BENCH_USER`), nên hai tệp này thuộc `ubuntu`.
  - Log `snd.log` và `rcv.log` do harness tạo khi chạy bằng root, nên thuộc root.
- **logind dọn IPC.** Với `RemoveIPC=yes`, systemd-logind xóa mọi đối tượng IPC của một user thường khi user đó đăng xuất hoàn toàn, tức là khi phiên cuối cùng của user kết thúc. IPC ở đây gồm cả shared memory POSIX, tức các tệp trong /dev/shm (`logind.conf(5)`).
  - Đây là giá trị mặc định. `/etc/systemd/logind.conf` trên máy để nguyên dòng `#RemoveIPC=yes`.
- **Khi nào user `ubuntu` đăng xuất hoàn toàn.** Máy chạy systemd 259. Mỗi lần SSH vào tạo hai phiên: một phiên lớp `user` (tty) và một phiên lớp `manager` (user@.service).
  - Phiên `manager` bị xóa khoảng 10 s sau khi phiên `user` cuối cùng đóng (`UserStopDelaySec=10`, mặc định). Trong nhật ký, độ trễ này là 10,07–10,28 s ở cả 31 lần.
  - Đúng lúc phiên `manager` bị xóa, logind dọn IPC của `ubuntu`.
- **Dấu vết trong nhật ký.** Khi dọn, logind xóa hai tệp mốc của lượt đang chạy. Sau đó nó thử xóa thư mục và ghi `Failed to remove POSIX shared memory directory /dev/shm/croc-bench-run: Directory not empty`, vì hai log của root vẫn còn trong đó. Dòng này xuất hiện 19–41 ms sau mỗi lần xóa phiên `manager`, nên nó đánh dấu từng lần dọn.
- **Lần dọn không ảnh hưởng tới croc.** Tiến trình croc vẫn ghi vào tệp mốc đã mở, dù tệp đã bị xóa khỏi thư mục. Dữ liệu nhận ghi ở thư mục khác, nằm ngoài /dev/shm. Chỉ harness là không còn tệp mốc để đọc khi lượt kết thúc.
- **Các phiên SSH này dùng để làm gì.** Đó là các lần đăng nhập để theo dõi tiến độ chiến dịch.
- **Vì sao lab trên máy xách tay không gặp.** Chiến dịch ở đó chạy trong một phiên `wsl.exe` mở suốt, nên user không bao giờ đăng xuất hoàn toàn. Trong 1052 lượt của máy xách tay không có lượt nào mất mốc.

## Bằng chứng

`logind-journal.txt` là nhật ký của `systemd-logind` từ 14:50Z tới lúc lấy (dòng cuối lúc 15:45:49Z), lấy bằng:

```bash
journalctl -u systemd-logind --since "2026-12-14 14:50:00" --until "2026-12-14 15:50:00" \
    -o short-iso-precise --no-hostname --utc
```

Trong khoảng này phiên `manager` bị xóa 31 lần. 30 lần có dòng `Failed to remove…`. Lần còn lại, lúc 14:56:17Z, xảy ra trước lô PILOT, khi thư mục chưa có. Lô PILOT `raw/PILOT/20261214-145758` chạy xong lúc 14:58:46Z, trước lần dọn đầu tiên lúc 14:59:04Z. Các lần dọn trong 15:07–15:30Z rơi vào AC-6-lab và AC-8-lab, vốn không dùng /dev/shm.

9 lần dọn rơi vào batch E2. Khoảng của một lượt tính từ `started` của nó tới `started` của lượt kế tiếp trong `runs.jsonl`. Đối chiếu từng lần dọn với khoảng của lượt đang chạy:

| Lần dọn (UTC) | Lượt | Hệ thống | Loại | Lượt bắt đầu | Dọn sau khi bắt đầu | Mốc |
|---|---|---|---|---|---|---|
| 15:33:10.779 | #0 | baseline | warm-up | 15:33:06.912 | 3,9 s | mất |
| 15:33:35.024 | #2 | baseline | warm-up | 15:33:27.035 | 8,0 s | mất |
| 15:34:02.076 | #5 | quic | warm-up | 15:33:58.264 | 3,8 s | mất |
| 15:34:23.024 và 15:34:38.018 | #7 | baseline | warm-up | 15:34:22.576 | 0,4 s và 15,4 s | lượt hỏng vì lý do khác (dưới bảng) |
| 15:37:20.772 | #17 | quic | warm-up | 15:37:19.785 | 1,0 s | mất |
| 15:37:33.035 | #18 | quic | warm-up | 15:37:31.301 | 1,7 s | mất |
| 15:38:16.035 | #21 | quic | warm-up | 15:38:06.766 | 9,3 s | mất |
| 15:39:09.790 | #27 | baseline | **đo** | 15:39:07.003 | 2,8 s | mất |

- **Hai chiều đều khớp.** Mọi lượt mất mốc đều có một lần dọn trong khoảng của nó, và mọi lần dọn trong batch đều rơi vào một lượt mất mốc hoặc lượt #7.
- **Lượt #21.** Lần dọn tới 9,3 s sau khi lượt bắt đầu, lúc croc đã thoát (`wall_s` 9,126 s). Nhưng harness chỉ đọc mốc sau khi băm xong tệp nhận, nên tệp mốc đã bị xóa trước khi được đọc.
- **Lượt #7 hỏng vì lý do khác.** Lượt này là warm-up của baseline ở RTT 300 ms và kết thúc vì hết giờ. Receiver dừng với `local discovery failed: read tcp …:9009: i/o timeout`.
  - Đó là lỗi của croc v11.7.2. Sau khi vào relay, receiver hỏi sender địa chỉ LAN qua relay (`requestLocalIPs` trong `src/croc/croc.go`), và lần đọc câu trả lời bị hết giờ.
  - Lỗi này không dính tới /dev/shm. Lượt hỏng vẫn được giữ trong dữ liệu và không được tính, như mọi lượt hỏng khác.

## Cách sửa

- **Bật linger cho `ubuntu`.** Lệnh là `loginctl enable-linger ubuntu`, chạy lúc 15:39:35Z (driver.log). Với linger, user manager của `ubuntu` chạy thường trực, nên user không bao giờ đăng xuất hoàn toàn. Từ đó nhật ký không còn dòng `Removed session` nào cho phiên `manager` (phiên 135 tạo lúc 15:39:35Z vẫn còn), và không lượt nào mất mốc nữa.
- **bench.py**
  - Lượt đo truyền xong dữ liệu mà mất mốc của một bên được coi là bị xáo trộn (`disturbed()`, lý do `timing`). Nó được chạy lại ở cuối batch, như lượt bị xáo trộn đồng hồ hay giới hạn ghi đĩa.
  - Khi bắt đầu, bench.py cảnh báo nếu logind đang chạy mà `BENCH_USER` không linger.
  - batch.json ghi lại `bench_user_linger`.
- **Hàng đợi `cq-queue`.** Hàng đợi bật linger cho `BENCH_USER` mỗi khi khởi động.
- **analyze.py.** Lượt mất mốc bị loại khỏi mọi chỉ số, kể cả CPU-giây vốn không cần mốc, để mọi chỉ số của một ô dùng cùng một tập lượt. Bảng tóm tắt liệt kê các lượt này dưới mục *Lượt bị loại vì máy chủ xóa tệp mốc thời gian*.
- **Lượt #27.** Batch E2 đang chạy dùng bench.py cũ, nên không tự lặp lại lượt này. Khi driver chạy xong, hàng đợi thấy E2 còn một lượt cần lặp lại và chạy tiếp batch bằng `bench.py --resume`. Lượt lặp lại mang `replaces: 27`.
