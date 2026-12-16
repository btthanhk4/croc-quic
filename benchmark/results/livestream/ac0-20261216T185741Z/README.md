# LS-AC0, lượt 2: 10 viewer đầy đủ, còn lại là viewer nhẹ (16/12/2026, 18:57–19:21Z)

Cùng máy và cách đo như lượt 1 (`../ac0-20261216T182138Z/README.md`). Commit `fbc6baeb`. Lệnh: `FULL=10 bash benchmark/livebench/ac0.sh 3`.

Khác lượt 1 ở chỗ chỉ 10 viewer kiểm chữ ký và giải mã; các viewer còn lại đếm khung từ header rõ (build tag `livebench`). Relay không phân biệt được hai loại viewer, nên tải của nó không đổi. Cách này sửa giới hạn của lượt 1, nơi máy tạo tải hết CPU ở 200 viewer.

Bảng: `summary.md`. 18/18 lượt exit 0. Streamer phát đủ 1.800 khung 720p mỗi 60 s ở mọi lượt (`published_in_window`). Độ trễ chỉ tính trên 10 viewer đầy đủ.
