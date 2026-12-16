# LS-AC5: vòng đời phiên (16/12/2026, 18:54–18:57Z)

Lệnh: `bash benchmark/livebench/ac5.sh`, commit `fbc6baeb`, lab 3 namespace trên EC2.

- `cut5`, `cut12`: chặng streamer ↔ relay bị `netem loss 100%` cả hai chiều trong 5 s và 12 s. Mốc cắt và nối ở `*-marks.jsonl`, nhật ký streamer ở `*-host.jsonl`, 2 viewer ở `*-view.jsonl`.
- `kick`:
  - streamer kick viewer vào đầu tiên ở giây 15;
  - 2 s sau, cũng viewer đó thử lại bằng mã cũ từ namespace kia, tức địa chỉ IP khác (`kick-rejoin-old.*`);
  - một viewer mới dùng mã mới (`kick-newcode.*`);
  - streamer kết thúc ở giây 40.

Tóm tắt: `summary.md`.
