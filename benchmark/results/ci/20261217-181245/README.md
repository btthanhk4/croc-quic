# CI đầy đủ trên bản nộp, commit `f714d89c` (18/12/2026, giờ Việt Nam)

gofmt, vet, staticcheck, build, test và race đều qua, 0 data race. Lệnh: `bash benchmark/ci/run-ci.sh`, trên WSL2 của laptop, cây làm việc sạch (`env.txt`).

So với `../20261217-162812/` (commit `524d0213`), bản này chỉ khác trang livestream (`src/livestream/webui/assets/live.js`) và tài liệu. Mã Go giống hệt.
