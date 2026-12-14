# Tổng quan tài liệu: QUIC so với TCP qua hai bài báo nền cho Croc-QUIC

> Lập ngày 14/12/2026. Tài liệu nghiên cứu, không chứa kết quả đo của nhóm.

## 0. Phạm vi và quy ước

- **[P1]** Langley et al., SIGCOMM 2017: đã đọc toàn văn bản PDF do Google lưu trữ (mang số trang ACM 183–196).
- **[P2]** Zhang et al., WWW 2024: đã đọc toàn văn bản arXiv 2310.09423v2 (30/9/2024); mục, hình, bảng ghi theo bản này. Trang ACM Digital Library của cả hai bài trả lỗi 403, nên chưa đối chiếu với bản in của [P2].
- Vị trí trích: § là mục, Hình/Bảng là số trong chính bài báo. Số liệu giữ dạng gốc (dấu chấm thập phân) để dễ đối chiếu.
- Nhãn cho nội dung ngoài hai bài: *(RFC …)* là đã đọc trong văn bản RFC; *(quic-go: tệp:dòng)* là đã đọc trong mã nguồn quic-go thẻ v0.66.0; *(kiến thức nền, chưa trích từ bài)*; **Nhận định:** là đánh giá của người viết.

**Tóm tắt.** [P1] cho thấy lợi ích của QUIC chủ yếu nằm ở độ trễ thiết lập và ở khả năng chịu RTT cao, mất gói cao, đo bằng chỉ số của ứng dụng web; [P1] cũng ghi nhận QUIC tốn CPU hơn và có thể kém TCP trên mạng nhanh, RTT thấp. [P2] cho thấy ở 1 Gbps với RTT rất thấp, ngăn xếp QUIC chậm hơn tới 45.2% vì chi phí xử lý ở phía nhận. Không bài nào đo đúng kịch bản của nhóm (relay ở giữa, quic-go, 1 kết nối × N stream so với N kết nối TCP, mất gói ≥ 1%). H5 có cơ sở tài liệu mạnh nhất; H2, H3, H4 phải dựa chủ yếu vào thí nghiệm của nhóm.

---

## 1. [P1] Langley et al., "The QUIC Transport Protocol: Design and Internet-Scale Deployment"

**Thư mục.** A. Langley, A. Riddoch, A. Wilk, A. Vicente, C. Krasic, D. Zhang, F. Yang, F. Kouranov, I. Swett, J. Iyengar, J. Bailey, J. Dorfman, J. Roskind, J. Kulik, P. Westin, R. Tenneti, R. Shade, R. Hamilton, V. Vasiliev, W.-T. Chang, Z. Shi. 2017. In *Proceedings of SIGCOMM '17*, Los Angeles, CA, USA, 21–25/8/2017, tr. 183–196. ACM. DOI 10.1145/3098822.3098842.

**Vấn đề.** Giảm độ trễ của HTTPS và cho phép thay đổi tầng vận chuyển nhanh. §2 nêu bốn giới hạn của TLS/TCP: giao thức bị middlebox "đóng băng"; TCP nằm trong kernel nên chậm cập nhật; bắt tay tốn ít nhất 1 RTT cho TCP và thêm 2 RTT cho TLS; head-of-line blocking do bytestream của TCP.

**Phương pháp.**
- *Thiết kế (§3):* bắt tay mật mã gộp với bắt tay vận chuyển, 0-RTT khi kết nối lại (§3.1); nhiều stream trong một kết nối (§3.2); mỗi gói mang số mới kể cả khi truyền lại, ACK ghi độ trễ (§3.4); flow control ở mức stream và connection (§3.5); bản triển khai dùng Cubic (§3.6); Connection ID 64 bit (§3.7); mã C++ trong Chromium (§3.9).
- *Đánh giá (§4, §6.1):* thí nghiệm A/B ngẫu nhiên trên Chrome desktop và app Search, YouTube trên Android. Nhóm QUIC<sub>g</sub> (gồm cả người dùng không dùng được QUIC) và TCP<sub>g</sub> có kích thước bằng nhau. Đối chứng: HTTP/2 trên 1 kết nối TLS/TCP cho Search, HTTP/1.1 trên 2 kết nối cho video. Cả hai bên dùng Cubic có pacing; TCP Fast Open bật trên server. QUIC phiên bản 35, hơn một tỷ mẫu; Search đo 12–19/12/2016, video đo 19–26/1/2017.
- *Chỉ số:* độ trễ bắt tay đo tại server, 0-RTT tính là 0 ms (§6.2); Search Latency, Video Latency, Rebuffer Rate (§6.3–6.5); CPU của server (§6.7).

**Kết quả chính.**

