# CI đầy đủ trên bản cuối, commit `524d0213` (17/12/2026)

Mọi bước qua, 0 data race. Script dùng là `benchmark/ci/run-ci.sh` có thêm `-p 2` ở bước race.

Hai lượt trước đó trên cùng mã, `../20261217-160731/` và `../20261217-161630/`, trượt đúng một ca ở bước race: `TestLiveTenViewers`, vài người xem nhận 54–80 trên 83–85 khung. Ca này phát cho mười người xem theo thời gian thực và đòi 95 % khung về kịp. Khi `-race` chạy song song nhiều gói, CPU không đủ và khung về trễ bị jitter buffer bỏ.

Kiểm chứng: chạy riêng, máy rảnh thì 12/12 lượt đạt. Ép 8 vòng lặp chiếm CPU thì bản livestream đầu (`5c2cef67`) trượt 10/10 lượt, bản trước thay đổi 11 trượt 9/10, bản cuối trượt 5/10. Vậy đây là giới hạn của phép thử dưới tải, không phải lỗi do đợt tối ưu. Bước race nay chạy hai gói một lúc.
