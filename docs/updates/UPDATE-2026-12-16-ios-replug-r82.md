# iPhone USB 直播重插修正：app v1.0.2 + lou-base r82（2026-12-16）

實機回報：iPhone 直播正常、同時錄影正常、錄影檔案不卡
（錄影聲音未測），但重新插拔 USB 後連不上。

原因（兩邊都有）：
- App：重插後舊 `NWInterface` 物件失效；已 ready 的連線轉
  `.waiting` 後舊版只顯示狀態、等系統自動繼續，永遠等不到；
  策略輪替含「不限制」，Wi-Fi 同為 192.168.3.x 時可能連到
  別台裝置；`.other` 介面（VPN 等）單獨就誤判乙太網路存在，
  拔線不觸發重連、重插不觸發新連線。
- 眼鏡 server：拔線沒有 FIN，死連線佔住單一 viewer 名額；
  舊版只在 send 失敗時才發現，沒畫面（天空端未連/等
  keyframe）時永遠不發現，新連線一直吃 503。

解法：
- iOS app v1.0.2 (3)：介面簽名（名稱+型別+本機位址）一變就
  用新介面物件立刻重連；ready 後轉 waiting 視為斷線立即重連；
  拿掉不限制策略（0 指定介面/1 禁 Wi-Fi·行動網路/2
  wiredEthernet 型別）；本機位址排除 Wi-Fi en0/VPN/行動網路；
  ready 後 4 秒無 HTTP header 換策略；資料停滯 3 秒用策略 0
  重連；503 每 1.5 秒重試並顯示次數，持續約 15 秒提示切換
  USB 直播開關；回到前景且不在串流中立刻重連。
- lou-base r82（r81 基底，kernel/DTB/MAC 不變，只換 runtime）：
  server 每 250ms 查 `/sys/class/net/usb0/carrier`，連續兩次
  0 就結束 session 釋放名額；每圈 poll client socket 偵測
  關閉/reset（沒畫面也偵測）；舊 viewer 3 秒無成功送出時新
  連線搶佔取代、不再回 503；TCP keepalive（idle 5s/intvl
  2s/cnt 3）；請求 header 讀完整才進串流迴圈。

檔案：
- iOS IPA `cx10-usb-stream-ios-v3-unsigned.ipa` 94,193 bytes
  SHA-256 `a1f489685ded6ae68daf19f9f001d6b2894c605350cc9a6efd765126d1f0f9e6`
  （CI run 49831727906 success，版號 1.0.2/3 已驗證）：
  Sideloadly 同 Apple ID 覆蓋安裝，不必刪舊版；免費簽名約 7 天。
- `cx10-install-lou-base-r82.exe` SHA-256
  `ce1a42cc84c83c41b1a39d869bf02dad992468cf498290bd5e49917bb1fc6ec3`
- `cx10-install-lou-base-r82-en.exe`（English version）SHA-256
  `20741c72630cba0981ba12c3a17789471c7ca3ebcdf9141043184e3cb4742ae3`
- `.fwu` 21,232,482 bytes SHA-256
  `62b3de747b0a1ba362920fec8f30f487863f34c787118a677d64cef3fc96a53f`
  （分區餘裕 525,470）；runtime 8,048,640 bytes SHA-256
  `ba10a85c352a1e944c216bbf254f7730a581c156dfe880114b04c55217516db9`

驗證（host）：live_stream.cpp aarch64 語法檢查通過；runtime
交叉建置成功，squashfs 內 kestrel-gnd 含新 log 字串；r82
打包斷言 r81 基底雜湊、MAC 00 保留、CRC/分區上限通過；
安裝器 go vet/test 中英 PASS。iOS CI 編譯成功。
未實機確認，不宣稱已修好。

測試步驟：
1. 先只換 app v1.0.2（眼鏡維持 r81）：天空端連線有畫面、
   SYSTEM > USB 直播 ON、關 PC 播放器（單一 viewer），
   USB-C 直連 iPhone 出畫面後拔線等 5 秒再插回，預期數秒內
   自動出畫面；狀態列若顯示 503 次數遞增，是眼鏡名額未釋放。
2. 若仍卡 503 或連不上，再刷 r82（雙擊安裝器，刷完先接 PC
   確認 USB 網路/串流正常），重複拔插測試兩次。
3. 同時錄影再測一次並確認錄影聲音；異常退 r81/r80/r67，
   把 app 狀態列文字/截圖回報。