| Kết quả | Số liệu như trong bài | Vị trí |
|---|---|---|
| Mức triển khai | hơn 30% lưu lượng egress của Google; ước tính 7% lưu lượng Internet | Tóm tắt; §1, Hình 2 |
| Giảm Search Latency | trung bình desktop 8.0%, mobile 3.6%; phân vị 99: 16.7%, 14.3%; mobile ở phân vị 1 và 5: −0.6, −0.3 (QUIC tệ hơn) | §1; Bảng 1 |
| Giảm Video Latency | trung bình desktop 8.0%, mobile 5.3% | Bảng 1 |
| Giảm Rebuffer Rate | trung bình desktop 18.0%, mobile 15.3%; phân vị 99: 18.5%, 8.7% | §1; Bảng 2 |
| Bắt tay | TLS/TCP tăng tuyến tính theo RTT, QUIC gần như phẳng; khoảng 88% lần bắt tay QUIC là 0-RTT; số còn lại vẫn nhanh hơn bắt tay TLS/TCP 2–3 RTT | §6.2, Hình 7 |
| Tỷ trọng của bắt tay | "well under 20%" của Search Latency và Video Latency | §6.2 |
| 0-RTT ngoài Search desktop | app Search 68% ("a 20% reduction" so với desktop); video desktop 85%; app YouTube 65% | §6.3; §6.4 |
| TCP bị giới hạn receive window | 4.6% kết nối video TCP được khảo sát, phần lớn ở mức 64 KB; giới hạn flow control ban đầu ở mức kết nối mà QUIC client quảng bá là 15MB | §6.5, Hình 11 |
| CPU của server | ban đầu khoảng 3.5 lần TLS/TCP, sau tối ưu khoảng 2 lần | §6.7 |
| Mạng rất nhanh | trên 100 Mbps và/hoặc RTT vài ms, QUIC có thể kém TCP | §6.8 |
| Khả năng đi qua mạng | 95.3% client video dùng được QUIC; 4.4% không dùng được (UDP bị chặn hoặc MTU quá nhỏ); 0.3% bị giới hạn tốc độ | §7.2 |

Theo quốc gia (§6.6, Bảng 3), tính bằng % mức giảm của QUIC<sub>g</sub> so với TCP<sub>g</sub>:

| Quốc gia | Min RTT TB (ms) | TCP Rtx TB (%) | Search Latency desktop / mobile | Rebuffer Rate desktop / mobile |
|---|---|---|---|---|
| Hàn Quốc | 38 | 1 | 1.3 / 1.1 | 0.0 / 10.1 |
| Mỹ | 50 | 2 | 3.4 / 2.0 | 4.1 / 12.9 |
| Ấn Độ | 188 | 8 | 13.2 / 5.5 | 22.1 / 20.2 |

**Nguyên nhân theo giải thích của tác giả.**
- Độ trễ giảm chủ yếu nhờ bớt vòng bắt tay, nhất là nhờ 0-RTT; lợi ích tăng theo RTT (§6.3, Hình 9).
- Loss recovery (§3.4) có thể góp phần ở RTT cao, vì RTT cao đi kèm mất gói nhiều. Đại lượng thay thế là tỷ lệ truyền lại của TCP: ở phân vị 50, 80, 90, 95 lần lượt là 0%, 2%, 8%, 18% (§6.3; chú thích Hình 10). Tác giả chỉ viết ở mức "We believe ... may also play a role".
- Rebuffer giảm vì: với 2 kết nối TCP, phát hiện mất gói chậm hơn (ACK của kết nối này không giúp kết nối kia, và có hai "đuôi" phục hồi); loss recovery của QUIC chịu mất gói tốt hơn; TCP bị receive window giới hạn, có thể do thiếu window scaling (§6.5).
- Mobile được lợi ít hơn. Khi đổi mạng, source-address token mất hiệu lực và client có thể gặp data center có server config khác; mỗi yếu tố chiếm khoảng một nửa mức giảm tỷ lệ 0-RTT (§6.3). App đã pre-warm kết nối (§6.4), và điện thoại bị giới hạn CPU (§6.8). QUIC tệ hơn ở phân vị thấp do các chi phí nhỏ, gồm chi phí lập lịch tiến trình vì chạy ở user space (§6.3).
- CPU có ba nguồn tốn chính: mật mã, gửi và nhận gói UDP, duy trì trạng thái QUIC. Tác giả giảm chi phí bằng ChaCha20 tối ưu thủ công, PACKET_RX_RING và cấu trúc dữ liệu thân thiện với cache (§6.7). Trên mạng rất nhanh, QUIC có thể kém TCP; tác giả cho là do giới hạn CPU của client và/hoặc bộ lập lịch của OS hay ứng dụng (§6.8).

**Hạn chế và mối đe dọa tính hợp lệ.**
- Tác giả tự nêu (§6.8): kết nối đã pre-warm không được lợi từ 0-RTT; mạng nhanh, độ trễ thấp, ít mất gói được lợi ít hoặc bị thiệt; mobile được lợi ít. Bài không có microbenchmark về loss recovery ở tầng vận chuyển (§6.2).
- **Nhận định:** đối chứng là TLS/TCP cho web, không phải truyền tệp lớn qua N kết nối; với video, QUIC còn dùng một biến thể mulTCP để công bằng ngang với 2 kết nối TCP (§3.6). Nhóm thí nghiệm tính cả người không dùng được QUIC (§6.1) nên hiệu ứng có thể bị pha loãng. RTT và mất gói chỉ là tương quan quan sát (Hình 10). Dữ liệu thuộc nội bộ Google nên không tái lập được; đối tượng là gQUIC phiên bản 35 (§1, §6.1).

