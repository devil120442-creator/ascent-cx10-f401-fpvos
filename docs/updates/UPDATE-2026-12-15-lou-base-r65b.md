# lou-base r65b（2026-12-15）安裝器 quiesce 修復，候選未實機

## 原因
r65 安裝兩次都在 quiesce 中止、未寫入 NAND，裝置仍 r64。r64 的 S42/S46 非 start 路徑直接 exit 0 不卸載，安裝器預期 S46 stop 卸 /persist，驗證失敗安全中止。r64 起後續安裝都會卡同一步。

## 解法
安裝器 quiesce 改為：停 kestrel → 卸 /opt/kestrel → sync 後直接 `umount /persist`（乾淨卸載、無 force/lazy，卸不掉即中止不寫入）→ sync → 停 SD → ubidetach fpv_data → sync。不依賴 S46 stop。韌體與 r65 相同（bw_auto 自動升頻，.fwu SHA-256 `2ed8bf0ef9dfa4244de5ff4fe41ec5d9203aa3c9f8b92b60d0aa770e695ffe32`）。

## 檔案
- `cx10-install-lou-base-r65b.exe`（中文）SHA-256 `280f6119572ffccad31f879bef3bc76a1550b50129a28c8f77eca89e4a22754f`
- `cx10-install-lou-base-r65b-en.exe`（English）SHA-256 `150045a45c99b2de053a74271d4865f13304c7f2053b71899dbe215da51535d2`

go vet/test 中英 PASS。判讀：安裝應通過 quiesce 寫入；雙端 Open8030、Max Bandwidth=40（不能 AUTO）、Max Bitrate 手動 25–40、合法頻道近距離，應自行升 bw=40、碼率 >26。異常退 r64/r23。眼鏡目前 kestrel 已停，重開機恢復 r64 後再跑 r65b。
