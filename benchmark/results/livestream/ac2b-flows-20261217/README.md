# Viewer 200 kbit/s, mất gói 5 %: relay giả lập 4 luồng hay 1 luồng (17/12/2026, 03:42–03:58Z)

Lệnh: `AC2_CASES=b RELAY_ENV=CROC_CONGESTION_FLOWS=<n> bash benchmark/livebench/ac2.sh`, commit `037f96d4`, xen kẽ 4 lượt mỗi giá trị.

| Luồng | FPS trung vị của viewer yếu | Trễ p50 trung vị (ms) |
|---|---|---|
| 4 | 1, 1, 1, 1 | 1.530, 1.461, 1.494, 1.500 |
| 1 | 5, 5, 5, 4 | 829, 824, 897, 843 |

Giả lập 4 luồng làm đầy hàng đợi của đường đã nghẽn. Từ commit `2a783737`, relay dùng 1 luồng cho mọi kết nối livestream. `run-N-flowsF`: lượt N, F luồng.