**gQUIC trong [P1] so với IETF QUIC v1.** [P1] tự nói bài mô tả QUIC "pre-IETF" và IETF sẽ thay bắt tay mật mã bằng TLS 1.3 (§1, §8). Các khác biệt dưới đây đã đối chiếu với văn bản RFC:

| Khía cạnh | gQUIC trong [P1] | IETF QUIC v1 |
|---|---|---|
| Bắt tay | QUIC Crypto: CHLO → REJ (server config, chứng chỉ, source-address token) → CHLO đầy đủ → SHLO; 0-RTT nhờ server config đã cache (§3.1) | TLS 1.3; khi không mất gói, phần lớn kết nối mới xong trong 1 RTT; 0-RTT dựa trên TLS session ticket (RFC 9001 §1, §4.6) |
| Packet number | nằm ngoài phần mã hóa (§3.3) | được che bằng header protection (RFC 9001 §5.4) |
| Connection ID | 64 bit (§3.7) | dài thay đổi, tối đa 20 byte (RFC 9000 §17.2) |
| Stream ID | client dùng số lẻ, server dùng số chẵn (§3.2) | client dùng số chẵn, server dùng số lẻ; bit 0x02 phân biệt stream một chiều và hai chiều (RFC 9000 §2.1) |
| Chống hạ cấp phiên bản | danh sách phiên bản được đưa vào hàm dẫn xuất khóa (§3.1) | gói Version Negotiation không có cơ chế chống hạ cấp; việc này để cho các đặc tả sau (RFC 9000 §6.2, §21.12) |
| Reset | không mã hóa, không xác thực (§3.3, chú thích 5) | Stateless Reset có token (RFC 9000 §10.3) |
| ACK | tối đa 256 ACK block (§3.4) | ACK Range Count là số nguyên độ dài thay đổi (RFC 9000 §19.3) |
| Congestion control | Cubic (§3.6) | RFC mô tả bộ điều khiển kiểu NewReno, cho phép thuật toán khác như CUBIC; mỗi path có một bộ điều khiển (RFC 9002 §7) |
| FEC | thử XOR-FEC rồi gỡ bỏ đầu 2016 (§7.3) | RFC 9000 và RFC 9002 không có FEC |

Vì quic-go cài đặt IETF QUIC v1, không được mang các con số gắn với cơ chế của gQUIC (ví dụ tỷ lệ 0-RTT 88%) sang dự án. Những khác biệt chưa liệt kê ở đây, chẳng hạn chi tiết tự điều chỉnh flow control, cần đối chiếu RFC trước khi dùng.

---

## 2. [P2] Zhang et al., "QUIC is not Quick Enough over Fast Internet"

