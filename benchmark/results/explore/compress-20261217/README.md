# Dung lượng sau nén: Huffman so với DEFLATE mức 1

croc chia tệp thành chunk 32 KiB rồi nén từng chunk. croc v11.7.2 chỉ dùng mã Huffman (mức −2), croc-quic dùng DEFLATE mức 1. Bảng ghi dung lượng còn lại so với dữ liệu gốc, commit `92f9ca79`.

| Dữ liệu | Cỡ | Huffman | DEFLATE mức 1 |
|---|---:|---:|---:|
| Mã nguồn Go 1.27.5 (`$GOROOT/src`, `*.go`) | 92,8 MB | 62,6 % | 28,1 % |
| Nhật ký JSON (`benchmark/results/raw/**/*.jsonl`) | 6,4 MB | 64,4 % | 20,7 % |
| Tệp chạy `croc-quic` cho Linux | 19,2 MB | 74,9 % | 59,9 % |

Đây chỉ là dung lượng, và kết quả lặp lại được chính xác vì phép nén tất định. Thời gian truyền các tệp này chưa đo trong lab. Cách chạy lại ghi ở đầu `ratio_test.go.txt`.
