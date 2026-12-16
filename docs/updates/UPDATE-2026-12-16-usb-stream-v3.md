# USB 直播一鍵工具 v3：進一步低延遲（2026-12-16）

- 實機回報：v2（fps 提示）後延遲好很多但仍有感。
- 剩餘延遲來源（研判）：VLC 仍有 100ms network/live caching＋clock
  同步平滑；120fps 軟體解碼與 frame threading 本身排隊；fps 高估
  144（實際 120）使播放器時鐘跑快、成串丟幀。眼鏡端 ring 64 張
  約 0.5 秒是上限不是常態佇列，TCP_NODELAY 已開。
- v3 解法（只改 PC 工具，不用重刷眼鏡）：
  1. 自動量測實際幀率：短暫開串流數 HEVC picture（first slice
     flag）約 1.5 秒，吸附到 60/100/120/144 模式給播放器正確值；
     量不到（viewer 被佔/無 keyframe）退回 144。`-fps N` 可強制。
  2. VLC：caching 全 0、clock-jitter/synchro 0、硬體解碼
     `--avcodec-hw=any`、decoder threads 2。
  3. ffplay：`-sync ext`（到幀即呈現）、`-hwaccel`、framedrop。
  4. 新增 mpv 支援：`--profile=low-latency --untimed --no-cache`
     （若有裝 mpv，延遲通常最低）。
- 驗證：go vet/test 中英 PASS（含 countPictures 與低延遲參數
  測試）；實機延遲未驗證。
- 檔案：`cx10-usb-stream-v3.exe` SHA-256
  `a29a8853bd7eafb7e820a9f55806841ba221baaf03c5106381e5b64517e52268`；
  English `cx10-usb-stream-v3-en.exe` SHA-256
  `8403d37d2bc53a66a6d777755453f28c999ede55774259f0dd3ec5e7356ed6e5`。
- 使用：關舊播放器 → 眼鏡 USB 連 PC、天空端連線有畫面、SYSTEM >
  USB 直播 ON → 雙擊 v3（先量測約 2 秒再開播放器）→ 揮手/遮鏡頭
  看 PC 跟上速度，log 會寫量測 fps 與播放器；仍延遲傳 log 並說
  播放器名稱與約幾秒。
- 預期：PC 端應壓到約 0.2–0.5 秒級（解碼+顯示）；若仍約 1 秒以上，
  下一步查 PC 解碼跟不上 120fps（改 864p120→1080p60 對照）或眼鏡
  端 ring/TCP 佇列（r81 縮 ring＋SO_SNDBUF）。