**Thư mục.** X. Zhang, S. Jin, Y. He, A. Hassan, Z. M. Mao, F. Qian, Z.-L. Zhang. 2024. In *Proceedings of the ACM Web Conference 2024 (WWW '24)*, Singapore, 13–17/5/2024, tr. 2713–2722. ACM. DOI 10.1145/3589334.3645323. Bản đã đọc: arXiv:2310.09423v2 [cs.NI] (v1 ngày 13/10/2023, v2 ngày 30/9/2024).

**Vấn đề.** Hiệu năng của ngăn xếp UDP+QUIC+HTTP/3 so với TCP+TLS+HTTP/2 trên mạng nhanh (trong bài là trên 500 Mbps, §8), và nguyên nhân gốc. Bài gọi tắt hai ngăn xếp là "QUIC" và "HTTP/2" (§1), nên đây là so sánh cả ngăn xếp chứ không riêng tầng vận chuyển.

**Phương pháp.**
- *Testbed (§3.1):* server Intel Xeon E5-2640, client Intel Core i7-6700, nối qua Ethernet 1 Gbps, cách 2 hop, chạy Ubuntu 18.04. Server là OpenLiteSpeed v1.7.15, xây trên LSQUIC. QUIC được đặt CUBIC, cũng là thuật toán mặc định của TCP trong OS. Bộ đệm UDP và TCP lớn hơn 10 lần BDP. Thu gói bằng tcpdump, giới hạn băng thông bằng tc.
- *Client và tải:* cURL và quic_client (§3.2); Chrome v102, Firefox v105, Edge v106, Opera v93 (§3.3); Pixel 5 trên 5G (§2). Tệp 50 MB–1 GB, lặp 20 lần mỗi kích thước (§3.2); video DASH 4K 20–200 Mbps với trace 4G/5G Lumos5G, lặp 20 lần (§4.1); 100 website Alexa host cục bộ, lặp 20 lần (§4.2).
- *Phân tích nguyên nhân (§5, Chromium v102):* loại trừ yếu tố (§5.1), phân tích trace gói (§5.2), profiling kernel và Chromium bằng perf (§5.3).

**Kết quả chính.**

| Kết quả | Số liệu như trong bài | Vị trí |
|---|---|---|
| Mức chậm lớn nhất | Chrome ở 1 Gbps: QUIC chậm hơn HTTP/2 45.2% | Tóm tắt; §1 |
| Client nhẹ | tương đương khi dưới khoảng 600 Mbps, trên mức đó QUIC kém tới 15.7%; so với cURL-HTTP/2, cURL-QUIC thấp hơn 7–16%, quic_client thấp hơn 8–12%; CPU của cURL-QUIC quanh 70% | §1; §3.2, Hình 1, 3 |
| Chrome | tụt từ khoảng 500 Mbps; throughput trung bình của QUIC chỉ đạt khoảng 478 Mbps; CPU gần 100% khi mới 200 Mbps | §1; §3.3, Hình 4–6 |
| Tải 1 GB bằng Chrome (TB 10 lần), HTTP/2 / HTTP/3 | thời gian (s): desktop 9.32 / 18.60 (+99%); Pixel 5 low-band 5G 37.11 / 78.65 (+112%); Pixel 5 mmWave 30.10 / 63.20 (+110%). CPU (%): 77.5 / 96.9; 121.55 / 161.77; 128.43 / 165.20 | §2, Bảng 1 |
| Tần số CPU | hạ tần số thì QUIC chỉ còn khoảng 200 Mbps, HTTP/2 vẫn trên 900 Mbps ở 1.60 GHz; với i7-10700 ở 4.80 GHz, QUIC đạt 530 Mbps | §3.3, Hình 7 |
| Trình duyệt khác | cả bốn trình duyệt đều chậm hơn và tốn CPU hơn khi bật QUIC; ví dụ CPU của Edge 28.4±3.9 / 81.1±7.7 (HTTP/2 / HTTP/3) | §3.3, Hình 8, Bảng 2 |
| Video và web | bitrate giảm tới 9.8% (Ethernet, 5G), trên 4G không khác đáng kể; PLT dài hơn trung bình 3.0%, ở phần đuôi hơn 50%, tối đa 74.9% | §4.1, Hình 9; §4.2, Hình 11 |
| Số gói nhận ở tầng vận chuyển | 744K với QUIC so với 58K với HTTP/2, không phải do truyền lại; gói QUIC đã đạt 1472 byte | §5.2 |
| RTT của gói (từ lúc gửi tới ACK đầu tiên) | 16.2 ms với QUIC so với 1.9 ms; ping giữa hai máy chỉ 0.23 ms | §5.2 |
| Sự kiện kernel | netif_receive_skb 231K / 15K; do_syscall_64 17K / 4K; copy_user_enhanced_fast_string 4K / 3K | §5.3 |
| Bật/tắt offload khi tải 1 GB | QUIC 18.60 / 18.82 s; HTTP/2 9.36 / 10.84 s | §5.3, Bảng 3 |
| User space của Chromium | QUIC 8.5 s, HTTP/2 4.1 s; riêng việc sinh ACK của QUIC mất 2.972 s | §5.3, Bảng 4 |
| Yếu tố đã loại trừ | iPerf: UDP 958, TCP 944 Mbps; trên Nginx-quic, QUIC còn chậm hơn 18%; cipher, pacing, PMTUD, macOS/Windows, tmpfs, HugePages đều không đổi kết luận | §5.1 |

**Nguyên nhân theo giải thích của tác giả.**
- *Nút cổ chai ở phía nhận:* client QUIC nhận nhiều gói hơn hẳn, và độ trễ từ gói dữ liệu tới ACK lớn (§1, §5.2). Tác giả còn nêu rằng server thường mạnh hơn client (§1).
- *Trong kernel:* với TCP, GRO gộp segment thành khối tới 64 KB; các triển khai QUIC được khảo sát không dùng UDP GRO, nên số lần gọi netif_receive_skb, số syscall và số lần sao chép giữa user và kernel đều tăng (§1, §5.2, §5.3).
- *Ở user space:* QUIC xử lý nhiều gói hơn, ACK sinh ở user space và thiếu delayed ACK; với HTTP/2, kernel sinh ACK và ACK thưa hơn nhờ delayed ACK và receive offload (§1, §5.3, Bảng 4).
- *Vì sao khó áp offload cho QUIC (§5.3):* UDP GSO/GRO chỉ gộp được chuỗi gói cùng độ dài, trong khi frame của các stream dài ngắn khác nhau; dồn nhiều datagram thành burst có thể gây mất gói và bất công bằng; có nhiều biến thể QUIC nên khó đưa xuống NIC.
- *Khuyến nghị (§6):* bật UDP GRO ở phía nhận; cải tiến GSO/GRO để hỗ trợ gói khác độ dài và có pacing; dùng delayed ACK theo draft ACK frequency; dùng recvmmsg thay cho recvmsg; nhận dữ liệu bằng nhiều luồng. Chạy n = 1, 2, 5, 10 tiến trình song song làm giảm thời gian tải, nhất là với QUIC, nhưng có thể gây bất công bằng; tác giả gợi ý coupled congestion control (Hình 12).

**Hạn chế và mối đe dọa tính hợp lệ.**
- Chỉ có một testbed LAN (2 hop, ping 0.23 ms); thí nghiệm tải tệp không giả lập RTT dài hay mất gói (§3.1, §5.2). Bài so sánh cả ngăn xếp: HTTP/3 với TLS 1.3 và HTTP/2 với TLS 1.2 (§5.1).
- Kết quả gắn với triển khai và phần cứng cụ thể: Chromium v102, LSQUIC, Nginx-quic, cURL (bài không nêu backend QUIC của cURL); CPU cố định 3.40 GHz, trừ thí nghiệm đổi tần số (§3.3). Cách đo CPU không đồng nhất: trên desktop chỉ đo network service, trên điện thoại đo cả tiến trình trình duyệt (§2).
- Bài có ba chỗ không nhất quán: §4.1 ghi ngưỡng khoảng 500 Mbps cho client nhẹ và khoảng 600 Mbps cho Chrome, ngược với §3.2–3.3; câu "QUIC lags behind HTTP/2 at each of the four stages" (§5.3) không khớp với Bảng 4 ở bước giải mã (QUIC 0.660 s, HTTP/2 0.814 s); thời gian của QuicChromiumPacketReader là 8.7 s trong văn bản nhưng 8.5 s trong Bảng 4.
- **Nhận định:** câu "none of the QUIC implementations have adopted it" (§5.3, về UDP GSO/GRO) chỉ đúng tại thời điểm nghiên cứu; quic-go v0.66.0 đã dùng UDP GSO (mục 4). Thí nghiệm song song (Hình 12) thay đổi cùng lúc số lõi CPU dùng để nhận và số bộ điều khiển tắc nghẽn, nên không tách được hai hiệu ứng.
- Theo danh mục tham khảo [28], [29] của bài, dữ liệu và mã được công bố trên Zenodo (10.5281/zenodo.10679638) và GitHub (Shawnxm/QUIC-not-Quick). Người viết chưa mở hai nguồn này.

---

## 3. Đối chiếu với giả thuyết H1–H6

| Giả thuyết | [P1] | [P2] | Mức bằng chứng |
|---|---|---|---|
| H1 thiết lập nhanh hơn | ủng hộ | không đề cập | trung bình; lợi ích lớn nhất trong bài đến từ 0-RTT |
| H2 RTT ≥ 50 ms, 4 stream ≥ 4 TCP | ủng hộ gián tiếp | cảnh báo giới hạn CPU từ khoảng 500–600 Mbps | yếu |
| H3 mất gói ≥ 1%, cwnd chung | ủng hộ tiền đề, chưa rõ chiều hiệu ứng | gián tiếp | yếu |
| H4 P95 stall, 4 stream < 1 stream | ủng hộ về cơ chế | không đề cập | yếu |
| H5 CPU/GiB cao hơn, nghẽn ở phía nhận | ủng hộ | ủng hộ mạnh | mạnh về định tính |
| H6 1 cổng UDP | ủng hộ cơ chế, cảnh báo UDP bị chặn | không đề cập | là tính chất thiết kế |

**H1, thời gian thiết lập.**
- *Ủng hộ:* bắt tay gộp ([P1] §3.1); độ trễ bắt tay của TLS/TCP tăng theo RTT, của QUIC gần như phẳng (§6.2, Hình 7). Với IETF QUIC, TLS 1.3 hoàn tất phần lớn kết nối mới trong 1 RTT (RFC 9001 §1), và stream được mở bằng cách gửi dữ liệu (RFC 9000 §2), không cần mở thêm kết nối như 4 kết nối dữ liệu TCP của croc.
- *Nghi vấn:* phần lớn lợi ích trong [P1] đến từ 0-RTT (khoảng 88%, §6.3), mà Croc-QUIC chưa chắc dùng; đối chứng của [P1] là TLS/TCP chứ không phải TCP trần cộng bắt tay ứng dụng; ở phân vị thấp QUIC có thể chậm hơn (Bảng 1, mobile: −0.6 và −0.3); bắt tay PAKE đầu-cuối vẫn chạy trên QUIC nên phần này không giảm. **Nhận định:** trước khi xác thực địa chỉ, server chỉ được gửi tối đa 3 lần số byte đã nhận (RFC 9000 §8.1), nên chuỗi chứng chỉ lớn ở relay có thể làm bắt tay tốn thêm một vòng.
- *Lab cần đo:* thời gian từ dial tới khi sẵn sàng truyền, tách thành (a) bắt tay vận chuyển, (b) PAKE và bắt tay ứng dụng, (c) mở kênh dữ liệu; quét RTT khoảng 0, 25, 50, 100, 200 ms; báo median và P95; nếu bật 0-RTT thì tách lần kết nối đầu và các lần lặp.

**H2, RTT ≥ 50 ms.**
- *Ủng hộ gián tiếp:* lợi ích của QUIC tăng theo RTT ([P1] §6.5, Hình 9); Ấn Độ (RTT 188 ms) được lợi nhiều nhất (Bảng 3); 4.6% kết nối TCP bị receive window giới hạn (Hình 11).
- *Nghi vấn:* [P1] không đo throughput ở tầng vận chuyển (§6.2), và video chỉ so với 2 kết nối TCP trong khi QUIC đã chỉnh kiểu mulTCP (§3.6). [P2] không có thí nghiệm RTT dài, nhưng cho thấy từ khoảng 500–600 Mbps CPU ở phía nhận chặn trần throughput của QUIC (§3.2–3.3); [P1] §6.8 cũng nêu rằng trên 100 Mbps QUIC có thể kém TCP. Như vậy ở 1 Gbps, H2 có thể sai vì CPU chứ không vì RTT.
- *Lab cần đo:* goodput theo RTT {50, 100, 200 ms} × băng thông {100 Mbps, 1 Gbps}, không mất gói; đặt rõ cửa sổ flow control của quic-go và bộ đệm TCP ≥ BDP rồi ghi lại ([P2] §3.1 dùng mức lớn hơn 10 lần BDP; mặc định của quic-go xem mục 4); ghi thuật toán congestion control của cả hai bên; ghi CPU theo từng lõi.

**H3, mất gói ≥ 1%.**
- *Ủng hộ tiền đề:* QUIC quản lý tắc nghẽn chung cho các stream ([P1] §8); mỗi path có một bộ điều khiển (RFC 9002 §7); Google phải dùng biến thể mulTCP để 1 kết nối QUIC công bằng ngang 2 kết nối TCP ([P1] §3.6). **Nhận định:** điều này ngầm cho thấy một cwnd chung kém hung hăng hơn nhiều cwnd độc lập.
- *Nghi vấn:* với 2 kết nối TCP, phát hiện mất gói chậm hơn, còn loss recovery của QUIC chịu mất gói tốt hơn ([P1] §6.5, §3.4), nên chưa rõ hiệu ứng ròng nghiêng về bên nào. Ở [P2] Hình 12, nhiều tiến trình QUIC song song tải nhanh hơn, nhưng các tiến trình này vừa dùng nhiều lõi CPU vừa có nhiều bộ điều khiển tắc nghẽn (§6).
- *Lab cần đo:* mất gói {0, 0.5, 1, 2, 5}% ở RTT 50 ms và băng thông thấp (ví dụ 100 Mbps) để CPU không phải yếu tố giới hạn. Các nhánh: TCP×4, QUIC 1 kết nối × 4 stream, QUIC 4 kết nối × 1 stream (đối chứng), thêm QUIC 1×1 và TCP×1. Ghi cwnd (qlog cho QUIC, `ss -ti` cho TCP), số lần truyền lại, CPU từng lõi. Nhánh 4×1 thay đổi cả số cwnd lẫn số goroutine xử lý gói (mục 4), nên cần số liệu CPU để tách hai hiệu ứng. Chạy cả khi bật và tắt GSO, vì burst có thể gây mất gói ([P2] §5.3).

**H4, P95 stall của chunk.**
- *Ủng hộ:* mất một gói UDP chỉ ảnh hưởng tới "those streams whose data was carried in that packet" ([P1] §3.2); với TCP, dữ liệu phía sau phải chờ phần bị mất được truyền lại (§2); Rebuffer Rate phụ thuộc độ trễ phục hồi mất gói (§6.5).
- *Nghi vấn:* [P1] so QUIC với TCP chứ không so 4 stream với 1 stream; một stream đọc chậm có thể chiếm hết bộ đệm của kết nối và chặn stream khác nếu không có giới hạn theo stream (§3.5); [P2] không đo vấn đề này. **Nhận định:** nếu phía nhận của croc ghi chunk theo một thứ tự chung, head-of-line blocking sẽ xuất hiện lại ở tầng ứng dụng.
- *Lab cần đo:* stall là khoảng cách giữa hai lần hoàn tất chunk liên tiếp, tính theo từng stream và cho cả phiên; báo P50, P95, P99; gắn stall với sự kiện mất gói lấy từ qlog; cố định cửa sổ flow control.

**H5, CPU.**
- *Ủng hộ:* CPU server của QUIC khoảng 3.5 lần, sau tối ưu khoảng 2 lần TLS/TCP ([P1] §6.7); trên 100 Mbps QUIC có thể kém TCP, tác giả cho là do CPU client và/hoặc bộ lập lịch (§6.8); [P2] §3 và §5: 744K so với 58K gói, sinh ACK ở user space mất 2.972 s (Bảng 4).
- *Nghi vấn:* không mang được tỷ lệ định lượng sang quic-go, vì quic-go viết bằng Go, có GSO và đọc gói theo lô (mục 4). [P2] Bảng 3 không chứng minh GSO/GRO vô ích, vì các triển khai được đo không dùng chúng.
- *Lab cần đo:* CPU-giây (user+sys) trên mỗi GiB ở sender, relay và receiver, tại 100 Mbps và 1 Gbps; bật/tắt GSO bằng `QUIC_GO_DISABLE_GSO=1`; ghi trạng thái offload của NIC (`ethtool -k`) cho cả hai nhánh như [P2] Bảng 3; số gói nhận ở tầng UDP/TCP và số syscall ([P2] §5.2–5.3); cố định tần số CPU ([P2] §3.3); dùng `perf` để tách phần mật mã, syscall và ACK. **Nhận định:** relay là điểm đáng đo nhất. Với TCP, relay chỉ chép byte; với QUIC, relay kết thúc hai kết nối nên phải giải mã rồi mã hóa lại mọi gói, và còn là phía nhận của chiều tải lên. [P1] §5.2 cũng ghi "There is no QUIC equivalent to a TCP-terminating proxy".

**H6, một cổng UDP.**
- *Ủng hộ:* kết nối được nhận diện bằng Connection ID thay cho 5-tuple, và load balancer định tuyến theo Connection ID ([P1] §3.3, §3.7); IETF QUIC giữ vai trò này của Connection ID (RFC 9000 §5.1).
- *Đánh đổi:* 4.4% client không dùng được QUIC và 0.3% bị giới hạn tốc độ ([P1] §7.2). Google luôn giữ đường lui TLS/TCP: chạy đua hai kết nối, trì hoãn TCP tối đa 300 ms (§3.8); Croc-QUIC bỏ hẳn TCP nên mất đường lui này. Ở quic-go, một Transport đọc socket bằng một goroutine duy nhất (mục 4), nên cổng duy nhất cũng là nơi dồn tải đọc gói.
- *Lab cần đo:* kiểm cấu hình bằng `ss -lunp` và `ss -ltnp`; thử khả năng đi qua các mạng thật mà croc sẽ dùng; đo CPU của goroutine đọc socket ở relay khi nhiều cặp truyền cùng lúc.

---

## 4. Ghi chú từ mã quic-go v0.66.0 (ngoài hai bài báo)

Người viết đọc mã nguồn thẻ v0.66.0 (commit d08d866), chưa chạy thử. Đường dẫn tính từ gốc repo.
- **Congestion control:** mỗi kết nối tạo một `congestion.NewRenoSender` (internal/ackhandler/sent_packet_handler.go:155, được gọi từ connection.go:322 và 459); thư mục internal/congestion không có Cubic. Như vậy mọi stream của một kết nối dùng chung một cwnd kiểu Reno, trong khi TCP trong [P2] §3.1 là CUBIC. Lab cần ghi `net.ipv4.tcp_congestion_control` và nên thêm một nhánh TCP Reno.
- **GSO và GRO:** GSO bật khi kernel từ bản 5 trở lên hỗ trợ UDP_SEGMENT, tắt được bằng biến môi trường `QUIC_GO_DISABLE_GSO` (internal/udp/conn_linux.go:74–90). Không có mã nào bật UDP_GRO (đã grep toàn bộ mã, trừ test). Trên Linux, gói được đọc theo lô 8 gói bằng `ReadBatch` (internal/udp/conn_linux.go:27, conn_oob.go:155). Trên Windows, quic-go dùng `basicConn`: đọc từng gói, không có GSO (internal/udp/conn_windows.go:14; conn.go:133–160). Do đó nên đo hiệu năng trên Linux.
- **ACK:** quic-go gửi ACK sau mỗi 2 gói ack-eliciting, hoặc chậm nhất sau max ack delay 25 ms (internal/ackhandler/received_packet_tracker.go:79–82). Đây đúng là khuyến nghị của RFC 9000 §13.2.2, và tương đương delayed ACK "mỗi 2 segment" của TCP. Vì vậy nhận xét "thiếu delayed ACK" của [P2] §5.3 không áp được nguyên vẹn cho quic-go. Chi phí ACK của quic-go vẫn cao hơn TCP ở hai chỗ. Thứ nhất, mỗi ACK được sinh và mã hóa ở user space rồi gửi thành một gói UDP riêng. Thứ hai, ở TCP, phía nhận gộp segment bằng GRO nên ACK còn thưa hơn nữa (kiến thức nền), trong khi quic-go không bật UDP GRO (mục GSO và GRO ở trên). Phần mở rộng ACK frequency, cho phép bên gửi xin bên nhận ACK thưa hơn, chưa có trong v0.66.0 (connection.go:528: "ACK_FREQUENCY is not supported yet").
- **Flow control mặc định:** cửa sổ stream ban đầu 512 KiB, tối đa 6 MiB; cửa sổ kết nối tối đa 15 MiB (internal/protocol/params.go:19–28); mặc định peer được mở tối đa 100 stream (params.go:34), đủ cho 1 stream điều khiển và 32 stream dữ liệu. Tính nhẩm: 6 MiB tương đương BDP của 1 Gbps × khoảng 50 ms, 15 MiB tương đương 1 Gbps × khoảng 126 ms. Vì vậy ở 1 Gbps, flow control mặc định có thể trở thành giới hạn khi kiểm H2.
- **Luồng xử lý:** mỗi kết nối chạy một goroutine `Conn.run` (server.go:876; transport.go:340–341), mỗi vòng xử lý tối đa 32 gói (connection.go:1015); mỗi Transport có một goroutine `listen` đọc socket (transport.go:427–429, 532).

---

## 5. Những điều KHÔNG suy ra được từ hai bài báo

- **Relay ở giữa.** Cả hai bài đo kết nối trực tiếp giữa client và server. Ở [P1], proxy REL chỉ chuyển tiếp gói UDP chứ không kết thúc QUIC (§5.2). Croc-QUIC có hai kết nối QUIC nối tiếp qua relay: hai lần bắt tay, hai vòng congestion control, và mã hóa từng chặng chồng lên mã hóa đầu-cuối PAKE. Không con số nào của hai bài áp dụng trực tiếp được cho cấu trúc này.
- **Triển khai bằng Go.** [P1] dùng gQUIC viết bằng C++ (§3.9); [P2] dùng Chromium, LSQUIC, Nginx-quic và cURL. Không bài nào đo quic-go hay runtime Go (lập lịch goroutine, GC). quic-go đã có GSO và đọc gói theo lô, nên các tỷ lệ CPU của [P2] chỉ có giá trị định tính.
- **Truyền tệp, không phải web/HTTP.** [P1] đo Search và YouTube; mỗi lần tìm kiếm trung bình chỉ tải 100 KB trên desktop và 40 KB trên mobile (§6.3), nên bắt tay chiếm tỷ trọng lớn. [P2] có đo tải tệp 1 GB, nhưng so sánh cả ngăn xếp HTTP/3+TLS 1.3 với HTTP/2+TLS 1.2. Croc dùng giao thức riêng và tự mã hóa ở tầng ứng dụng.
- **N stream so với N kết nối khi tải dữ liệu lớn.** Không bài nào đo trực tiếp. [P1] chỉ so 1 kết nối QUIC có 2 stream (đã dùng mulTCP) với 2 kết nối TCP; [P2] chỉ chạy n tiến trình song song.
- **Điều kiện mạng và hệ số CPU.** [P2] gần như không có RTT dài hay mất gói; [P1] chỉ có tương quan quan sát trên Internet thật. Mức "khoảng 2 lần" CPU của [P1] là CPU của server web năm 2016–2017; con số 744K so với 58K gói của [P2] phụ thuộc vào GRO của kernel và NIC cụ thể. Vì vậy H2 đến H5 phải được kiểm định và định lượng bằng thí nghiệm của chính nhóm.

---

## Tài liệu tham khảo

- **[P1]** A. Langley, A. Riddoch, A. Wilk, A. Vicente, C. Krasic, D. Zhang, F. Yang, F. Kouranov, I. Swett, J. Iyengar, J. Bailey, J. Dorfman, J. Roskind, J. Kulik, P. Westin, R. Tenneti, R. Shade, R. Hamilton, V. Vasiliev, W.-T. Chang, Z. Shi. 2017. The QUIC Transport Protocol: Design and Internet-Scale Deployment. In *Proceedings of SIGCOMM '17*, 183–196. ACM. https://doi.org/10.1145/3098822.3098842. Bản đã đọc: https://static.googleusercontent.com/media/research.google.com/en//pubs/archive/46403.pdf
- **[P2]** X. Zhang, S. Jin, Y. He, A. Hassan, Z. M. Mao, F. Qian, Z.-L. Zhang. 2024. QUIC is not Quick Enough over Fast Internet. In *Proceedings of the ACM Web Conference 2024 (WWW '24)*, 2713–2722. ACM. https://doi.org/10.1145/3589334.3645323. Bản đã đọc: arXiv:2310.09423v2, https://arxiv.org/pdf/2310.09423
- **[RFC 9000]** J. Iyengar, M. Thomson (Eds.). 2021. *QUIC: A UDP-Based Multiplexed and Secure Transport*. IETF. https://www.rfc-editor.org/rfc/rfc9000
- **[RFC 9001]** M. Thomson, S. Turner (Eds.). 2021. *Using TLS to Secure QUIC*. IETF. https://www.rfc-editor.org/rfc/rfc9001
- **[RFC 9002]** J. Iyengar, I. Swett (Eds.). 2021. *QUIC Loss Detection and Congestion Control*. IETF. https://www.rfc-editor.org/rfc/rfc9002
- **[quic-go]** quic-go, thẻ v0.66.0 (commit d08d866). https://github.com/quic-go/quic-go/tree/v0.66.0
