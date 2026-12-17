### cut5: mạng của streamer bị cắt 5.0 s
- streamer state live lúc cắt+-19.9 s 
- streamer state reconnecting lúc cắt+2.6 s no answer from the relay for 3.5s
- streamer state live lúc cắt+6.0 s 
- streamer state ended lúc cắt+50.4 s the live stream ended
- streamer ended  lúc cắt+50.4 s live session closed: the live stream ended (code 0)
- viewer #1: giây không có khung trong lúc cắt và sau đó: 5; có khung lại sau khi nối ≤ 1.3 s; FPS trung vị 10 s cuối: 30; không bị ngắt
- viewer #2: giây không có khung trong lúc cắt và sau đó: 5; có khung lại sau khi nối ≤ 1.3 s; FPS trung vị 10 s cuối: 30; không bị ngắt
### cut12: mạng của streamer bị cắt 12.0 s
- streamer state live lúc cắt+-19.9 s 
- streamer state reconnecting lúc cắt+2.6 s no answer from the relay for 3.5s
- streamer state live lúc cắt+13.1 s 
- streamer state ended lúc cắt+50.4 s the live stream ended
- streamer ended  lúc cắt+50.4 s live session closed: the live stream ended (code 0)
- viewer #1: giây không có khung trong lúc cắt và sau đó: 12; có khung lại sau khi nối ≤ 1.3 s; FPS trung vị 10 s cuối: 30; không bị ngắt
- viewer #2: giây không có khung trong lúc cắt và sau đó: 12; có khung lại sau khi nối ≤ 1.3 s; FPS trung vị 10 s cuối: 30; không bị ngắt
### kick, đổi mã mời, END_LIVE
- streamer kick viewer #1 (lỗi: <nil>)
- viewer bị kick bị ngắt sau 0.27 s: live session closed: kicked by the streamer (code 1)
- vào lại bằng mã cũ từ địa chỉ khác: livebench: a viewer could not join: live session closed: no such live room (code 4) / exit=1
- viewer mới bằng mã mới: exit=0
- viewer ở lại #2: FPS trung vị sau rekey 30, gói bị từ chối 0
- END_LIVE: viewer ở lại bị đóng sau 1.07 s (live session closed: the live stream ended (code 0))
- streamer đóng sau 0.31 s
