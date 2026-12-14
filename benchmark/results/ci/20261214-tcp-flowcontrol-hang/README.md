# `go test ./src/tcp/` treo vì flow control của QUIC (14/12)

Lần chạy CI cuối (AC-1, `../20261214-131544/`) bị chậm lại vì `go test ./src/tcp/` thỉnh thoảng treo. Thư mục này giữ bằng chứng về nguyên nhân và về cách sửa.

## Lỗi

`TestLargeDataTransfer` (`src/tcp/tcp_test.go`) là test có sẵn của croc gốc. Nó gửi một message 1 MiB qua relay bằng `c1.Send`, và chỉ gọi `c2.Receive` sau khi `Send` trả về.

Chạy package `src/tcp` nhiều lần, mỗi lần một tiến trình (`-count=1`), với một tải phụ chạy song song (`tcp_loop.sh`):

| Tệp | Kết quả |
|---|---|
| `loop-before.txt` | lượt 1–4 qua trong 8–11 s; lượt 5 hết giờ sau 118 s (giới hạn `-timeout 120s`) |
| `loop-after.txt` | sau khi sửa: 15/15 lượt qua, 8–11 s mỗi lượt |

Không dùng `-count=20` được: `TestTCP` và `TestTCPctx` cùng nghe trên cổng cố định 8381 và để relay chạy tiếp, nên từ lần lặp thứ hai relay đã có sẵn và bị từ chối. Đây là cách viết test của croc gốc, không do croc-quic gây ra.

**Log của lượt treo không còn.** Bản dump goroutine của lượt 5 (`GOTRACEBACK=all`) được đọc trong phiên làm việc rồi bị xóa bởi `rm -f` ở đầu lần chạy thứ hai của vòng lặp. Trong bản dump đó, goroutine của test đứng trong `SendStream.write` với message 1 MiB, còn goroutine chép dữ liệu của relay đứng khi ghi 64 KiB sang stream của `c2`. Vì nhận xét này không còn tệp để kiểm, cơ chế được dựng lại riêng bằng test ở mục dưới.

## Cơ chế

Qua TCP, bộ đệm socket của hai chặng (vài MiB nhờ tự điều chỉnh) nuốt trọn 1 MiB trước khi phía nhận đọc. Qua QUIC, một stream chỉ giữ được lượng dữ liệu mà flow control cho phép:

- cửa sổ nhận ban đầu 512 KiB cho mỗi stream và mỗi kết nối, ở cả hai chặng (`src/quictransport/params.go:84-87`);
- relay đọc từ chặng 1 vào bộ đệm 64 KiB (`relayCopyBufferSize`, `src/tcp/tcp.go:893`). Khi chặng 2 hết cửa sổ, lần ghi của relay đứng lại cùng phần dữ liệu đó;
- quic-go v0.66.0 chỉ nới cửa sổ khi bên đọc đã đọc thêm ít nhất 25% cửa sổ kể từ lần nới trước (`flow_controller_base.go:35-39`, `WindowUpdateThreshold = 0.25`). Cửa sổ chỉ tự tăng gấp đôi khi hơn nửa cửa sổ được đọc trong khoảng 4·tỷ lệ·SRTT (`flow_controller_base.go:54-75`); trên loopback, SRTT nhỏ tới mức điều kiện này hiếm khi đạt.

Khi `c2` không đọc, cả hai chặng giữ được khoảng 512 KiB (chặng 2, không được nới) + 64 KiB (relay) + 384–512 KiB (chặng 1, tùy lần nới cuối rơi vào đâu) = 960–1088 KiB. Message 1 MiB cộng 8 byte header của croc (`src/comm/comm.go`) nằm đúng trong khoảng này. Vì vậy `Send` có khi trả về, có khi đứng mãi.

## Dựng lại cơ chế

`zz_flowcontrol_repro_test.go.txt` là một test tạm. `flowcontrol_repro.sh` chép nó vào `src/tcp/`, build `tcp.test`, xóa ngay tệp test khỏi `src/tcp/` (và xóa lại khi script kết thúc), rồi chạy mỗi lượt trong một tiến trình riêng. Mỗi lượt, `c1` gửi một message trong lúc `c2` chưa đọc:

- nếu `Send` trả về trong 5 s, ghi `returned_without_reader`;
- nếu không, `c2` bắt đầu đọc, và test ghi `Send` xong sau bao lâu (`blocked_5s_then_completed_after_reading`).

Kết quả lúc 13:24:58–13:25:29Z, go1.27.5 (`repro-sequential-send.txt`):

| Kích thước message | Lượt | `Send` trả về khi chưa ai đọc | Bị chặn tới khi `c2` đọc |
|---|---|---|---|
| 512 KiB | 3 | 3 (sau 1–2 ms) | 0 |
| 1 MiB | 12 | 9 (sau 4–5 ms) | 3 (xong 3 ms sau khi `c2` đọc) |
| 2 MiB | 3 | 0 | 3 (xong 6–7 ms sau khi `c2` đọc) |

Không lượt nào cần tới giới hạn 10 s mà test dành cho `Send` sau khi `c2` đã đọc. Vậy message bị chặn vì không ai đọc, không vì lỗi nào khác. 1 MiB nằm sát ngưỡng nên chỉ thỉnh thoảng bị chặn, khớp với tần suất treo ở `loop-before.txt`.

Bản `flowcontrol_repro.sh` ở đây khác bản đã chạy ở đúng hai dòng: nó tìm tệp test cạnh chính nó (đuôi `.go.txt`, để `go vet ./...` không biên dịch tệp này) và mặc định ghi log vào `/tmp`. Đường dẫn repo trong script là của máy đo. Chạy: `bash flowcontrol_repro.sh [tệp-log]` trong WSL, với user thường.

## Cách sửa

Trong `TestLargeDataTransfer`, `c1.Send` chạy trong một goroutine, song song với vòng `c2.Receive`. Test kiểm lỗi của `Send` sau khi đã nhận xong. Bước chờ relay khởi động (`PingServer`, tối đa 5 s) thay cho lần `time.Sleep(100 ms)` cũ, và lỗi kết nối được báo bằng `t.Fatal`.

Mẫu bị chặn là: một bên gửi một message lớn hơn khoảng 1 MiB và bên kia chỉ đọc sau khi lần gửi đó xong. Trong CI `../20261214-131544/`, mọi test truyền đầu-cuối của `src/croc` đều qua, kể cả 1.000 tệp, resume và 10 phiên đồng thời. Phần nghiệm thu 5 GiB trong lab ở `../../acceptance/AC-6-lab/`.
